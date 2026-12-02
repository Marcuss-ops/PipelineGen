# Ticket 04 — Cold-reload di `gemma4:e4b` dopo ogni scena (44–57s sprecati) e disabilitazione streaming per `batch_important_phrase_hints`

**Data:** 2026-12-02  
**Priorità:** P0 — regressione di VRAM thrashing su tutti i job streaming + perdita di parallelismo sui batch  
**Stato:** PASSO 1 RISOLTO NEL CODICE (unload a fine fase streaming, warm/unload unici); streaming e concurrency da verificare live *(correlato al ticket [`31-MULTILANG-WORD-BUDGET-AND-VRAM-TIMEOUT.md`](../totti-ilary-certification-2026-11-30/31-MULTILANG-WORD-BUDGET-AND-VRAM-TIMEOUT.md))*  
**Impatto stimato:** **-44s / -57s** su tutti i job streaming (`pl`, `id`, `ru`, `tr`) + **-20s / -35s** da parallelismo intra-job e riattivazione streaming sui batch (`de`, `pt-BR`, `es`, `it`).

---

## 1. Problema ed Evidenza Reale

### Problema A — 4 cold reload di `gemma4:e4b` in uno stesso job streaming (`pl-r7-final`, `id-r6`, `ru-cert`, `tr-cert`)
Dalla tabella `run_operation_observations` di **`pl-r7-final-20261202`** (`job_1796213118825707318_4c99b86c`):

```
12:05:19.4 → 12:05:32.7 | 13.23s | generate/ollama/generate  (scene-01, model_load_ms=2ms,     72.3 tok/s)
12:05:33.5 → 12:05:54.2 | 20.75s | generate/ollama/warm      (cold_start=true, model_load_ms=20234ms!)
12:05:54.2 → 12:06:06.8 | 12.59s | generate/ollama/generate  (scene-02, model_load_ms=10ms,    72.3 tok/s)
12:06:07.3 → 12:06:20.5 | 13.14s | generate/ollama/warm      (cold_start=true, model_load_ms=12869ms!)
12:06:20.5 → 12:06:31.9 | 11.38s | generate/ollama/generate  (scene-03, model_load_ms=4ms,     77.9 tok/s)
12:06:32.2 → 12:06:43.8 | 11.55s | generate/ollama/warm      (cold_start=true, model_load_ms=11299ms!)
12:06:43.8 → 12:06:54.6 | 10.82s | generate/ollama/generate  (scene-04, model_load_ms=3ms,     86.8 tok/s)
12:06:55.0 → 12:07:06.7 | 11.72s | generate/ollama/warm      (cold_start=true, model_load_ms=11514ms!)
12:07:06.7 → 12:07:17.5 | 10.76s | generate/ollama/generate  (scene-05, model_load_ms=4ms,     82.5 tok/s)
```

- Inferenza reale di 5 scene: **58.79s**
- Tempo sprecato a scaricare e ricaricare lo **stesso identico modello** (`gemma4:e4b`, `num_ctx: 8192`) nella VRAM 4 volte consecutive: **57.15s** (quasi il 100% di overhead!).
- Identico pattern su `id-r6-vram-retry-20261202`: **44.12s** di `ollama/warm` (4 reload) contro **42.19s** di `ollama/generate`.

### Problema B — Streaming disabilitato su `de-r8-final` per `batch_important_phrase_hints`
Nei log `journalctl` di **`de-r8-final-20261202`**:
```json
{"caller":"scripts/runner_phase_script.go:64","msg":"scene_text_path","streamed":false,"reason":"batch_important_phrase_hints","scenes":5}
```
Perché il payload dichiara `media_plan.extraction.important_phrases` senza `scene_id` esplicito, lo streaming per-scena viene spento del tutto: `tts_first_started_ms` sale da **7.6s–13.7s** (come in `id-r6` / `pl-r7`) a **180.7s**!

### Problema C — `script_params.concurrency: 1` nei payload serializza le 5 scene
Ollama è già configurato con `OLLAMA_NUM_PARALLEL=3` (`-np 3` verificato su `llama-server`) e `config.yaml:304` imposta `script_generation_concurrency: 3`, ma tutti i payload Totti forzano `"concurrency": 1` (tranne quando il batch path usa 3+2 wave in **52s** vs **116s** del path streaming seriale).

---

## 2. Causa Radice (verificata nel codice)

1. **Unload per-scena invece che per-fase:**
   - In [`internal/app/modules/script/scene_text_generator.go:286-380`](../../../internal/app/modules/script/scene_text_generator.go), `GenerateSceneTextStreamWithTrace` chiama `g.generateStreamSegment` **una volta per ogni scena**, e ciascuna chiamata invoca `Engine.Generate(ctx, segmentPlan)` (`SingleScene: true`).
   - In [`internal/capabilities/scripts/usecase/gencore/engine_generate.go:96-97`](../../../internal/capabilities/scripts/usecase/gencore/engine_generate.go):
     ```go
     genResult, err := e.generateSegments(ctx, plan, buildTextGenerationRequest(plan, in))
     e.unloadGenerationModel(ctx, in.model)
     ```
     `Engine.Generate` **non sa** se è stato chiamato per l'intero script o per 1 singola scena dentro uno streaming loop! Così invia `keep_alive: "0"` a Ollama dopo `scene-01`, poi `scene-02` chiama `WarmModel` (`segment_validation.go:176`) che trova il modello scaricato e paga 12–20s di cold load, poi `scene-02` lo riscarica, ecc. — **4 volte di fila**!
2. **Gate rigido sullo streaming per `important_phrases`:**
   In [`internal/capabilities/scripts/runner_scene_text_generation.go:36-39`](../../../internal/capabilities/scripts/runner_scene_text_generation.go):
   ```go
   if len(req.MediaPlan.Extraction.ImportantPhrases) > 0 && !importantPhraseHintOwnersAvailable(req) {
       path.streamable = false
       path.topologyNeedsMaterialization = true
   }
   ```
   Il gate forza l'intero script sul path batch anche quando i segmenti sono già espliciti (`len(req.ScriptParams.Segments) == 5`), semplicemente perché le frasi hint non hanno un owner di scena pre-assegnato.

---

## 3. Piano di Risoluzione Dettagliato

### Passo 1 — Spostare `unloadGenerationModel` dal per-segmento al confine di fase (`-44s / -57s` immediati)
1. Aggiungere un flag esplicito sul piano o sulle opzioni di generazione, es. `plan.KeepModelResident bool` (oppure un metodo dedicato `Engine.UnloadGenerationModel(ctx, model)` chiamato dal chiamante di livello superiore).
2. In [`internal/capabilities/scripts/usecase/gencore/engine_generate.go:96-97`](../../../internal/capabilities/scripts/usecase/gencore/engine_generate.go):
   ```go
   genResult, err := e.generateSegments(ctx, plan, buildTextGenerationRequest(plan, in))
   if !plan.KeepModelResident {
       e.unloadGenerationModel(ctx, in.model)
   }
   ```
3. In [`internal/app/modules/script/scene_text_generator.go:264-299`](../../../internal/app/modules/script/scene_text_generator.go) (`GenerateSceneTextStreamWithTrace`):
   - Prima di lanciare `runSceneSegmentWorkers`: chiamare **`WarmModel` UNA sola volta** (singleflight, così i worker concorrenti trovano il modello già in VRAM).
   - Dentro `generateStreamSegment`: impostare **`segmentPlan.KeepModelResident = true`**.
   - Con un `defer g.unloadGenerationModel(ctx, model)` al termine di `GenerateSceneTextStreamWithTrace` (quando **tutte** le 5 scene sono state generate): scaricare `gemma4:e4b` **una sola volta** per liberare la VRAM prima di `overlay_render`!
4. **Invariante di sicurezza VRAM (Ticket 31):** garantire con `defer` che l'unload avvenga anche in caso di errore o cancellazione parziale di una scena, usando `context.WithoutCancel(ctx)` con timeout 15s (come già fa `engine_generate.go:114`).

### Passo 2 — Consentire `script_params.concurrency: 2..3` in modalità streaming (`-20s / -30s`)
- Una volta eliminato il `UnloadModel` per-scena, 2 o 3 worker di `runSceneSegmentWorkers` possono lavorare in parallelo sugli slot `OLLAMA_NUM_PARALLEL=3` (`-np 3`) senza mai scaricarsi il modello a vicenda sotto i piedi!
- **Verifica**: su `de-r8-final` (batch, concurrency effettiva 3), 5 scene hanno impiegato **52s** (wave 1: 3 scene in 27s; wave 2: 2 scene in 21s) contro **116s** in streaming seriale (`pl-r7`). Con streaming a concurrency 2–3 + 0 reload:
  - Prime 3 scene pronte a **~25s** → TTS e ricerca immagini partono subito a **25s** (invece di 180s!).
  - Tutte le 5 scene pronte a **~45–50s** con TTS già finito al 100% entro ~55s!
- Aggiornare i template/payload Totti da `"concurrency": 1` a `"concurrency": 3` (o rimuovere l'override `1` per ereditare `scripts.script_generation_concurrency: 3` da `config.yaml:304`).

### Passo 3 — Non disabilitare lo streaming per `important_phrases` senza owner
- In [`runner_scene_text_generation.go:36-39`](../../../internal/capabilities/scripts/runner_scene_text_generation.go):
  - Se `len(req.ScriptParams.Segments) > 0` (topologia già nota) e `important_phrases` non ha owner, consentire comunque lo streaming della generazione testo + TTS + media acquisition, applicando `ensureRequestedImportantPhrases` / grounding degli hint al join (o permettendo al caller di associare `important_phrases` ai singoli segmenti del payload).
  - *Nota di correttezza*: se `ensureRequestedImportantPhrases` può modificare il testo di una scena solo nel caso raro in cui il modello abbia omesso una frase esplicita, verificare se il TTS della singola scena modificata va invalidato/rigenerato, oppure passare gli hint nel prompt per-scena (che già avviene) + validazione per-scena prima dell'`emit(scene)`.

---

## 4. Test e Criteri di Accettazione

1. **Unit test (`internal/app/modules/script/scene_text_generator_test.go` + `gencore/engine_test.go`):**
   - Su uno stream da 5 segmenti, verificare con mock `UnloadModel` / `WarmModel` che:
     - `WarmModel` venga chiamato **al massimo 1 volta** (all'inizio);
     - `UnloadModel` venga chiamato **esattamente 1 volta** (alla fine di tutti e 5 i segmenti, mai tra un segmento e l'altro), anche su errore al segmento 3.
   - Verificare con `concurrency=3` che 3 segmenti girino concorrentemente senza alcuna race su `UnloadModel`.
2. **Verifica live (es. payload `pl-r7` / `id-r6` / `de-r8`):**
   - In `run_operation_observations`: `COUNT(*)` di `generate/ollama/warm` con `cold_start=true` = **0** (o al massimo **1** a server appena avviato; mai 4 per job).
   - `OllamaWarmReloadTotal` (metrica Prometheus `ollama_warm_reload_total`) = **0** durante l'esecuzione.
   - Tempo totale `generate` LLM (escluso `editorial_enrichment`): **≤ 50s** per 5 scene, con `tts` completato entro **≤ 60s** dall'inizio del job.
