# Ticket aperti al 2026-12-12 19:41Z — cosa manca per chiudere ognuno

**Scopo:** un solo posto che risponde a tre domande per ogni ticket ancora
aperto: *cosa è già fatto*, *cosa manca esattamente*, *quale comando o prova lo
chiude*.
**Fonte dello stato:** [`00-INDEX.md`](00-INDEX.md) (stato) e i singoli ticket
(evidenza). Questo file non sostituisce il ticket: dice cosa resta da fare.
**Regola di chiusura:** un ticket è `RISOLTO` solo con uno SHA **e** un comando
con il suo output. Un fix nel binario senza prova live resta `APERTO`.
**Non contano come aperti:** i ticket archiviati (`archive/`) e le wave
`CHIUSO-IN-SEDE` (`produzioni-20261206`, `ops-hardening-2026-11-26`,
`de_gennaro_contorno_20261204`, `drive-and-objectstore-cleanup-2026-12-02`,
`stock-belen-stefano-20261210`).

---

## 1. Stato misurato oggi (non dedotto)

Comandi eseguiti il 2026-12-12 alle **19:39–19:41Z** dal checkout `refactored/`:

```text
$ git log -1 --format='%h %ci %s'
8ea41e9a5 2026-12-12 19:40:19 +0000 test(audio): guard probed clip duration units
$ git rev-parse --short origin/main        → 8e23c8164
$ git rev-list --count origin/main..HEAD   → 1      (fino alle 19:39Z era 0: main era pushato)
$ git status --porcelain | wc -l           → 14     (alle 12:00 erano 15; alle 11:53 erano 103)
$ curl -s -o /dev/null -w '%{http_code}' http://127.0.0.1:8000/ready → 200
$ curl -s http://127.0.0.1:8000/health | jq -r '.release_sha, .build.git_commit, .build.build_time, .build.started_at, .build.pid, .build.binary_sha256'
8317b62b7 / 8317b62b7 / 2026-12-12T18:23:55Z / 2026-12-12T18:27:13Z / 288282 / 8bb49979c72f24a7…
$ git rev-list --count 8317b62b7..HEAD     → 5
```

Conseguenze operative:

| Fatto | Effetto sui ticket |
|---|---|
| Il Producer gira **`8317b62b7`**, costruito alle 18:23:55Z, `git_dirty=false`, `/ready` 200 | Il deploy del Producer **non è più il blocco**. I ticket che aspettavano «deploy del fix» ora aspettano solo la **prova live**. |
| Il binario live è **5 commit dietro HEAD** (`8ea41e9a5`) | I fix più recenti non sono in produzione: vanno ricostruiti e distribuiti. |
| `main` era a **0 commit di scarto** da `origin/main` alle 19:39Z, ora 1 (un commit nuovo) | Il ticket `consolidation-20261211/02` (push) è chiuso per il Producer; resta da verificare Master 51/Worker 57. |
| L'albero condiviso ha **14 file sporchi**, tutti in `semantic-benchmark-20261212/` (docs + `results/`) | Non è WIP di codice: nessun rischio di deploy attribuito a un commit sbagliato. Un'altra sessione lavora in parallelo. |
| L'albero **si muove mentre si scrive** (HEAD è cambiato alle 19:40 durante questa verifica) | Ogni numero di questo file vale al minuto indicato, non oltre. |

### 1.1 Quali fix sono davvero nel binario live

Verificato con `git merge-base --is-ancestor <sha> 8317b62b7`:

| Commit | Fix | Nel binario live |
|---|---|---|
| `ec003941c` | Postmortem Belén/Stefano 14 ticket (PTS, WPM, lock deploy, gate) | **sì** |
| `059cb69aa` `207195c7a` `e61ad3498` `38df7e741` | Entity-image 06/08/09 + motion card-anno | **sì** |
| `bcf329e9a` `52320b2ac` | `INCOMPLETE_RENDER_SET` + sottotitoli delivery in batch | **sì** |
| `f796185a5` | SFX 300 ms, fallback famiglia | **sì** |
| `d1b758a65` | Preflight canali non pubblicabili (`audit-lean/16`) | **sì** (ma serve lo scope M2M) |
| `cbd857251` `c4fe57a93` `dea7ff943` | Drive → locale + `destination.drive` | **sì** |
| `6738fb956` `d177b02c1` `f92d4ac3a` | Prewarm t=0, split PREPARE, epoca renderer | **sì** |
| `22ee66ac2` `46ff765e1` `62106c09d` `f8a209bfe` | Audio a segmenti, cache NER, InstaEdit, build isolated | **sì** |
| `b6eff183c` | Cursore stock pool + parsing PTS (cross-repo #2/#3) | **sì** |
| `14e44879f` | `audit-lean-180/02` probe TTS pre-fan-out | **NO** — non è antenato del binario live |

**Lettura:** quasi tutto il codice di dicembre è in produzione. Quello che manca
non è più «committare e deployare», è **riprodurre la prova live** su un job
nuovo, oppure ottenere un accesso che questa shell non ha.

---

## 2. I cinque blocchi esterni (sbloccano il 70% dei ticket aperti)

Nessun ticket di questa lista si chiude senza almeno uno di questi cinque
accessi. Sono elencati in ordine di quanti ticket sbloccano.

| # | Blocco | Cosa serve | Ticket che sblocca | Come si prova |
|---|---|---|---|---|
| B1 | **Deploy Master 51 / Worker 57** | Accesso SSH (`perf-audit-20261210/34`), `integration/20261211` di `VeloxEditiingg` mergiata, restart 51 e 57 | `incident-2026-12-09/01,02,06,08,11,12,14`, `incident-2026-12-10/03`, `perf-clips/09,13`, `asset-prewarm/06`, `cross-repo/16,17,18,19`, `belen-stefano-postmortem` rollout, `audit-strutturale A1/A2/A3` | `POST /api/v1/health` su 51 e 57 con `release_sha` nuovo + canary corto e >30 min |
| B2 | **Scope M2M `social.channels.read`** | Concessione sullo scope della chiave M2M del Producer sul Master | `audit-lean-20261207/16`, `incident-2026-12-09/09,17` | Preflight di un payload con canali non pubblicabili → 200, non 403 `m2m_scope_rejected` |
| B3 | **Cartella Drive stock di test** | Una cartella dedicata dove un job stock può scrivere con `persist=false` | `final-acceptance-20261210/05`, `perf-clips-20261210/14` (Test 5) | Job stock completo su quella cartella, 0 asset in libreria |
| B4 | **PostgreSQL `pipelinegen_media` dalla shell** | `TEST_POSTGRES_DSN` o esecuzione dentro la rete del Producer | `consolidation-20261211/03,07`, `perf-clips/14`, `2026-12-11-saucedat-stock` (2 test integrazione), `cross-repo/04,15,20,21` | `go test -run Test... ./internal/platform/postgres/media` senza `SKIP` |
| B5 | **Accesso GPU / lane VRAM** | Host con GPU libera per misure di concorrenza | `totti-ilary/31`, `audit-lean/14`, `perf-garlasco/06`, `cliprender-styles/07,10` | 5 run sequenziali senza `CompositeNode`/framebuffer + timing per frame |

---

## 3. Dettaglio per wave

### 3.1 Packet-copy Albano — P0 bloccante
Ticket: [`2026-12-07-render-packet-copy-avcc-asset-condiviso.md`](2026-12-07-render-packet-copy-avcc-asset-condiviso.md)

| Cosa è fatto | Cosa manca | Prova che chiude |
|---|---|---|
| Il Producer non ripiega più sulla codifica locale, certifica il frammento prima della cache e riporta segmento/asset/Drive ID/SHA. Preflight stock legge `assemblyready` dal catalogo. Il tipo `bgm6.mp3` è noto (è un MP4). | (1) **Normalizzare e re-indicizzare il clip Drive `1C83J9yAfugKqeJGRQhGHWpCTt1hvdLG5`** (`post_segments[2]`, `scene-3-sanremo`): è l'unico ancora non assembly-ready. (2) **Eviction della cache `cb391896…`** sul Worker 57 con comando documentato. (3) Nella `PACKET_COPY_FAILED` mancano `source_asset_id`, indice/segmento e stream trovati: serve la mappa SHA cache → asset sorgente. (4) Il file `data/media/sound_effects/bgm6.mp3` è ancora un MP4. | `ffprobe -v error -select_streams v:0 -show_data_hash sha256 -show_entries stream=extradata_hash` sul `.bin` → `7201ce80…ae5a`; poi `scripts/submit-and-poll.sh ops/jobs/generated/albano-romina-20261207-6scenes-r4e-giuseppe-basso.json albano_romina_20261207 r4e-replay 3600` → `SUCCEEDED`; `ffprobe` di `bgm6.mp3` → solo `audio` |

### 3.2 Incidente 2026-12-09 (deploy + prove)
Ticket: [`incident-2026-12-09/00-INDEX.md`](incident-2026-12-09/00-INDEX.md)

Il codice è nel repo e **nel binario live** per la parte Producer. Manca la
certificazione sui consumer remoti e le prove 1–7 del ticket 16 §15.

| Ticket | Cosa manca | Prova che chiude |
|---|---|---|
| 01 probe ffprobe | Deploy del fix sul **Worker 57** (il Producer ce l'ha) | Canary >30 min senza `PROBE_*`, con `probe_ms` e `recovered_from` |
| 02 split-brain | Prova live che una seconda istanza non reclama job | Avvio di una seconda istanza → esce, nessun job reclamato; `pipelinegenctl` vede `MainPID == /health.build.pid` |
| 03 build rotta (`progressive.mp4`) | `make verify-clean-build` su clone pulito in CI | Job CI `verify-clean-build` verde su un clone senza fixture locali |
| 04 GOP grid | Replay del payload r4 sul binario nuovo | Job `SUCCEEDED` con invariante GOP rispettata nel piano compilato |
| 05 cache overlay vs Objectstore | Replay con overlay **riusati** (non rigenerati) | Secondo job con overlay riusati, `HEAD` deduplicata, 0 ri-render |
| 06 preflight falsi verdi | Deploy (fatto) + replay dei 5 casi che erano verdi per errore | I 5 payload ora rifiutati o verdi legittimi, con codice d'errore esplicito |
| 07 timeout LLM | Deploy (fatto) + un longform con `VELOX_SCRIPT_TOTAL_TIMEOUT` | Longform >30 min senza idle watchdog, `auto_beats` presenti |
| 08 release tree, `/ready`, disco | Deploy «strict» + soglia disco proporzionata | `/ready` 200 con `release_sha` = binario su disco; guardia disco scatta sotto soglia |
| 09 Drive >512 MB, M2M | **Solo lo scope M2M** (B2) | Upload >512 MB con resume + preflight 200 |
| 11 durata | Deploy (fatto) + run che avrebbe dato shortfall | `DURATION_SHORTFALL_AT_RUNTIME` non scatta e la durata è nel budget |
| 12 stock diversity | Deploy (fatto) + run con 2 clip per 6 scene | `STOCK_DIVERSITY_TOO_LOW` scatta sul payload vecchio, non sul nuovo |
| 14 telemetria tempi | Deploy (fatto) + `job-timings` su un job nuovo | Riepilogo tempi completo a fine run |
| 16 run Saviano/Garlasco | Le **prove 1–7 del §15**: preflight HTTP su v2/v3/v8/v9d, 3 longform concorrenti, SHA dei tool dopo il deploy, replay v7 con ≥89/90 cache hit | I 7 esiti incollati nel ticket |
| 17 piano multi-host | Deploy worker, scope M2M, split PREPARE (in release), avcC, DB, misure GPU | `remote_execution_ms` p50 misurato su 51/57 dopo il deploy |

### 3.3 Incidente 2026-12-10 — ticket 03 (P0)
Ticket: [`incident-2026-12-10/03-remote-final-job-cancelled-asset.md`](incident-2026-12-10/03-remote-final-job-cancelled-asset.md)

| Cosa è fatto | Cosa manca | Prova che chiude |
|---|---|---|
| Diagnosi completa: due remote job `CANCELLED` con errore vuoto in `asset_preparation`, causa = **sessione/lease del Worker 57**. Il retry è già fallito. | **B1**: accesso SSH per ispezionare la sessione del Worker 57 e rinnovare il lease; poi retry del payload con lo stesso `idempotency_key`. | `GET /api/v1/jobs/<id>` sul Master con stato `RUNNING` oltre i 30 min e reconcile nello stesso tick; poi il remote job arriva a `SUCCEEDED` |

### 3.4 Audit Lean 2026-12-07
Ticket: [`audit-lean-20261207/00-INDEX.md`](audit-lean-20261207/00-INDEX.md)

| Ticket | Stato | Cosa manca | Prova che chiude |
|---|---|---|---|
| 01 build contention | codice in release | Un payload live costruito con `sudo scripts/build-isolated.sh` e la prova su 24 h | Build in `velox-build.slice`, `exit=0` sotto 20 s, nessun job toccato |
| 02 InstaEdit 429/409 | codice in release | **Replay dei 60 job falliti** in dead letter; il 409 va interpretato come «stessa chiave + corpo diverso» | 0 job in dead letter sulla chiave InstaEdit, `RecoveredFromConflict` nei log |
| 03 fix non distribuiti | chiuso per il Producer | Verifica live di Master 51 / Worker 57 (B1) | `/health` su 51/57 con SHA atteso |
| 04 cache `scene_analysis` | in release | Una run reale con **6/6 `cache_hit`** | Righe `semantic cache` = 6 hit, 0 miss sulla seconda run |
| 07 preflight dry-run | parziale, 4/5 replay rifiutati | r12 non è compilabile (l'asset non è nel payload) e r13 è un guasto di provider: serve **un payload nuovo con l'asset dentro** e la sottocartella Drive (12) | `TestFinalJobPlanReplay` verde sul payload nuovo + dry-run `ok` |
| 08 handoff pre-audio | aperto | Separare PREPARE dal render finale e trasferire **una volta sola**. Il codice `6738fb956` copre lo split, manca la prova che il trasferimento sia unico | `split_overlap_ms > 0` e `artifact_download_ms` ≈ 0 su un longform |
| 12 payload/cartella Drive | parziale | Adottare il template: rigenerare i **31 payload** esistenti dal template parametrico | `velox payload render` su tutti, 0 warning di claim al preflight |
| 14 immagini VLM off | decisione di prodotto | Scegliere modello di embedding, reference e coda; il contratto `image_verification` non esiste | Decisione scritta + misura di selezione immagini, nessuna modifica a 0,75 nel frattempo |
| 15 Master 51 | P3 | **Credenziale SSH** (B1) | `ssh` al 51, copia del DB, 3 controlli read-only |
| 16 canali non pubblicabili | codice in release | **Solo lo scope M2M** (B2) | Preflight canali → 200 invece di 403 |

### 3.5 Audit Lean 180
Ticket: [`audit-lean-180-20261207/00-INDEX.md`](audit-lean-180-20261207/00-INDEX.md)

| Ticket | Cosa manca | Prova che chiude |
|---|---|---|
| 02 TTS 907 s | Il probe pre-fan-out **non è nel binario live** (`14e44879f` non è antenato di `8317b62b7`): serve ricostruire e distribuire. Resta il **fallback whole-scene** non implementato. | Run TTS con probe che rifiuta prima del fan-out; fascia oraria senza 907 s per scena |
| 06 fasi non misurate | `remote_final_job` è chiuso (5 operation, 183%). Resta **`ollama/generate`**: nessuna operation sotto quel nome | Operation `ollama/*` visibili in `run_operation_observations` su una run nuova |
| 07 482 file Drive | **Decisione operativa irreversibile**: quali dei 325 gruppi deduplicare e chi tiene i riferimenti | Gruppi scelti, quarantena eseguita, catalogo con 0 riferimenti rotti |

### 3.6 Bonifica Wave 2 — resta solo debito misurato
Ticket: [`bonifica-wave2-2026-11-27/00-INDEX.md`](bonifica-wave2-2026-11-27/00-INDEX.md)

| Voce | Cosa manca | Prova che chiude |
|---|---|---|
| P0-2 (BLOCKED) | Pubblicare una release BrainRust che contenga il planner del worktree `ec9d2b7` e aggiornare il pin | `make rust-fetch` pulito + `TestSemanticEngineRealBinary*` verdi con il pin pubblico |
| #13 alias legacy (PARTIAL) | Scansione di raggiungibilità aggiornata prima di cancellare i 13 simboli | Report di raggiungibilità + dead-code guard ancora verde a 214 |
| #14/15/17 cyclo (OPEN) | Ridurre `StyleParams` 63, `ClipRenderPlanV1.Validate` 62, `submitFinalJob` 52 a ≤40: è refactor, nessun fix funzionale | `go run ./cmd/cyclo-budget -check` con baseline abbassata |
| #16 `ProcessAsset` | Da 55 a 50: resta sopra 40 | Idem |
| #19 `-race` | Suite completa sotto `-race` non rieseguita; immutabilità overlay per-campo | `go test -race ./internal/... ./pkg/...` verde |
| #20 query cache | Manca la misura delle query di revisione per batch | Contatore query per batch su una run con cache hit |
| #21 dipendenze | Conteggio 142→≤120 mai prodotto | `archcheck` con il conteggio allegato |
| #9 `OverlayPlanningInput` | L'input clona per campo, non per tipo: `document()` ricostruisce un `GenerateResult` completo | Un tipo immutabile con test che vieti la copia per campo |

### 3.7 Baseline 2026-12-03
Ticket: [`2026-12-03-baseline-audit-closure/00-INDEX.md`](2026-12-03-baseline-audit-closure/00-INDEX.md)

| Residuo | Cosa manca | Prova che chiude |
|---|---|---|
| A — CI non provata | Un push autorizzato con `main` pulito; oggi il push è permesso (0 commit di scarto alle 19:39Z) ma il job CI non è mai stato osservato | Run GitHub Actions verde sul commit pushato, link incollato |
| Criterio 4 — `golangci-lint` | Il binario non è installato sull'host | `golangci-lint run ./...` con 0 issue, oppure la decisione di pinnarlo in CI |
| 4 criteri «non misurati» | Sono quelli che richiedono `TEST_POSTGRES_DSN` (B4) | I test PostgreSQL senza `SKIP` |

### 3.8 Speed wave 2026-12-04
Ticket: [`2026-12-04-speed-wave/00-INDEX.md`](2026-12-04-speed-wave/00-INDEX.md)

| Ticket | Cosa manca | Prova che chiude |
|---|---|---|
| 01 split PREPARE (BLOCCATO) | Il piano base incorpora `FinalAudio`: un PREPARE anticipato non è valido senza un **contratto Master v2** («prepare without final audio») | Protocollo v2 scritto + `split_overlap_ms > 0` su un longform |
| 07 placement cache-aware (BLOCCATO) | Il patch va applicato **nel repo `DataServer`**, che non è in questo workspace (B1) | `remote_execution_ms` p50 60–98 s → 20–30 s |
| 02–04 (misura) | Codice `DONE`: mancano le misure — una run stock da 75 clip (sparizione Whisper/`asset.text.materialize`) e l'A/B TTS verso 12 | Le due misure nel ticket con i numeri |

### 3.9 Structural fixes 2026-12-03
Ticket: [`structural-fixes-2026-12-03/00-INDEX.md`](structural-fixes-2026-12-03/00-INDEX.md)

| Ticket | Cosa manca | Prova che chiude |
|---|---|---|
| 01 zero re-encode | Ha già una run `encode=0` (61/61 copy). Mancano `split_prepare_ms` e la **verifica frame-by-frame** | Confronto frame SSIM/PSNR sul master consegnato |
| 07 Master 51 Drive/auth/cache | Solo lato Producer: relay Drive da 77, auth M2M, reconciler 9.041 righe `READY/local`, CAS hit | Merge + deploy su 51 (B1), 0 righe orfane, hit ≥95% |
| 02–06, 08 | Implementati e testati localmente: manca un **longform reale** che li eserciti tutti | Un longform con clip di contesto limitate, GOP corto, TTS isolato, word budget rispettato |

### 3.10 Drive → locale
Ticket: [`drive-locale-20261207/00-INDEX.md`](drive-locale-20261207/00-INDEX.md)

| Ticket | Cosa manca | Prova che chiude |
|---|---|---|
| 01–04 | In release (`cbd857251`). Mancano le misure live su run nuove | `run_operation_observations`: 0 upload sincroni entità, 0 doppio download, 0 `ListFilesRecursive` sul pool |
| 05 consegna `final_video` | `dea7ff943` in release; resta la misura di `optional` (consegna dal Master senza rientro sul Producer) | `output.delivery.drive: optional` su un job: `SUCCEEDED` senza attesa e senza composito sul Producer |

### 3.11 Crime Today (De Gennaro)
Ticket: [`crime-today-reruns-2026-11-30/00-INDEX.md`](crime-today-reruns-2026-11-30/00-INDEX.md)

| Ticket | Cosa manca | Prova che chiude |
|---|---|---|
| 01 diversità clip | Controllo **sistemico**: la rotazione è mitigata a mano in r6, non c'è una regola che vieti due estratti consecutivi dalla stessa sorgente | `STOCK_DIVERSITY_TOO_LOW` scatta su un payload con la stessa sorgente ripetuta |
| 02 ASS localizzato | Causa radice: nessun validatore rifiuta un ASS senza `[Script Info]` prima del render | Test: ASS malformato → rifiuto al preflight con codice dedicato |
| 03 conteggi render | `successful=expected` **e** `failed=2` nello stesso job: l'insieme non è più coerente. `bcf329e9a` chiude il caso correlato ma non questa causa | Un job con un render fallito non può dichiarare `successful=expected` |

### 3.12 Totti/Ilary — residui
Ticket: [`totti-ilary-certification-2026-11-30/00-INDEX.md`](totti-ilary-certification-2026-11-30/00-INDEX.md)

| Ticket | Cosa manca | Prova che chiude |
|---|---|---|
| 25 timing pin/palette mappe | Il renderer semplifica la palette e non porta il timing per-pin | Frame con due pin in tempi diversi e colori distinti |
| 26 asset Drive autenticato | Il preflight locale **non prova** che il Worker 57 riesca a scaricare l'asset: R3 ha preso un redirect `ServiceLogin`, R4 è passato per caso | Preflight `worker-fetch` che fallisce chiuso; poi un job che scarica l'asset al primo tentativo |
| 31 VRAM/timeout | Budget certificato, `ed8ccdb7b` installato; manca la **certificazione VRAM** (B5) | 5 run sequenziali senza `CompositeNode`/framebuffer |
| 35 velocità multilang | Il receipt conteneva ancora `artifact_url` del Master (`artifact_download_ms` ~42 s): mancano salto diretto Master→Drive e cache Visual Asset Pack cross-lingua | `artifact_download_ms` ≈ 0 su un job ID/Multilang |
| 36 igiene Git + deploy Chronon | Igiene chiusa; resta il deploy di `chronon3d_cli` e la certificazione VRAM | Binario installato con SHA e 5 run puliti |

### 3.13 Mike Tyson 10 lingue
Ticket: [`mike-tyson-10lang-2026-11-28/00-INDEX.md`](mike-tyson-10lang-2026-11-28/00-INDEX.md)

| Ticket | Cosa manca | Prova che chiude |
|---|---|---|
| 01 certificazione progressiva | Il rollup: EN/IT non ancora certificati end-to-end | Un canary EN e uno IT `SUCCEEDED` con criteri del ticket |
| 02 qualità render localizzati | Nessun fix autonomo: raccoglie l'esito delle lingue | Tabella 10/10 lingue con esito |
| 06 mappa dinamica >5 min | Il fix è locale; manca la certificazione live | Render con mappa dinamica sotto il timeout |
| 08 densità short EN | Il fix è locale; manca lo **smoke positivo** | Short EN con ≥10 momenti per scena |

### 3.14 Accettazione finale
Ticket: [`final-acceptance-20261210/00-INDEX.md`](final-acceptance-20261210/00-INDEX.md)

| Residuo | Cosa manca | Prova che chiude |
|---|---|---|
| Test 5 stock (BLOCCATO) | **B3**: una cartella stock di test, perché il payload scrive con `persist=true` (120 asset in libreria) | Job stock su cartella dedicata, 0 asset in libreria, `SUCCEEDED` |
| Test 7 NVENC | Dipende da `perf-extraction/05`: l'identità `avcC` NVENC non è quella canonica | Terza identità misurata o ricetta nativa Chronon3d |

### 3.15 Audit strutturale 2026-12-09
Ticket: [`audit-2026-12-09-strutturale/00-INDEX.md`](audit-2026-12-09-strutturale/00-INDEX.md)

| Item | Cosa manca | Prova che chiude |
|---|---|---|
| A1 worker 57 (muxer/ffprobe) | Deploy + canary (B1) | Canary con SHA-256 e `probe_ms`, nessun `PROBE_*` |
| A2 clean build submodule | URL `RenderginGen.git` in `.gitmodules` (refuso) + inventario SHA di 4 repo | `git submodule status` coerente, inventario nel ticket |
| A3 split-brain | Prova «seconda istanza non reclama job» sull'host | Seconda istanza esce senza reclamare |
| B3/B4/B5 | Misure su host 77/51/57 (B1) più la misura del costo del client che calcola lo spazio da sé | Numeri nelle tabelle B |
| C2/C3 | Misure di saturazione CPU/GPU/I/O (B5) | Profilo di un longform con fasi non affamate |
| D2 | `DEFERRED` vs `FAILED`: semantica uniforme sul polling remoto | Un deferral remoto produce lo stesso stato di un deferral locale |
| D3/D4/D5 | Contatori per scena e trace letti su job nuovi | Trace con `scene_ready_wait` per scena |

### 3.16 Perf clip e stock 2026-12-10
Ticket: [`perf-clips-20261210/00-INDEX.md`](perf-clips-20261210/00-INDEX.md)

| Ticket | Cosa manca | Prova che chiude |
|---|---|---|
| 05 stock publish | In release; manca la misura della coda publish | Coda publish al prossimo job stock <30 s |
| 09 lease TTL (P0) | **Renew del task lease lato Master** — è nel repo `DataServer` (B1) + deploy | Final job >30 min senza `LEASE_EXPIRED` |
| 10 probe 20 clip | 207 s contro target 120 s; `segment_fanout` 99,85%. Manca il profiling del fan-out | 20 clip sotto 180 s con il breakdown per fase |
| 13 renew final job (P0, esterno) | Stessa cosa del 09, lato Producer: heartbeat del lease | Idem |
| 14 deploy e test live | Il binario live **contiene** `bcf329e9a` e `52320b2ac`: restano le misure E2E e la cartella stock (B3) | I 4 criteri live di 11/12/10/05 |
| 15 drift submodule | Modifiche non committate in BrainRust/RenderingGen/VeloxEditiingg, 2 commit Master non pushati | `git status` pulito nei 4 repo + push |

### 3.17 Perf estrazione 2026-12-10
Ticket: [`perf-extraction-20261210/00-INDEX.md`](perf-extraction-20261210/00-INDEX.md)

| Ticket | Cosa manca | Prova che chiude |
|---|---|---|
| 01 Whisper daemon | Lo script è nel working tree, la **unit non è versionata** in `scripts/systemd/` | Unit nel repo + `systemctl cat` coerente |
| 02–04 | `perf-clips/01–04` coprono gli stessi punti e sono in release: restano le misure | Le misure sul prossimo job clip/stock |
| 05 NVENC | Identità `avcC` misurata `d188d02a…`, diversa dal canonico | Terza identità o ricetta nativa |
| 06 pipelining stock, 07 staging, 08 identità ASR, 09 `write_summary` | Misure live e, per 06, la decisione sul pin di concorrenza | Numeri nelle tabelle |

### 3.18 Perf longform Garlasco 2026-12-09
Ticket: [`perf-garlasco-longform-20261209/00-INDEX.md`](perf-garlasco-longform-20261209/00-INDEX.md)

| Ticket | Cosa manca | Prova che chiude |
|---|---|---|
| 01 lane GPU | `lane_wait ≈ render` con GPU al 19%: serve la configurazione `gpu_lanes>1` **e** la misura (B5) | `lane_wait_ms` < 20% di `render_ms` su un longform |
| 02 doppia codifica | `native_avcc_sha256: []`: il render NVENC non produce ancora l'identità canonica | Canone: un solo encode, `canonicalSingleWindow=true` |
| 03 65 unità di render | Coalescing editoriale: è una decisione, non un fix | Payload con unità coalesciate e durata rispettata |
| 06 blur/CPU | Serve il timing per frame (B5) | Blur sotto il 5% del frame time (come da WONTFIX `cross-repo/28`) |

### 3.19 ClipRender demo 2026-12-10
Ticket: [`cliprender-demo-20261210/00-INDEX.md`](cliprender-demo-20261210/00-INDEX.md)

| Ticket | Cosa manca | Prova che chiude |
|---|---|---|
| 02 audio mono vs stereo | Workaround attivo; il contratto stereo non è risolto | Un clip render mono accettato dal contratto senza workaround |
| 03 delivery Drive | L'upload è manuale: la modalità automatica per `clip.render` non è attiva | `clip_render_delivery_mode` diverso da `object_store` con file su Drive |
| 04 trim nel payload | Ora è risolto (trim nel payload, `cliprender-styles/04`); resta la chiusura formale del ticket | Render con trim non a zero e cue rebasati |

### 3.20 ClipRender stili 2026-12-11
Ticket: [`cliprender-styles-20261211/00-INDEX.md`](cliprender-styles-20261211/00-INDEX.md)

| Ticket | Cosa manca | Prova che chiude |
|---|---|---|
| 02 manifest font | Il gate verifica il vocabolario, **non l'esistenza del file**; manca il manifest/hash dei font | Un font mancante rifiutato al preflight; manifest con SHA |
| 05 trim nativo | RenderingGen non taglia nativamente: c'è una generazione intermedia | Trim nativo su RenderingGen, plan_sha identico |
| 07 maschera Chronon | La matrice delle combinazioni non è provata (B5) | Matrice `n×n` con esito per combinazione |
| 08 build-id/archivio prove | Manca l'archivio delle prove legato al build-id | Build-id nel render + artefatto archiviato |
| 09 golden frame | Manca la galleria golden | 1 golden per stile + test di regressione |
| 10 blur/ordine effetti | Blur ridotto e ordine effetti da misurare (B5) | Timing per effetto su un frame |
| 11 test routing immagini | Test preesistente rosso, non correlato | `go test ./internal/...-run Image` verde o test corretto con motivazione |

### 3.21 Asset prewarm
Ticket: [`asset-prewarm-20261210/00-INDEX.md`](asset-prewarm-20261210/00-INDEX.md)

| Cosa è fatto | Cosa manca | Prova che chiude |
|---|---|---|
| `6738fb956` in release: prewarm cache-only a t=0, split PREPARE con fallback seriale. L'endpoint duplicato è stato rimosso. | Il checkout `VeloxEditiingg` è **indietro rispetto a `origin/main`**: non contiene il prewarm di `a8a3e1dc`/`01a038f9`. Serve allineamento + deploy su 51/57 (B1). Poi la certificazione A/B. | A/B: byte prewarmati vs usati, 0 download speculativi fuori budget, `worker_claim_prewarm` nei log |

### 3.22 Consolidamento 2026-12-11
Ticket: [`consolidation-20261211/00-INDEX.md`](consolidation-20261211/00-INDEX.md)

| Ticket | Cosa manca | Prova che chiude |
|---|---|---|
| 01 sessioni concorrenti | Guardrail esistente ma non esercitato: due agenti simulati, uno solo scrive | Test del lock: il secondo attende |
| 02 push Producer | Alle 19:39Z `git rev-list --count origin/main..HEAD` = **0**: chiuso per il Producer. Restano i due commit Master non pushati | `origin/main` allineato su Producer **e** Master |
| 03 DB media | **B4**: la shell non raggiunge `pipelinegen_media` | `reconcile-drive-identities` sull'host, report 0 ambigui |
| 04 asset store | `CHIUSO-CODICE`: `.gitignore` c'è, `git status` ha solo 14 file docs | `git status` senza binari > 1 MB |
| 05 selftest deploy | `CHIUSO-CODICE` | `deploy_selftest.sh` 0 failure |
| 06 ratchet SQL | `CHIUSO-CODICE` con debito in baseline | Ratchet senza baseline `assetreconcile` |
| 07 misure live | **B1 + B2 + B4**: canary 3/3, 7 asset locali, backfill 6.965, `handoff_resolve_ms` | Le quattro misure incollate |
| 09 `1.1x` ignorato | `CHIUSO-CODICE` con test | — (chiudibile con il test già verde) |

### 3.23 Audit trasversale sprechi 2026-12-11
Ticket: [`cross-repo-waste-audit-20261211/00-INDEX.md`](cross-repo-waste-audit-20261211/00-INDEX.md)

Aperti o parziali con residuo: #4, #8, #10, #12, #15, #20, #21, #22, #29, #30, #18.

| Voce | Cosa manca | Prova che chiude |
|---|---|---|
| #4 identità Drive ambigue | 4 locator ambigui su 94 (B4) | Query di riconciliazione, 0 duplicati sui 4 |
| #8 `PlacementTag`/remux | Canary 10× cross-repo, poi rimozione del ramo | Piano con 10 posizioni: 1 solo oggetto fisico, 0 remux |
| #10 profilo video SSOT | **Definizione versionata unica** di `avcC`/SPS/PPS/GOP/PTS fra 5 repo; receipt Chronon3d vuoto | Stessa fixture cross-repo: 1 encode + packet copy |
| #12 SHA nativo BrainRust | 4 commit non pushati + unificazione audio | Push + hash identici a `sha256sum` |
| #15/#21 manutenzione+digest | Test PG (B4), deploy, misura live | Manutenzione differita sotto carico, indice invariato |
| #20 prewarm t=0 | A/B live (vedi 3.21) | Byte prewarmati vs usati |
| #22 concorrenza CPU/GPU/I/O | Nessun limite globale validato (B5) | Profilo di longform con saturazione controllata |
| #29 static layer + shader fusion | `NodeCache` GPU, maschera SDF, fusione pointwise; serve GPU timing | Profiling per-frame |
| #30 mappe + bake | In `ChrononPlugin` mancano `SettledStoryKey` e `cached_territory_mask` | Plate/mask riusate senza flood-fill |
| #18 DeliveryRunner | Il checkout `VeloxEditiingg` non è nel workspace (B1) | Canary su 51/57 con slot indipendenti |

### 3.24 Entity-image runtime 2026-12-11
Ticket: [`entity-image-runtime-20261211/00-INDEX.md`](entity-image-runtime-20261211/00-INDEX.md)

| Ticket | Cosa manca | Prova che chiude |
|---|---|---|
| 01/02/03 residui | Deploy: il codice è in release (`8317b62b7`) ma mancano il **re-index ANN** delle foto importate e la prova a runtime | Run con `detected_entity_count > 0` e immagini bindate |
| 07 linking prima del ritratto | Design pronto, non implementato: `Domenica In` non deve produrre un ritratto | Query con programma TV → 0 ritratti; persona → ritratto |
| 10 due finalità | Ritratto e immagine contestuale sopra lo stock, senza contaminare i ritratti | Run con entrambe le finalità e contatori separati |
| 11 gate copertura | `Selected=0` con `required=true` fallisce, ma la copertura primary/secondary non è completa | Gate con soglie per primary/secondary + contatori per scena |
| 12 canary | Runbook pronto, canary non eseguito. **Prima**: i 21 errori PTS dei clip stock (postmortem 01) | Preflight PTS verde, poi canary con job ID, metriche, SHA, Drive, revisione visiva |

### 3.25 Semantic benchmark 2026-12-12
Ticket: [`semantic-benchmark-20261212/00-INDEX.md`](semantic-benchmark-20261212/00-INDEX.md)

| Ticket | Cosa manca | Prova che chiude |
|---|---|---|
| 04 alias e coreferenza | 1 menzione su 77: `Merkels` nel caso 03. Il motore la emette se apre la scena o segue una parola comune, non nella frase del corpus. Causa non isolata | `run-brainrust.sh ... --score` esce 0 (alias 77/77) |
| 07 rumore e duplicati | Nessun ticket lo misura: `2005` DATE + NUMBER, MONEY annidati, 11 concetti visivi in un paragrafo | Regola + test sul caso 07, conteggio concetti per paragrafo |
| 10 runner runtime | `--dry` verde; **job reale non eseguito**; manca la matrice `mode × scope × required` | Un job reale per combinazione, exit code atteso |
| 12 lint piano overlay | Codice chiuso, live da rifare | `planlint` + gate `FinalJobOverlayLint` su un payload reale |
| 02 test motore | `cargo test -p visualner --lib`: 158 passati, 2 falliti (`atlantic_city_is_a_location_not_a_person`, `curated_given_name_evidence...`). Erano già rossi prima; non è stato ricostruito un albero pulito | 160/160 su albero pulito, oppure due issue aperte a monte |

### 3.26 Belén live 2026-12-12
Ticket: [`belen-live-20261212/00-INDEX.md`](belen-live-20261212/00-INDEX.md)

| Ticket | Cosa manca | Prova che chiude |
|---|---|---|
| 02 prefetch con Drive ID stantio (P0) | **Riparare il binding dell'asset `entity-image-38745`** (materializzazione `1I9G…`, prefetch `1Iu-b…`) e rendere il prefetch fail-closed su Drive ID stantio. È ciò che ha fermato il canary delle 10:07 | Nuovo canary: nessun `ASSET_CONTENT_MISMATCH`, asset bindato al Drive ID della materializzazione |
| 03 word budget | Payload aggiornato; **misura live mancante**: target 8.500 parole contro 5.600–6.200 reali | Canary con 7.500–8.500 parole e durata 30–45 min |
| 04 guardrail intro | Payload corretto (solo `asset_id`), manca la **guardia di preflight** su `duration_ms`/`start_ms` scritti a mano | Preflight che avvisa su intro con durata manuale; test dedicato |
| 05 fixture negative planlint | I 5 piani reali violano le invarianti ma il lint non li usa come prova | 5 fixture negative + test che le rifiuta |
| 06 SFX overlay canary | `overlay_group_sfx` nel payload, nessun longform lo ha dimostrato | `sfx_cues > 0` e audio overlay udibile nel master (test `TestListenGateOverlaySFXAudibleOnMaster` è verde, serve la prova sul canary) |

### 3.27 Postmortem Belén/Stefano — rollout
Ticket: [`belen-stefano-postmortem-20261211/00-INDEX.md`](belen-stefano-postmortem-20261211/00-INDEX.md)

| Cosa è fatto | Cosa manca | Prova che chiude |
|---|---|---|
| `ec003941c` è **nel binario live**: PTS, certificazione clip, gate entity, WPM per lingua + `1.1x`, lock deploy/restart, env CLI, GC marker, size stock. 12 ticket su 14 sono `CHIUSO-CODICE`. | (1) **Backfill misurato**: 255 clip certificate, 0 `timestamp_origin` sul catalogo (B4). (2) **Deploy 51/57** per 05/06/03 (B1). (3) **Canary 3/3** con misure live. (4) Ticket 02: prova live di due run parallele senza collisioni di basename + 3 clip ripristinate. (5) Ticket 03: 0 locator ambigui e cache Master legata allo SHA. (6) Ticket 13: worktree ≤3 e Velox allineato e deployato. (7) Ticket 14: checklist applicata a una wave nuova. | I 7 punti, ognuno con comando e output nel ticket |

### 3.28 Stock SauceDatTV 2026-12-11
Ticket: [`2026-12-11-saucedat-stock/00-INDEX.md`](2026-12-11-saucedat-stock/00-INDEX.md)

| Cosa è fatto | Cosa manca | Prova che chiude |
|---|---|---|
| 01–07 `CHIUSO-CODICE/TEST`; 90/90 asset certificati, `INDEXED`, provenienza integra; preflight stock senza errori. | Sequenza di rollout: (1) worktree pulito senza WIP altrui, (2) gate obbligatori verdi senza bypass, (3) push `main`, (4) build/deploy pulito con revisione pubblicata, (5) `/ready` + preflight stock + job controllato, (6) le due integrazioni PostgreSQL (B4). **Stato oggi:** push e deploy del Producer sono fatti (`8317b62b7`, 18:27Z); restano lavoro pulito, `/ready` osservato sul binario che contiene i fix stock e le integrazioni PG. | `/ready` 200 con `release_sha` del build che contiene i fix + 1 job stock controllato + 2 test PG senza `SKIP` |

### 3.29 SFX overlay 2026-12-12
Ticket: [`sfx-20261212/00-INDEX.md`](sfx-20261212/00-INDEX.md)

| Ticket | Cosa manca | Prova che chiude |
|---|---|---|
| 04 render stall (native-blur) | Fix nel sorgente Chronon3d (`5e6a76405`: `try_native_full_frame_blur` richiede `supports_native_surfaces()`) ma **manca il rebuild di `chronon3d_cli`** | Binario ricostruito con SHA, render overlay in backend software senza stallo |
| 06 stash di sessione | Guardia di revisione del deploy aggiunta (`dbfc2faae`); la guardia è **parziale**: non copre un binario già installato da un albero sporco | `build-release.sh`/`deploy-release.sh` che rifiutano `git_dirty=true` in tutti i percorsi |

### 3.30 Rossella Izzo clip 2026-12-12
Ticket: [`rossella-izzo-clips-20261212/00-INDEX.md`](rossella-izzo-clips-20261212/00-INDEX.md)

| Ticket | Cosa manca | Prova che chiude |
|---|---|---|
| 01 lavoro perso in `ops/jobs` (P0) | La cartella si è svuotata **due volte** (09:45:32 la seconda, `plan.json` compreso). Il codice mitiga (lavoro in `data/jobs/`, `snapshot()`), ma **la causa non è determinata**. Piano diagnostico pronto: cercare chi cancella (`strace`/audit inode) e chiudere l'hardening | Due run consecutive che non perdono un file; il processo che cancella è identificato |
| 02 `youtube_video_id` soft-cancella 33/43 (P0) | Fix nel predicato della finestra del sweeper + guardia; manca la prova live `soft_deleted=0` | Re-index di un batch con `youtube_video_id` → 0 soft-delete |
| 03 `folder_path` azzerato | Update conservativo + clear esplicito; manca il re-index live di 1 clip | `index-drive-clip` mantiene `folder_path`, 1 clip |
| 04 `copyright` ignorato | **Chiuso**: pass-through fino al Rust, deploy Go+Rust, 23/23 clip di cronaca sostituite e verificate | `reprocessed.tsv` 23/23 |
| 05 `admin` cwd/CAS | `resolveDefaultConfigPath` + `anchorDataDirToConfigFile` + `guardCASPath`, test verdi | `admin` lanciato dalla job dir non crea `data/cas` locale |
| 06 env servizio/token root | `scripts/admin-service-env` c'è; il token va in `/etc/velox` al deploy | Run sudo senza riscrivere `token.json` come root |
| 07 reindex idempotente | `RequestIndex` su `--asset-id`; manca la prova live (riga ricreata dopo soft-delete) | Riga `INDEXED` dopo restore, evento consumato |
| 08 cue duplicati | Dedupe nel path strutturato, test verde: **chiudibile** | `/api/clips/transcript` → 1 cue per frase |
| 09 errori transitori index | Errore completo, retry 3×, attesa outbox per-asset; manca la prova live sui 23 | 23/23 index al primo o secondo tentativo, motivo leggibile |

---

## 4. Ordine consigliato

| # | Passo | Perché prima |
|---|---|---|
| 1 | **Belén live 02** (binding `entity-image-38745`): riparare il Drive ID e il prefetch fail-closed | È l'unico P0 che nessun accesso esterno blocca: si fa qui, e sblocca il canary di 3.26/3.27 |
| 2 | **Packet-copy**: normalizzare `1C83J9yAfugKqeJGRQhGHWpCTt1hvdLG5`, eviction `cb391896…`, replay r4e | Blocca ogni longform con intro + corpo stock |
| 3 | **Rossella 01/02/03/07/09**: prove live corte | Sono P0 di perdita dati e si verificano in minuti |
| 4 | **B4 (PostgreSQL)**: ottenere `TEST_POSTGRES_DSN` | Sblocca 6 wave di misure senza toccare codice |
| 5 | **B1 (SSH 51/57)**: lease, deploy, scope M2M (B2) | Sblocca il gruppo più grande di ticket |
| 6 | **Prove 1–7 del ticket 16** + 3 longform concorrenti | Certifica tutto il codice già in produzione |
| 7 | **B3 (cartella stock)** e **B5 (GPU)** | Chiudono i test di accettazione rimasti |

---

## 5. Cosa *non* è aperto

- 18 ticket archiviati il 2026-12-12 (`semantic-benchmark` 01/02/08/09/11,
  `sfx` 01/02/03/05, `belen-live` 01, `audit-lean-180` 01/03/04/05,
  `crime-today` 04, `audit-lean` 05/10/11).
- 74 ticket archiviati il 2026-12-10 in quattro wave.
- Le wave `CHIUSO-IN-SEDE` (`produzioni-20261206` 01–27,
  `ops-hardening-2026-11-26`, `de_gennaro_contorno_20261204`,
  `drive-and-objectstore-cleanup-2026-12-02`, `stock-belen-stefano-20261210`):
  chiuse, restano in sede perché `ops/` e i payload le citano.

## 6. Verifica di questo file

```bash
cd refactored
bash scripts/ci/check-tickets.sh docs/tickets/APERTI-20261212-COSA-MANCA.md
```

Atteso: `✅ check-tickets: 1 file(s) OK` (controlla che ogni link locale
risolva).
