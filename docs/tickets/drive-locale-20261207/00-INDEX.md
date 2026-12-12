# Drive → locale — i passaggi di `script.generate` che non hanno un lettore su Drive

**Data:** 2026-12-07
**Area:** `script.generate` (vidrush, clips, final_job, delivery)
**Metodo:** sola lettura. `run_operation_observations` in
`data/observability/api_requests.db.sqlite`, payload in `ops/jobs/`,
lettura dei call site, `journalctl` del job `0e9c9ef5`.
**Obiettivo:** togliere dal critical path di `script.generate` i passaggi
Google Drive i cui byte hanno già un lettore locale (CAS/Objectstore) o che
non vengono letti da nessuno. Non è un ticket di redesign: ogni voce ha un
call site, una misura e un criterio di accettazione.

## Perché questa wave esiste

Il 2026-12-02 la wave
[`drive-and-objectstore-cleanup`](../drive-and-objectstore-cleanup-2026-12-02/00-INDEX.md)
aveva dichiarato «zero upload Drive a runtime». La misura di oggi dice il
contrario: **401 upload sincroni, 806,3 s e 125,7 MB** tra il 2026-12-05
12:59 e il 2026-12-07 10:00. La policy
`PIPELINE_ARTIFACT_DRIVE_POLICY=deliverables` è attiva nel processo, ma il
payload e il finalizer la bypassano quando il chiamante chiede
`upload_to_drive: true`.

Nello stesso periodo restano altri quattro passaggi Drive evitabili:
le stesse clip scaricate due volte, il listing ricorsivo del pool stock
rifatto a ogni run, gli artefatti VidRush non-immagine classificati come
deliverable, e la consegna sincrona del `final_video`.

## Ticket

| # | Ticket | Priorità | Passaggio Drive | Costo misurato |
|---|---|---|---|---|
| 01 | [01-immagini-entita-upload-drive-sincrono.md](01-immagini-entita-upload-drive-sincrono.md) | **P1** | upload sincrono delle immagini entità | 401 op / 806,3 s / 125,7 MB; 45–233 s su run a freddo |
| 02 | [02-clip-scaricate-due-volte.md](02-clip-scaricate-due-volte.md) | **P1** | doppio download delle stesse clip | ~19 s per 5 clip in `0e9c9ef5`; cresce col numero di clip |
| 03 | [03-listing-pool-stock-senza-cache.md](03-listing-pool-stock-senza-cache.md) | **P1** | `ListFilesRecursive` live sul pool | 17,4 s di `handoff_resolve` in r17b (0,43 s con asset ID concreti) |
| 04 | [04-vidrush-clip-ruolo-intermedio.md](04-vidrush-clip-ruolo-intermedio.md) | **P2** | upload di clip da provider esterni | ~2 s/clip quando il provider è attivo |
| 05 | [05-consegna-final-video-sincrona.md](05-consegna-final-video-sincrona.md) | **P2** | consegna `final_video` bloccante | ~18 s (fino a ~38 s) prima di `SUCCEEDED` |

## Cosa è già locale (non toccare)

Verificato nel codice e nei log: non serve un ticket, serve solo non
regredire.

| Artefatto | Dove vive | Prova |
|---|---|---|
| `final_audio` | Objectstore HTTPS | `runner_phase_overlay_plan.go:117` — «final audio Drive publish skipped» |
| `script.json` | locale di default | upload solo con `publish_script_json_to_drive` |
| overlay `.mp4` | Objectstore locale | 43 upload = 2,4 s in r17b |
| voiceover + `.timing` | locale | scritture 25–107 ms; il `Publisher` non carica su Drive |
| clip finali riscaricate sul Producer | rimosso | relay Master 51 → Drive (`delivery_status: SUCCEEDED`) |

## Stato implementazione (2026-12-07, commit `cbd857251`)

| # | Ticket | Stato | Prova |
|---|---|---|---|
| 01 | immagini entità | **sync eliminato + archivio ASINCRONO implementato**; live dell'archivio ancora da fare (vedi «seconda chiusura» del ticket) | 0 `drive_publish` live `9c79a502`; enqueue transazionale `image.drive_delivery.requested` + GC protetto; `go test -run 'BuildImageArchive|Acquire|SweepGCFiles|CmdGCRefuses' ./internal/app/modules/vidrush/ ./cmd/velox/` |
| 02 | doppio download clip | **RISOLTO** (`cbd857251` + live `9c79a502`: 0 rami `drive_download`) | indice `drive_file_id → sha256`, un solo store e GC che tiene la cache mentre un run è vivo; `go test -run 'CanonicalAssetMaterializer' ./internal/platform/drive/` + `go test -run 'TestCmdGCHoldsClipCacheWhileAJobWorkspaceIsLive' ./cmd/velox/` |
| 03 | listing pool stock | implementato; **live non provato** (nessun listing nella run) | snapshot TTL 10 min, `InvalidateStockListing` e marker su disco per l'ingest cross-process; `go test -run 'ListFilesRecursive' ./internal/platform/drive/` |
| 04 | clip VidRush intermediate | implementato | `artifactRequireDrive` per tutte le famiglie; `go test -run 'IntermediateArtifactMetadata' ./internal/app/modules/vidrush/` |
| 05 | consegna finale sincrona | implementato in `c4fe57a93`, hop rimosso da `optional` in `dea7ff943` | `output.delivery.drive: required\|optional\|none`; `optional` consegna dal Master senza attesa e senza download (`go test -run 'DriveDelivery' ./internal/kernel/script/`, `-run 'PollRender' ./internal/platform/remotejob/`, `-run 'FinalVideo' ./internal/capabilities/scripts/adapters/processor/artifacts/`, `./internal/platform/jobs/local/`) |

Il codice di 01–04 è nel commit `cbd857251` (gate `make verify-main` verde) e
quello di 05 in `c4fe57a93`. Tutti i criteri verificabili nel repository sono
coperti da un test.

## Evidenza live — job `9c79a502` (2026-12-07 14:44:14 → 14:54:17Z)

Prima run `script.generate` eseguita da un binario che contiene `cbd857251`
(Producer `9321c9904`, build 14:41:25Z, `git_dirty=false`): 6 scene, 43
overlay, `SUCCEEDED` in 602,4 s, consegna Drive `delivery_status: SUCCEEDED`.

| Misura | Valore | Letto da |
|---|---|---|
| righe `operation='drive_publish'` | **0** su 1.709 osservazioni (26 tipi) | `run_operation_observations`, run `run_1796654654739630923_49831068765d` |
| immagini entità (acquire / verify / finalize) | 324 / 314 / 307, tutte su Objectstore | idem |
| upload overlay `.mp4` | 43 `objectstore_upload` = 4.215 ms (su Drive sarebbero ~86 s, r17b) | idem |
| materialize degli asset clip/background | 7 rami `registered_local` + 6 `cas_cache`, **zero** `drive_download` | journal `pipelinegen`, `canonical_materializer.materialize.done` |
| `handoff_resolve_ms` | 28.031 ms — **non** < 1 s | `job_results.result_payload.result.remote_final_job.timing` |
| `segment_prep` | 73 segmenti: 35 `cache` + 1 `derived` + 1 `copy` + 36 `encode`, `encode_ms` 206.134 | idem |
| worker remoto | `download_ms` 23.711, `encode_ms` 0, `wait_ms` 44.179, 37 poll | idem |

Conseguenze per ticket:

- **01** — criterio 1 soddisfatto: 307 finalizzazioni di immagini entità con
  zero `drive_publish`. È l'intera quota che il ticket attribuiva agli upload
  di immagini (401 op / 806,3 s / 125,7 MB in tre giorni).
- **02** — criteri 1 e 2 soddisfatti nella forma più forte: non "un solo"
  download per clip, **nessuno**: ogni asset è stato servito dal path
  registrato o dal CAS.
- **03** — criterio **non provato**: la run non ha listato alcuna cartella
  Drive (zero righe `listing`/`stock` nel journal), quindi la cache TTL non è
  stata esercitata. I 7 `resolve` che compongono i 28 s di
  `handoff_resolve_ms` sono `cliprender_pg_asset_resolver` (~5 s ciascuno):
  è latenza del catalogo PostgreSQL, non del listing Drive. Serve una run con
  un pool stock multi-cartella, meglio due entro il TTL di 10 min.
- **05** — la run usa il default `delivery.drive: required`, quindi non prova
  né la consegna senza attesa né l'assenza del download sul ramo `optional`:
  manca una run con `optional`/`none`.
- **fuori wave, misurato qui**: 36/73 segmenti ancora ri-encodati per il
  profilo decoder (`encode_ms` 206.134) — è il ticket
  [05 dell'audit Lean](../audit-lean-20261207/archive/05-avcc-profilo-canonico-unico.md),
  che resta aperto con questa misura.

## Ordine consigliato

1. **02** e **03** — sono cache/local-first, non cambiano il contratto di
   consegna: rischio basso, risparmio immediato su ogni run con clip.
2. **01** — il risparmio più grande, ma richiede di toccare payload/template
   e il fallback URL: farlo dopo aver deciso se la libreria entità deve avere
   un backup Drive asincrono.
3. **04** — una riga di classificazione, si allinea a 01.
4. **05** — la decisione di prodotto è presa (`delivery.drive`); resta la run
   live che prova `SUCCEEDED` senza attesa Drive.

## Regola di chiusura

Vale la regola dell'[indice unico](../00-INDEX.md): un ticket è `RISOLTO`
solo con lo SHA che lo dimostra e il comando/esito che lo verifica. Per
questa wave la prova minima è una run `script.generate` con immagini entità
e pool stock in cui:

- `run_operation_observations` ha **0** righe `operation='drive_publish'`
  (salvo la consegna esplicitamente richiesta);
- `handoff_resolve_ms` è sotto il secondo a cache calda;
- le stesse clip compaiono **una sola volta** nei download del job.

Nessun ticket di questa wave dichiara uno speedup senza quella misura.
