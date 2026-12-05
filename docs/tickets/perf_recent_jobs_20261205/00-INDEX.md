# Performance dei job recenti — 2026-12-05

**Goal:** ridurre il tempo di parete dei job di produzione e di ingest YouTube
intervenendo solo sugli sprechi **dimostrati dai receipt** dei job già eseguiti,
senza rerun live di LLM/TTS/render (non autorizzati in questa sede).

**Metodo:** `/api/jobs/{id}/full` espone gli eventi con `created_at`,
`stage_elapsed_seconds` e `operation_elapsed_seconds`; il receipt
`result.remote_final_job.timing` espone `queue_ms`, `execution_ms`,
`handoff_ms`, `payload_ms`, `prepare_ms`, `wait_ms` e `segment_prep`
(`segments`, `cached`, `encode_ms`, `publish_ms`). Tutti i numeri qui sotto sono
letti da quei campi, nessuno è stimato.

## Misure — produzione long-form (50 scene, ~36 minuti)

| Job | Video | Wall | LLM scene | enrichment | semantic search | payload/encode overlay |
|---|---|---:|---:|---:|---:|---:|
| `8706a69b` figlio Riina v8 | 36:39 | 675 s | 209 s | 35 s | 7 s | 346 s |
| `cf48e287` contorno v10 | 36:05 | 1.036 s | 180 s | 96 s | 62 s | 589 s |
| `aea3a68d` ultimi momenti v9 | 35:29 | 1.783 s | 509 s | 106 s | 83 s | 1.002 s |
| `5e7290f1` Saviano v2 | 36:02 | 462 s | 154 s | 14 s | 59 s | 197 s |
| `50d9bded` Albano story (5 scene) | — | 354 s + **559 s di coda** | 59 s | 126 s | 34 s | 48 s |

Dettaglio del render (receipt `remote_final_job.timing`):

| Job | unità render | cache hit | `payload_ms` | `encode_ms` (somma) | `handoff_ms` |
|---|---:|---:|---:|---:|---:|
| `5e7290f1` | 38 | 21 (55%) | 58.837 | 126.166 | 59.363 |
| `cf48e287` | 159 | 76 (48%) | 249.297 | 582.066 | 250.258 |
| `aea3a68d` | 169 | 58 (34%) | 629.471 | 1.966.148 | 630.124 |

Il payload build è lavoro nostro (PREPARE + FINALIZE prima che il Master parta):
`payload_ms` ≈ `handoff_ms`, quindi il render lungo è quasi tutto encode di
finestre overlay, non attesa del renderer.

## Misure — ingest YouTube (Mafia / Saggezza)

- Batch 1, un video alla volta: 254 s / 725 s / 665 s / **1.280 s** → 65 clip in
  **48:46**.
- Batch completo, 8 video: **142 clip in 104:21**; staging **57:28 (55,1%)**,
  fan-out **46:39 (44,7%)**, **3,70 lane effettive su 4**. `MaxParallel: 2` del
  profilo `content` non limita il fan-out dei clip: la coda
  `asset.text.materialize` è separata. Dettaglio, leve (gate 4, merge 60 s,
  NVENC, Whisper 4, 2 job) e stime nel ticket 05.
- `XUDruCUOIP0` (21 clip, 1.125 s): download sorgente **628 s (56%)**,
  estrazione **497 s (44%)**.
- I figli `asset.text.materialize` (uno per clip) restano in coda ~118 s per
  30–60 s di lavoro; è una coda separata dal fan-out dei clip, che gira a
  3,70 lane su 4.

## Ticket

| # | Titolo | Stato |
|---|---|---|
| 01 | [Eventi di progress duplicati nel fan-out render](01-progress-event-flood.md) | **CLOSED** (2026-12-05: test + controfattuale) |
| 02 | [`max_concurrent_script_generations` non è cablato](02-stale-concurrency-knob.md) | **CLOSED** (2026-12-05: chiave ritirata fail-closed, test) |
| 03 | [Enrichment → semantic search sono seriali per dato](03-enrichment-search-serialization.md) | **CLOSED** (2026-12-05: 3 test + decoder stretto con controllo negativo) |
| 04 | [Payload/encode overlay bound a gpu_lanes + cache](04-overlay-payload-variance.md) | ACCEPTED — chiusura = A/B live (non autorizzato qui) |
| 05 | [Latenza ingest YouTube: staging, cut, Whisper, 2 job](05-youtube-ingest-latency.md) | ACCEPTED — chiusura = A/B live (non autorizzato qui) |

## Decisioni di scopo

- Nessuna modifica a `internal/capabilities/overlays/model/**`: il working tree
  ha modifiche esterne in corso su `chain_coalesce.go` e
  `chain_coalesce_order_test.go`, ed è lì che vive il chaining usato dal ticket 04
  (`planner_input.go` non esiste più: il chaining è in `chain_coalesce.go` +
  `chain_coalesce_helpers.go`).
- Nessuna modifica ai valori di concorrenza (`overlay_render_concurrency`,
  `youtube_global_concurrency`, `MaxParallel`): sono leve da A/B con misura,
  non fix ciechi. I ticket 04/05 registrano il numero e il test da eseguire.
- Il 559 s di coda del job Albano è il comportamento configurato (profilo
  `content`, `MaxParallel: 2`) mentre girava la trilogia: non è un difetto, è
  capacità. Documentato nel ticket 02 perché la leva che un operatore
  cercherebbe (`max_concurrent_script_generations`) non ha effetto.

## Verifica eseguita (2026-12-05)

| Controllo | Esito |
|---|---|
| `gofmt -l ./internal ./cmd` | pulito |
| `go build ./internal/... ./cmd/...` | ok |
| `go vet ./internal/capabilities/scripts/ ./internal/platform/config/` | ok |
| `go test ./internal/capabilities/scripts/ ./internal/platform/config/` | ok (65,3 s / 4,4 s) |
| Test del fix, con deduplica disattivata | fallisce `16 != 1`, riproduce il difetto |
| Test opt-out enrichment, con gate disattivato | fallisce `Rust batch calls = 1, want 0` |
| `go test ./internal/capabilities/scripts/ ./internal/kernel/script/` | ok (75,5 s / 0,08 s) |
| `payloadlint -mode=compilation` con/senza `disable_editorial_enrichment` | ok, stessi 2 warning preesistenti |
| Ticket della wave con `**Status:** OPEN` | nessuno |

`go build ./...` (glob completo) segnalava un errore **preesistente e non
correlato** in `ops/jobs/mike_tyson_ai_images_20261202/canonical-index-patch.go`
(import di un package `internal` da una directory `ops/`). **Risolto il
2026-12-05** dalla wave di chiusura dell'audit (l'artefatto è ora `.go.txt`):
`go build ./...` e `go vet ./...` sono a exit 0.

## Verifica eseguita alla chiusura (2026-12-05)

Stessa regola della wave di audit: ogni ticket porta in fondo la sezione
`## Esito`/`## Criterio di chiusura` con il comando eseguito.

| Controllo | Esito |
|---|---|
| `go test ./internal/capabilities/scripts/ -run TestWriteJobStageProgress… -count=1` | ok |
| Controfattuale ticket 01 (deduplica forzata a `true`) | fallisce `stage rows = 16, want 1`; file ripristinato, test di nuovo verde |
| `go test ./internal/platform/config/ -run RetiredScriptGenerationConcurrency -count=1` | ok (yaml, env, config di default) |
| `go test ./internal/capabilities/scripts/ -run 'DisableEditorialEnrichment\|PayloadComputeOptOut\|SkipsTheBatchWhenThePayloadDisablesIt'` | ok |
| `payloadlint -mode=compilation` base vs `items[0].disable_editorial_enrichment=true` | output identico (exit 1 per finding preesistenti del payload) |
| Controllo negativo: `disable_editorial_enrichment_typo` | `json: unknown field …` (decoder stretto confermato) |
| `go test ./internal/capabilities/cliprender/adapters/ -run Whisper -count=1` | ok |
| `go test ./internal/capabilities/youtube/usecase/ -run 'FanOut\|Staging\|Section' -count=1` | ok |
| Ticket 04/05 | **non chiusi**: richiedono un A/B live non autorizzato in questa sede |

Nessun file di produzione è stato modificato in questa wave di chiusura: le
uniche modifiche sono nei ticket stessi (path stali corretti, stato, criteri).
