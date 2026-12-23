# Audit tempo — API PipelineGen, 2026-12-23

**Fonte:** `GET /api/jobs?limit=200` alle 09:30Z, filtrato per `created_at >= 2026-12-23`, più `/api/jobs/{id}/full` per il job Whack Timeline e journald del servizio locale. 55 job `script.generate`, 3 `system.cleanup`.

## Verdetto in una frase

Sono stati spesi **3.737 minuti di job-tempo**, di cui **3.130 minuti (83,8%) in coda al lane longform** e **2.362 minuti (63,2%) in job falliti**. Il lavoro utile reale è una minoranza: il problema principale non è la GPU o il Master, ma **attendere e rifare tentativi evitabili**.

## 1. Dove va il tempo

| Classe | Job | Minuti job | % del totale |
|---|---:|---:|---:|
| `script.generate` SUCCEEDED | 12 | 1.375,7 | 36,8% |
| `script.generate` FAILED | 43 | 2.361,7 | 63,2% |
| `system.cleanup` | 3 | 1,7 | ~0% |

### Attesa in coda (creato → iniziato)

| Stato | Job | Attesa media | Attesa mediana | Attesa max | Totale |
|---|---:|---:|---:|---:|---:|
| SUCCEEDED | 12 | 96,3 min | 85,6 min | 222,4 min | 1.155,7 min |
| FAILED | 43 | 45,9 min | 51,2 min | 149,3 min | 1.973,9 min |
| **Totale** | **55** | **56,9 min** | — | **222,4 min** | **3.129,6 min** |

L’attesa è il **84% del tempo dei job riusciti** (1.156 / 1.376 min) e l’**84% di quello dei falliti**. Il configuration corrente è `jobs.script_longform_max_concurrent: 2`; la wave delle 02:12Z (15 job) ha prodotto un’attesa media di 106 min e un massimo di 222 min.

### Lavoro effettivo dei 12 longform riusciti

| Fase | Totale | Media | Max |
|---|---:|---:|---:|
| Attesa lane | 1.155,7 min | 96,3 min | 222,4 min |
| Render locale | 79,9 min | 6,7 min | 27,5 min |
| Final job — esecuzione Master/Worker | 67,4 min | 5,6 min | 6,1 min |
| Final job — wait totale (include coda+exec) | 132,0 min | 11,0 min | 39,4 min |
| Handoff PREPARE/FINALIZE | 6,7 min | 0,6 min | 1,2 min |
| Payload build | 6,2 min | 0,5 min | 1,1 min |

L’esecuzione del final job è stabile (~5,6 min): non è il collo. Il collo è la coda; il render è importante solo quando non c’è cache (Whack Timeline 16,6 min, Saggezza ascolto 27,5 min).

## 2. Fallimenti: quanto costano e dove

| Fase terminale | Job | Minuti totali | Media | Max |
|---|---:|---:|---:|---:|
| `PUBLISHING_DOCUMENTS` | 27 | 1.350,4 | 50,0 | 149,3 |
| `MEDIA_PREFLIGHT` | 12 | 771,8 | 64,3 | 72,0 |
| `RENDERING_VIDEO` | 2 | 235,2 | 117,6 | 180,8 |
| `COMPILING_AUDIO` | 1 | 3,2 | 3,2 | 3,2 |
| `GENERATING_SCENE_TEXT` | 1 | 1,1 | 1,1 | 1,1 |

Codici più frequenti: `PUBLISHING_DOCUMENTS_FAILED` 13, `REMOTE_CAPABILITY_MISSING` 12, `ASSET_NOT_REGISTERED` 6, `PROVIDER_TIMEOUT` 5, `LOCALIZED_RENDER_ENQUEUE_FAILED` 2, `INCOMPLETE_RENDER_SET` 2.

**I 12 `MEDIA_PREFLIGHT` sono il caso più stupido:** 12 job hanno atteso in media 71,6 minuti per poi fallire **istantaneamente** appena iniziati, con `REMOTE_CAPABILITY_MISSING: video_source_certification.v1`. Un controllo fatto dopo l’attesa invece che al submit.

**I 27 `PUBLISHING_DOCUMENTS` sono i più costosi:** 1.350 minuti per scoprire alla fine errori che potevano essere bloccati prima: `source_range_out_of_bounds` (4,791666 s richiesti vs 4,041667 s certificati), `asset_not_registered`, `remote PREPARE HTTP 404`, `ffprobe timeout`, `INCOMPLETE_RENDER_SET`.

## 3. Tentativi duplicati — la cosa più stupida di oggi

55 submit per **15 famiglie video uniche**. 40 submit falliti. Circa **2.362 minuti** spesi in tentativi che non hanno prodotto nulla.

| Video | Tentativi | Falliti | Minuti falliti |
|---|---:|---:|---:|
| Whack100 — timeline | 8 | 7 | 293,3 |
| Saggezza — pensiero critico | 6 | 6 | 313,2 |
| Whack100 — bond | 6 | 6 | 323,1 |
| Whack100 — clips | 6 | 6 | 295,7 |
| Saggezza — conoscenza | 4 | 3 | 307,0 |

Le stesse famiglie sono state rilanciate con lo stesso difetto deterministico: capability mancante, stock bounds, asset non registrato, PREPARE 404. Il retry change solo il numero di tentativo.

## 4. Errori e rumore evitabili

- **`asset.certification.decision` senza handler:** 15.290 errori `/giorno` nel media outbox worker (`no handler registered for event type`). Evento emesso da `internal/platform/postgres/media/committer.go:401` ma non consumato. È puro spreco di log e retry.
- **Capability dichiarata senza rotta:** la `GET /api/v1/jobs/capabilities` dichiarava `overlay_projection_finalize`, ma il Master avviato con PipelineGen invece di DataServer non serviva `POST /api/v1/jobs/pre`. Risultato: 3 job Whack a `PUBLISHING_DOCUMENTS` con 404.
- **Finalizer v1.4.94:** dopo la certificazione sorgente l’hash del piano cambiava e il commit veniva rifiutato come riuso di chiave idempotente. Corretto in v1.4.95.
- **Prefetch diagnosis stale:** `prefetch_preparation_waiting: prepared=407 required=422` era rimasto nel journal anche dopo che 422/422 asset erano verificati; il vero blocco era il finalizer. Ha fatto perdere tempo di diagnosi.
- **Soft-floor ri-validato:** `chapter-15` era stato accettato con `word_budget_policy=soft_floor` (134 parole vs minimo 141), poi il percorso clip-only lo ha rivalidato e ucciso 3 ms dopo. Bug in `validateSegmentTextsWithSoftFloor`: non passa `tolerated` a `validateClipOnlySegmentTexts`.
- **Stock folder sbagliato:** i payload Whack usavano la cartella “Corrado Malanga” (`1cNmJ…`) con 19 warning `la cartella non appartiene al prodotto`. Preflight verde, ma semantically sporco.
- **Prewarm sprecato:** 771 MB di asset offerti e non usati dal piano finale nei 12 job riusciti.
- **Poll remoti:** 385 `GET /api/v1/jobs/{id}`, ~32 per job, con ~25 s di long-poll lato Master.

## 5.cosa cambiare, in ordine

### P0 — controlli prima del fan-out

1. **Preflight capability reale, non dichiarata.** In `/api/script/preflight` fare una probe della rotta `POST /api/v1/jobs/pre` (payload vuoto → 400 atteso, 404 = blocco) e della capability `video_source_certification.v1`. Critere: nessun job raggiunga `PUBLISHING_DOCUMENTS` con PREPARE 404 o capability mancante; rejected in <1 s.
2. **Stock bounds e asset registration in preflight.** Per ogni `stock_bindings`/finestra sorgente verificare `source_in + duration <= durata certificata` e che l’asset sia `assembly-ready`. Criterio: zero `source_range_out_of_bounds` e zero `asset_not_registered` a FINALIZE.
3. **Fix soft-floor clip-only.** Passare `tolerated` a `validateClipOnlySegmentTexts` e non rivalutare il `belowMin` per gli indici già accettati. Aggiungere test unitario con candidato soft-floor accettato che passa la gate finale.
4. **Handler per `asset.certification.decision`.** Registrare consumer/ack o rimuovere l’emissione finché non serve. Criterio: 0 errori in 24 h.

### P1 — tagliare l’attesa e i retry

5. **Lane longform con misura, non per istinto.** 2 corsie sono già il target A/B, ma oggi danno 96 min di coda media. Prima di passare a 3, misurare saturazione Ollama/GPU/handoff con la wave delle 02:12Z; in parallelo spostare fuori dal lane tutti i controlli deterministici (capability, stock, word budget). Criterio: p50 coda <15 min senza `PROVIDER_TIMEOUT`.
6. **Delivery restart separato.** Aggiungere un endpoint per ripubblicare un artifact già verificato per SHA, senza rieseguire rendering né final job. Criterio: un `BLOCKED_AUTH` non crei un secondo final job.
7. **Guardia ai retry duplicati.** Bloccare un nuovo submit per `project + payload_sha256` quando l’ultimo job è fallito con errore deterministico e il payload non è cambiato. Criterio: al massimo 2 tentativi per video/giorno.
8. **Long-poll lato Master.** Usare `?wait=25s` sullo status del final job invece di 32 GET/job. Criterio: -90% richieste.

### P2 — pulizia

9. **Prewarm mirato:** costruire il manifest solo dagli asset che il piano userà; oggi 771 MB sprecati.
10. **Validare appartenenza cartella stock al progetto** in preflight con errore, non warning.
11. **Ripulire lo stato prefetch stale** quando l’issue è più vecchia dell’ultimo `TASK_RESULT` riuscito.

## Nota sul Whack Timeline

Il percorso è poi andato a buon fine: job padre `job_1798014761845405506_521fa912` **SUCCEEDED**, Drive `1ra_axQW8q1Fq0bVTkxYofRPiR40xVlQG`, MP4 716.504.952 byte, SHA `0e4495b3a40336bebae9b0b1c4fb68be58d6b94496116f6c352dd837637cd448`. Il `BLOCKED_AUTH` del primo final job non ha richiesto un nuovo rendering.

## Aggiornamento 2026-12-23 — interventi implementati

Dopo il riscontro operativo sono stati implementati e verificati:

1. `remotejob.Client.CheckFinalJobRoutes`: probe `OPTIONS` su PREPARE/FINALIZE prima del submit; la capability da sola non basta più.
2. Stock bounds in preflight: `StockPreflightRef` carries `start_ms`/`end_ms`, il gate confronta la durata certificata dei binding diretti e la durata minima del pool; le finestre overflow vengono bloccate prima del render.
3. Soft-floor clip-only: `validateClipOnlySegmentTexts` riceve il set `tolerated` del ledger.
4. `asset.certification.decision`: evento canonicalizzato in `internal/kernel/event`, constants riexport in pgmedia e consumer ack-only registrato nel worker; handler locale rimosso dal file ops che rompeva il gate credenziali.
5. `RemoteFinalJobAdapter.RestartDeliveryBySHA`: ri-attacca un final job esistente solo se lo SHA combacia, senza PREPARE/FINALIZE.
6. Guardia retry duplicati: max 2 tentativi terminali per `project + payload_sha256` in 24 h, sia in preflight sia in submit; adapter SQLite su `job_payloads`.
7. Long-poll: già presente nel client (`PollLongWait=25s`, 385 GET oggi dovuti a fallback Master); verificato con test dedicati, nessuna modifica necessaria.
8. Gate durata clip Intro/Outro: gli overflow non bloccano più il submit; `ResolveClipPlaybackWindow` e `ApplyFixedPlaybackWindow` clampano sulla sorgente certificata e il preflight emette warning.

Test: `go test ./...` verde, `go build ./...` OK, servizio riavviato; i tre payload clip-only Whack100 v3 passano payloadlint e preflight con `ok=true`, `errors=0`.
