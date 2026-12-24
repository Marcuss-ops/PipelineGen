# ST-01 · Lane verbatim separata dalla lane longform generativa

**Stato:** CHIUSO · 2026-12-24 (codice+test+evidenza live batch 3 job verbatim)
**Priorità:** P0
**Area:** ammissione heavy `script.generate` (`jobs`), configurazione, wiring

[Indice wave](00-INDEX.md) · Correlati: [ST-03](ST-03-preflight-runtime-allineati.md)

## Problema ed evidenza

Dal report delle ultime 48 ore: dei job `script.generate` con `final_job=true`, il 94–96%
del tempo è attesa nella coda longform (`script_longform_max_concurrent: 2`).
Esempi: `malanga_coscienza` 14.132 s totali / 13.346 s in coda; `biglino_ipotesi` 12.236 s /
11.689 s in coda. La lane è un unico semaforo che serializza **tutto** il job (testo + TTS +
render + final), ma il vincolo storico nasce dalla saturazione di **Ollama/GPU testo** con 3
job generativi da 90 scene. I job `source_text_verbatim=true` non chiamano il text model: farli
accodare dietro un job generativo è lavoro non conteso.

## Causa strutturale (file per file)

1. `internal/capabilities/scripts/jobs/generation_handler.go`
   - `GenerateJobHandler` aveva una sola `longformLane`.
   - `acquireLongformLane` classificava con `IsLongformEnvelope` e tentava sempre quella lane.
2. `internal/capabilities/scripts/jobs/longform_lane.go`
   - `LongformLane` è già un semaforo riutilizzabile con `SetOnRelease` che sveglia i job in
     deferral; mancava solo un classificatore per gli envelope verbatim.
3. `internal/platform/config/jobs.go` + `internal/app/wiring/wire_script_usecases.go` + `config.yaml`
   - Nessun parametro per la capacità dei job verbatim; il wiring passava solo la lane generativa.

## Soluzione implementata

1. **Classificatore** — `internal/capabilities/scripts/jobs/longform_lane.go`:
   aggiunto `IsVerbatimEnvelope(env)`: vero solo se **tutti** gli item hanno
   `ScriptParams.SourceTextVerbatim=true`. Un envelope misto resta sulla lane generativa
   (un item chiama ancora il modello).
2. **Seconda lane** — `internal/capabilities/scripts/jobs/generation_handler.go`:
   - nuovo campo `verbatimLane *LongformLane` e `SetVerbatimLane(max, minScenes, retrySeconds)`;
   - `heavyLaneFor(env)` instrada `IsVerbatimEnvelope → verbatimLane`, altrimenti `longformLane`;
   - `acquireLongformLane` usa `lane := h.heavyLaneFor(env)` per `TryAcquire`/`Release` e per il
     rilascio in caso di diniego del disk gate;
   - `SetLongformLaneOnRelease` registra la callback di wake-up su **entrambe** le lane, così
     un job in `RETRY_WAIT` riparte quando si libera lo slot della sua lane.
   - La soglia “heavy” (`IsLongformEnvelope`: ≥20 scene o ≥1500 parole) resta comune.
3. **Configurazione** — `internal/platform/config/jobs.go`:
   `ScriptVerbatimMaxConcurrent int` con tag `yaml:"script_verbatim_max_concurrent"`,
   env `VELOX_SCRIPT_VERBATIM_MAX_CONCURRENT`, default **4**.
   `config.yaml` (sezione jobs) documenta il valore e il perché.
4. **Wiring** — `internal/app/wiring/wire_script_usecases.go`:
   dopo `SetLongformLane(...)` viene chiamato `SetVerbatimLane(cfg.Jobs.ScriptVerbatimMaxConcurrent, ...)`.

**Perché risolve strutturalmente:** il vincolo di 2 corsie resta intatto per il carico che lo
ha motivato (generazione testo Ollama/GPU), ma i job verbatim — che quel carico non lo
producono — hanno una lane propria e misurata (4), con la stessa disciplina di deferral,
wake-up e disk admission gate.

## Test aggiunti

`internal/capabilities/scripts/jobs/longform_verbatim_lane_test.go`:

- `TestVerbatimEnvelopeDetection` (incluso envelope misto → lane generativa);
- `TestVerbatimLaneSeparateFromGenerativeLane`: lane generativa piena (2) → il verbatim entra
  comunque; il quinto verbatim viene differito (capacità 4 rispettata);
- `TestVerbatimLaneIgnoresShortJobs`;
- `TestSetLongformLaneOnReleaseCoversBothLanes`.

```bash
cd refactored
go test ./internal/capabilities/scripts/jobs -run 'Longform|Verbatim' -count=1
# ok github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/jobs 0.057s
```

## Critici di chiusura

- [x] Codice + test offline verdi.
- [x] Configurazione esplicita, default conservativo per il comportamento esistente.
- [x] Evidenza live: batch di 3 job verbatim heavy (20 scene) il 2026-12-24: `job_1798098609931913442_29653c17`, `job_1798098610099135855_4ee8ccf3`, `job_1798098610287116470_da2ad4d3`, tutti `SUCCEEDED`; nei log tutti e tre hanno acquisito `script_longform_lane_acquired lane=verbatim lane_capacity=4`. Attese in coda misurate: 1,2 s / 105,7 s / 170,6 s (media ~92,5 s); nessun job generativo presente in coda nella finestra.

## Note operative

- Per tornare al comportamento a lane unica basta impostare
  `script_verbatim_max_concurrent: 0` (lane disabilitata) oppure riportare
  `script_longform_max_concurrent: 2` e accettare la coda condivisa.
- Il valore 4 non tocca `tts_concurrency: 8` né `localized_render_global_concurrency: 6`.
