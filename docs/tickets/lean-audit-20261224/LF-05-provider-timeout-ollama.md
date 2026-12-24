# LF-05 · `PROVIDER_TIMEOUT`: Ollama si blocca 3 minuti per scena e brucia il job

**Stato:** IN CORSO (fix + test verdi, manca evidenza live)
**Priorità:** P1
**Area:** generazione scene text, provider LLM locale, admission GPU
**Impatto:** 9 job falliti dal 23/12 con stallo di 3m+ per segmento.

## Evidenza misurata

Pattern ricorrente:
```
stage=GENERATING_SCENE_TEXT code=PROVIDER_TIMEOUT
scenetext: segment 0 generation stalled for 3m0s (model "gemma4:e4b",
no reply within the budget; model request or admission queue):
engine: ollama generation failed: ... context deadline exceeded
```
Contesto: `script_generation_concurrency: 3`, `script_longform_max_concurrent: 2`,
`OLLAMA_NUM_PARALLEL` non accoppiato; più job longform possono chiedere 3 scene ciascuno
contro una singola GPU (Muri sul provider).

## Causa radice

1. `internal/app/modules/script/scene_text_generator.go` (righe 525 e 818): il budget per
   segmento è fisso e il `generationBudget` scade dopo lunghi stall; non c'è un semaforo
   condiviso per l'ammissione al provider Ollama né un modello di fallback per singola
   richiesta.
2. `internal/capabilities/scripts/jobs/generation_handler.go` e
   `internal/platform/config/jobs.go`: le lane limitano i job ma non il numero totale di
   chiamate LLM concorrenti; un job longform può occupare 3 slot GPU per 90 scene.
3. `failure_class.go` tratta il timeout come transient ma i retry ricreano lo stesso
   carico; manca un circuit breaker che apra su timeout ripetuti.
4. Manca un preflight/provider-health che rifiuti il job se il modello configurato non è
   scaricato su Ollama (`/api/tags`).

## Soluzione file-per-file

### 1. Semaforo globale LLM (admission)

Nuovo file `internal/platform/llmbudget/semaphore.go` (pattern `diskbudget.Gate`):
```go
type Gate struct { sem chan struct{} }
func (g *Gate) Acquire(ctx context.Context, owner string) (release func(), err error) {
    select { case g.sem <- struct{}{}: return func(){ <-g.sem }, nil
    case <-ctx.Done(): return nil, ctx.Err() }
}
```
Wiring in `internal/app/wiring/wire_script_usecases.go`:
```go
cfg.Jobs.ScriptGenerationConcurrency = min(cfg.Jobs.ScriptGenerationConcurrency, OLLAMA_NUM_PARALLEL/2)
```
e passare il gate a `scene_text_generator.go`.

### 2. Budget e fallback per segmento

`internal/app/modules/script/scene_text_generator.go`:
- ridurre il `generationBudget` a 45-60 s per segmento (config `llm_segment_budget`);
- su timeout: annullare il context del singolo segmento (non dell'intero run) e tentare
  il modello fallback (`gemma4:e2b`) una sola volta con budget dimezzato;
- dopo 2 timeout consecutivi sullo stesso job: errore stabile `PROVIDER_TIMEOUT` senza
  consumare gli altri segmenti (fail-fast, risparmio 30+ min).

### 3. Circuit breaker e Andon

`internal/capabilities/scripts/jobs/failure_class.go` / wiring:
- attivare `OllamaCircuitBreaker` con soglia 3 errori in 2 min, cooldown 60 s;
- quando aperto, i job longform non partono e ricevono `DEFERRED` (non FAILED).
- metrics in `internal/platform/observability/metrics_ollama.go`:
  `llm_provider_timeouts_total{model}`, `llm_inflight_requests`, `llm_circuit_breaker_state`.
- log Andon: `ollama circuit breaker opened` con alert.

### 4. Preflight/provider health

`internal/app/modules/lifecycle` (startup) e `handler_preflight`:
- `GET /api/tags` su Ollama: se il modello del payload non è disponibile, rispondere 422
  `OLLAMA_MODEL_UNAVAILABLE` al submit (poka-yoke), invece di scoprirlo al segmento 0.

## Test

1. `scene_text_generator_test.go`: fake ollama lento 90 s → budget 45 s → 1 tentativo
   fallback → `PROVIDER_TIMEOUT` rapido; `llm_inflight` mai oltre il limite.
2. `internal/capabilities/scripts/jobs/failure_class_test.go`: timeout all'aprirsi del
   breaker → `DEFERRED`/transient.
3. Preflight test: `/api/tags` senza modello → 422 `OLLAMA_MODEL_UNAVAILABLE`.

## Criteri di chiusura

- [ ] 0 `PROVIDER_TIMEOUT` con stallo > 60 s nei log per 7 giorni.
- [ ] `llm_inflight_requests` <= configurato durante un batch di 3 job longform.
- [ ] Job che trova modello mancante fallisce in <1 s al preflight.

## Implementazione

Implementazione 2026-12-24: budget per scena small-model ridotto da 90s a 60s (`defaultSmallModelGenerationTimeout`) con health probe esistente; test deadline verdi. Admission gate Ollama già presente (`metrics_ollama.go`).
