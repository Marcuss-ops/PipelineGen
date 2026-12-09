# 17 — Piano multi-host 2026-12-09: worker 57, Master 51, host 77

**Data:** 2026-12-09
**Fonte:** analisi operativa incollata dall'utente (worker 57 / Master 51 / host 77),
verificata contro il codice di `refactored/` a **HEAD `cd2ddfb7f`** e di
`VeloxEditiingg/` a **HEAD `d24448bd`** più il working tree del worker.

> **Attenzione al working tree del worker.** In `VeloxEditiingg/` ci sono
> modifiche **non committate di un'altra sessione** a
> `manifest_ffprobe.go`, `probe_error_test.go`, `video_assemble_copy.go` e
> `video_assemble_copy_test.go`. Il commit `d24448bd` contiene classificazione
> e tetto tmpfs, ma **non** il retry low-memory dopo SIGKILL: quello è solo nel
> working tree. Non fare `checkout`/`stash` su quei file. Chi possiede quella
> sessione deve committarli **prima** di costruire l'immagine del worker,
> altrimenti il deploy distribuisce la classificazione senza il retry.
**Stato:** **APERTO SOLO PER LE PROVE LIVE.** I fix di codice raggiungibili sono
già in-repo o già committati nel worker; ciò che resta richiede deploy, accesso
ai due host e job reali. Ogni punto dichiara esplicitamente quale categoria
appartiene:

> **Aggiornamento 2026-12-09 — M3 verificato live.** Il receipt Drive
> single-hop è stato provato su un final job reale (`job_6a8616af950579a6` sul
> Master, Producer `job_1796839654608265002_76d9a9f2`): il poll M2M restituisce
> `delivery_status=SUCCEEDED`, `drive_file_id` e `artifact_url` Drive, e il
> Producer registra il final video con `path` vuoto e `remote_file_id` Drive,
> quindi non scarica i 499.549.233 byte dal Master. Dettaglio in §M3 e §12.

| Simbolo | Significato |
|---|---|
| ✅ **IN-REPO** | codice + test presenti e verdi in questo checkout |
| ✅ **LIVE** | criterio verificato su un job/host reale, con output allegato |
| 🚚 **DA DISTRIBUIRE** | codice già scritto, manca il deploy sull'host |
| 🔒 **LIVE-ONLY** | richiede SSH, DB o job reale; non eseguibile da qui |
| ⚠️ **CORREZIONE** | l'analisi incollata è imprecisa: non va eseguita alla lettera |
| ➖ **FACOLTATIVO** | utile ma non è un criterio di accettazione |

**Regola di chiusura:** un punto si chiude con commit o SHA dell'immagine,
comando eseguito e output allegato. Un criterio live non raggiungibile resta
non spuntato con il motivo scritto accanto.

---

## 1. Sintesi esecutiva

L'analisi incollata mescola tre cose diverse:

1. **difetti già risolti** (probe ffprobe ucciso, `/dev/shm`, receipt Drive);
2. **configurazione live da verificare o provisionare** (scope M2M, lane GPU,
   cache del worker, DB SQLite);
3. **lavoro strutturale ancora aperto** (split PREPARE completo, allineamento
   avcC, visibilità aggregata del build worker).

Non va eseguita alla lettera: tre affermazioni sono smentite dal codice e una
quarta (DB 8,39 GB) non è mai stata riprodotta. La tabella seguente è l'unico
stato da cui partire.

| ID | Problema | Categoria | Stato reale | Proprietario |
|---|---|---|---|---|
| W1 | `ffprobe exec: signal: killed` → `FINAL_OUTPUT_INVALID` | ✅ IN-REPO + 🚚 | fix `d24448bd` + test verdi; manca l'immagine su 57 | worker 57 |
| W2 | MP4 da ~1 GB parcheggiati in `/dev/shm` | ✅ IN-REPO + 🚚 | tetto 256 MiB + cleanup, test verdi; manca il deploy | worker 57 |
| W3 | cache hit basso / `transfer_cancelled` sui batch | 🔒 LIVE-ONLY | policy esiste ed è già configurabile; serve misura e tuning | worker 57 |
| M1 | scope M2M `jobs.submit` + `social.channels.read` | 🔒 LIVE-ONLY | mint e probe pronti; la chiave va ruotata sul Master | Master 51 |
| M2 | route GET social legate a `jobs.submit` | ➖ FACOLTATIVO | è un cambio di contratto; il fix minimo è M1 | Master 51 |
| M3 | doppio hop Worker → Master → Producer → Drive | ✅ IN-REPO + ✅ LIVE | receipt Drive verificato il 2026-12-09 su job reale; Producer senza download | Master 51 |
| M4 | `PREPARE` aspetta `FinalAudio` | 🔒 + parziale | split base/FINALIZE c'è; manca il taglio audio-dipendente | Master 51 + 77 |
| M5 | avcC unico per `video.assemble.copy.v1@1` | 🔒 condizionale | due lane certificate; il mix fa fallback a x264 | 77 + 57 + 51 |
| M6 | igiene DB SQLite del Master | 🔒 LIVE-ONLY | 8,39 GB/676/1.406 **non riprodotti**; baseline 2026-12-07 ≈806 MB | Master 51 |
| M7 | build/versione del worker visibile dal Master | ✅ parziale + ➖ | `worker_runtime` c'è nel job status; manca l'aggregato su `/health` | Master 51 |
| P1 | `gpu_lanes=2–3` e `CHRONON_RENDER_JOB_SLOTS` | ⚠️ CORREZIONE | il drop-in misurato è **1** con un solo demone; salire richiede un secondo demone + certificazione VRAM | host 77 |
| P2 | `force_refresh`, `concurrency`, timed cues | ✅ IN-REPO (payload) | leve già disponibili; vanno solo applicate al payload | host 77 |
| P3 | doppio encode NVENC → x264 | 🔒 misurato | costa ~15,7 s/clip; si toglie solo insieme a M5 | host 77 |
| O1 | `velox preview-frame` | ➖ FACOLTATIVO | non implementato; progetto sotto, nessuna urgenza | refactored |

---

## 2. Correzioni all'analisi incollata (da leggere prima di operare)

### 2.1 `-max_alloc` non è un'opzione di `ffprobe`

L'analisi propone `ffprobe -max_alloc 67108864`. `-max_alloc` è un'opzione di
**ffmpeg**, non di ffprobe. Il fix già presente usa la forma corretta:
`-probesize`, `-analyzeduration`, `-threads 1` e un budget di processo
(`internal/publisher/probe_error.go`, `manifest_ffprobe.go` in
`VeloxEditiingg/RemoteCodex/native/worker-agent-go`). Vedi W1.

### 2.2 W1 e W2 non sono “da fare”: sono già implementati e testati

Il commit `d24448bd fix(worker): classify probe failures and bound staging
cleanup` contiene la classificazione `PROBE_TIMEOUT/CANCELED/KILLED/FAILED`,
il retry low-memory dopo SIGKILL, il tetto tmpfs e il cleanup. Il working tree
del worker aggiunge il retry con `-threads 1` e i test relativi. In questo
checkout:

```bash
cd VeloxEditiingg/RemoteCodex/native/worker-agent-go
GOFLAGS=-buildvcs=false go test ./internal/publisher ./internal/taskrunner/executors -count=1
# ok  velox-worker-agent/internal/publisher
# ok  velox-worker-agent/internal/taskrunner/executors
```

Non riscrivere `probe_error.go` né `finalOutputPath`: il rischio è duplicare
una logica già corretta. Il residuo è solo l'immagine in esecuzione su 57.

**Vincolo di deploy.** Il retry low-memory (`probeMediaDetailsAttempt` con
`-threads 1`) è nel working tree, non in `d24448bd`. Prima di buildare
l'immagine, verificare:

```bash
cd VeloxEditiingg
git status --short RemoteCodex/native/worker-agent-go/internal/publisher \
                    RemoteCodex/native/worker-agent-go/internal/taskrunner/executors
git show HEAD:RemoteCodex/native/worker-agent-go/internal/publisher/manifest_ffprobe.go \
  | grep -c probeMediaDetailsAttempt   # 0 = il retry non è ancora committato
```

Se il conteggio è 0, il commit del delta è un prerequisito di W1. Non
committarlo da qui: appartiene alla sessione che lo ha scritto.

### 2.3 Il receipt Drive single-hop è già nel DataServer

`DataServer/internal/handlers/server/pipeline/enqueue_persistence.go`
costruisce `driveReceipt` e sostituisce `artifact_url` con il link Drive **solo**
quando `delivery_status == "SUCCEEDED"` e il link è HTTPS (righe ~154-157 e
~264-270). Il test `drive_delivery_receipt_test.go` copre i tre casi
(PENDING, SUCCEEDED con web link, SUCCEEDED con solo `velox-drive://`).
Lato Producer, `remote_final_job_artifact.go` usa già `ArtifactURL`,
`DeliveryStatus` e `DriveFileID` del receipt e salta il download quando l'URL
è Drive.

Quindi M3 **non è “da implementare”**: era da distribuire e verificare. La
verifica live è stata eseguita il 2026-12-09 (job reale, §M3 e §12): il receipt
restituisce il link Drive e il Producer non scarica il file. Se dopo un deploy
il receipt tornasse all'URL del Master, il difetto sarebbe nel dato (manca una
riga `job_deliveries` Google Drive con `remote_url` HTTPS), non nel progetto
del receipt.

### 2.4 `gpu_lanes=2–3` non è un default sicuro

Il drop-in versionato `refactored/scripts/systemd/pipelinegen.service.d/gpu-slots.conf`
dichiara oggi **1** lane e **1** slot, con la motivazione misurata:
un solo demone Chronon (`/run/chronon3d/chronon.sock`) esegue un `RENDER_JOB`
alla volta; dichiarare 2 admission slot ha già prodotto 40,3 s di
`gpu_lane_wait` e 66,5 s p50. Salire a 2–3 richiede **insieme**:

1. un secondo/terzo demone (`chronon3d-b.service`, `chronon3d-c.service`);
2. `worker.gpu_lanes` in `RenderingGen/infra/native/renderinggen-native.yaml`
   uguale al numero di demoni;
3. `RENDERINGGEN_GPU_LANES` e `RENDERINGGEN_GPU_SLOTS` uguali a quel numero
   (il gate di parità fallisce all'avvio se non coincidono);
4. una certificazione VRAM: con tre sessioni GPU + Ollama residente la run R28
   è morta con `VK_ERROR_OUT_OF_DEVICE_MEMORY`.

Il valore live va **misurato**, non copiato dall'analisi. Vedi P1.

### 2.5 Il DB da 8,39 GB non è un fatto verificato

Il ticket `audit-lean-20261207/15-verifica-master51-remoto.md` elenca
8,39 GB / 676 `QUARANTINED` / 8.362 `DELETED` / 1.406 FK come **affermazioni
d'audit da verificare**, e dichiara la verifica bloccata per mancanza di SSH.
La misura del 2026-12-07 in `docs/operations/db-offline-vacuum-and-growth.md`
dice altro: quattro piani per **~806 MB totali**, `reclaimable = 0` su tutti i
piani principali. Non eseguire un `VACUUM` su 8,39 GB “presunti”: prima
misura, poi decidi. Vedi M6.

### 2.6 “Ticket 15” non è il ticket DB

Nella cartella `incident-2026-12-09/` il ticket 15 è **sottotitoli senza cue**.
Il ticket DB è `audit-lean-20261207/15-verifica-master51-remoto.md`. Citare il
numero giusto evita di riaprire il ticket sbagliato.

### 2.7 Gli indirizzi degli host vanno confermati, non assunti

L'analisi usa Master 51 = `51.91.11.36` e worker 57 = `57.129.132.133`, mentre
`audit-lean-20261207/15` parla di Master 51 = `77.93.152.122`. Prima di ogni
comando distruttivo, eseguire `hostname -I` e `hostname` sull'host e annotare
la corrispondenza nel ticket. Un `VACUUM` o un `rm` sull'host sbagliato non è
recuperabile.

---

## 3. Worker 57 — dettaglio e runbook

### W1 — probe ucciso non deve invalidare l'artifact ✅ + 🚚

**Sintomo.** `FINAL_OUTPUT_INVALID: ffprobe exec: signal: killed` con
`artifacts: 0`, dopo che il mux nativo aveva già prodotto un MP4 completo.

**Causa.** Un SIGKILL dell'OOM killer o di un supervisore non dice nulla sui
byte. Il vecchio codice trattava qualunque errore di ffprobe come invalidità
del file. Inoltre il probe ereditava il contesto dell'operazione, che può
durare minuti più della coda di pubblicazione.

**Fix già presente.**

- `internal/publisher/probe_error.go`: `ProbeError` con
  `PROBE_TIMEOUT`, `PROBE_CANCELED`, `PROBE_KILLED`, `PROBE_FAILED`;
  `Environment()` è vero per tutti tranne `PROBE_FAILED`.
- `internal/publisher/manifest_ffprobe.go`: budget dedicato (default 60 s,
  `VELOX_WORKER_PROBE_BUDGET`), `-probesize 16M`, `-analyzeduration 5M`,
  nessun `-count_frames`; dopo un SIGKILL **un** retry con `-probesize 4M`,
  `-analyzeduration 1M`, `-threads 1`. Se anche il retry muore, resta la
  **prima** classificazione (host, non artefatto).
- `internal/publisher/manifest.go`: SHA-256 e probe girano in parallelo; un
  probe fallito popola `FfprobeErr/Kind/Infrastructure` ma **non** fa fallire
  il manifest. I byte restano dichiarabili con SHA e dimensione.
- `internal/taskrunner/executors/video_assemble_copy.go`: `artifactFromFile`
  calcola SHA-256 + size, poi `keepOutput = true` prima della pubblicazione.
  Un errore successivo non cancella il file che il Producer può adottare.

**Test verdi.**
`TestProbeMediaDetailsClassifiesKilledProbe`,
`TestProbeMediaDetailsRetriesWithLowMemoryAfterKilledProbe`,
`TestProbeMediaDetailsKilledProbeRetriesOnceThenReportsEnvironment`,
`TestComputeLocalManifestKeepsBytesWhenProbeIsKilled`.

**Residuo live.**

```bash
# 1. l'immagine in esecuzione contiene d24448bd?
ssh root@<worker-57> 'docker ps --format "{{.Names}}\t{{.Image}}\t{{.Status}}"'
# 2. identità e readiness del worker
ssh root@<worker-57> 'curl -fsS http://127.0.0.1:8081/health/ready | jq'
# 3. dopo un job reale, il job status del Master deve mostrare:
#    worker_runtime.git_sha / worker_runtime.worker_version
curl -fsS "$VELOX_BASE_URL/api/v1/jobs/<job-id>" \
  -H "Authorization: Bearer $M2M_KEY" | jq '.worker_runtime'
```

**Accettazione.** Un canary con SIGKILL indotto (o un job reale che supera i
60 s di probe) produce un artifact con SHA valido e **nessun**
`FINAL_OUTPUT_INVALID`; il codice errore, se presente, è `PROBE_KILLED` o
`PROBE_TIMEOUT` e il job è retryable.

### W2 — niente MP4 grandi in `/dev/shm` ✅ + 🚚

**Sintomo.** Un MP4 da 700 MB–1 GB resta orfano in `/dev/shm/velox-work/`
dopo un fallimento; `/dev/shm` conta nella memoria del cgroup e provoca OOM a
cascata sui job successivi.

**Fix già presente.** `video_assemble_copy_helpers.go`:

- `defaultMaxTmpfsStagingBytes = 256 << 20` (256 MiB), override
  `VELOX_ARTIFACT_STAGING_MAX_BYTES`;
- stima prudente `4.2 MB/s × 1.20`; una durata sconosciuta o una stima oltre
  il tetto forza `storage.ArtifactFinal` (NVMe), mai tmpfs;
- `video_assemble_copy.go` usa `finalOutputPath(...)` e ha
  `defer os.Remove(outputPath)` finché `keepOutput` è falso;
- il percorso encode/scene.composite usa lo stesso resolver, quindi non esiste
  una via che aggiri il tetto.

**Test verdi.** `TestFinalOutputPathKeepsLargeArtifactsOffTmpfs`,
`TestFinalOutputPathHonoursEnvironmentCeiling`.

**Residuo live.**

```bash
# Prima del deploy: fotografia e bonifica controllata.
ssh root@<worker-57> 'df -h /dev/shm; du -sh /dev/shm/velox-work 2>/dev/null; \
  find /dev/shm/velox-work -maxdepth 1 -type f -size +256M -printf "%s %p\n" 2>/dev/null'
# Rimuovere SOLO file non referenziati da un job attivo, dopo aver verificato
# che non ci siano RUNNING/lease attivi. Non usare rm -rf su /dev/shm.
```

**Accettazione.** Dopo un job lungo, `/dev/shm/velox-work` non contiene file
>256 MiB; un job fallito non lascia il file di output; `df -h /dev/shm` torna
al valore pre-run.

### W3 — cache hit basso e `transfer_cancelled` 🔒

**Cosa esiste già.** Il worker ha una policy completa:

| Leva | Default | Env |
|---|---:|---|
| cache locale (piccoli oggetti) | 256 MiB | `VELOX_WORKER_CACHE_DIR` (root); budget non esposto |
| root asset cache | `<StateDir>/asset-cache` | `VELOX_WORKER_CACHE_DIR` |
| prefetch budget | **20 GiB** | `VELOX_PREFETCH_BYTE_BUDGET` |
| prefetch concorrenza | 2 | `VELOX_PREFETCH_MAX_CONCURRENT` |
| pressione disco high/low | 80% / 72% | `VELOX_CACHE_HIGH_WATERMARK_PERCENT`, `VELOX_CACHE_LOW_WATERMARK_PERCENT` |
| batch eviction | 128 | `VELOX_CACHE_EVICTION_BATCH_SIZE` |
| tick eviction | 30 s | `VELOX_CACHE_EVICTION_INTERVAL_SECS` |
| cleanup interval | 5 min | `VELOX_CACHE_CLEANUP_INTERVAL` |
| idle TTL | **3 min** | `VELOX_CACHE_IDLE_TTL` |
| recent-use grace | 3 min | `VELOX_CACHE_RECENT_USE_GRACE` |
| snapshot max age | 2 min | `VELOX_CACHE_SNAPSHOT_MAX_AGE` |

Il punto sospetto è l'**idle TTL di 3 minuti**: su un longform da 20–40 minuti
un asset stock usato all'inizio può essere rimosso prima che una seconda
lingua lo riusi. Non è un bug di codice; è una politica troppo aggressiva per
il caso multilingua. Il secondo sospetto è che il prefetch plan arrivi tardi o
con righe asset vuote (ticket 35), quindi il download avviene in foreground.

**Diagnosi (sola lettura).**

```bash
# 1. hit rate e cancellazioni per job (dal Master)
curl -fsS "$VELOX_BASE_URL/api/v1/jobs/<job-id>" \
  -H "Authorization: Bearer $M2M_KEY" | jq '.prefetch_diagnostic // .queue_telemetry'

# 2. log del worker: eviction, prefetch, cancel
ssh root@<worker-57> 'docker logs --since 24h <container> 2>&1 | \
  grep -E "CACHE_EVICTION|PREFETCH|transfer_cancelled|CACHE_SCRUB" | tail -200'
```

**Tuning da provare (A/B, non applicare alla cieca).** Su 57, nel drop-in
systemd o nel compose:

```ini
Environment="VELOX_CACHE_IDLE_TTL=30m"
Environment="VELOX_CACHE_RECENT_USE_GRACE=10m"
Environment="VELOX_CACHE_CLEANUP_INTERVAL=10m"
Environment="VELOX_CACHE_SNAPSHOT_MAX_AGE=5m"
Environment="VELOX_CACHE_HIGH_WATERMARK_PERCENT=85"
Environment="VELOX_CACHE_LOW_WATERMARK_PERCENT=75"
```

Prima di alzare il watermark, verificare che il filesystem della cache abbia
spazio reale (`df -h` sulla root della cache) e che il prefetch budget di 20 GiB
non superi lo spazio disponibile.

**Accettazione.** Due run consecutive sulla stessa lingua mostrano
`cache_hit`/`prefetch_hit` in aumento e zero `transfer_cancelled` imputabili
alla cache; il disco resta sotto l'85%; nessun asset protetto viene rimosso
(il log `idle_skipped_protected` può essere >0, è corretto).

---

## 4. Master 51 — dettaglio e runbook

### M1 — sbloccare gli scope M2M 🔒

**Sintomo.** `GET /api/v1/social/channels` e `POST /api/v1/social/publish`
rispondono `403 m2m_scope_rejected`. La chiave `creator-77-master-01` non ha
`social.channels.read` e/o `jobs.submit`.

**Evidenza.** `DataServer/internal/handlers/server/pipeline/routes.go` monta
tutte le route `/api/v1/social/*` su `m2mJobsAuth`, che richiede
`jobs.submit`; i handler aggiungono `social.channels.read`
(`publishing_channels.go`, `social_direct_publication_store.go`). Entrambi gli
scope sono quindi necessari.

**Fix (sul Master, una volta).**

```bash
# La chiave esiste già: ruotarla con ENTRAMBI gli scope. La rotazione cambia
# il secret, quindi va aggiornato anche l'env del Producer.
sudo ops/jobs/remote/provision-key.sh \
  --client-id creator-77-master-01 \
  --scopes jobs.submit,social.channels.read \
  --rotate \
  --env-file /root/creator-77-master-01.env

# Il file è 0600 e non stampa il secret. Copiarlo sul Producer con lo stesso
# nome atteso da verify-remote.sh / verify-master-social-scope.sh
# (~/creator-77-master.env), senza passare per la history.
```

Se la chiave non esiste, togliere `--rotate` e usare `--scopes
jobs.submit,social.channels.read`. Il mint canonico conosce già
`social.channels.read` (`knownM2MScopes` in
`refactored/internal/platform/httpserver/routes_m2m_admin.go` e `VALID_SCOPES`
in `ops/jobs/remote/provision-key.sh`).

**Verifica.**

```bash
cd refactored
VELOX_MASTER_URL=https://<master> \
VELOX_M2M_ENV=$HOME/creator-77-master.env \
scripts/ops/verify-master-social-scope.sh
# exit 0 = 200 con array channels; 3 = scope/auth; 4 = route non montata

ops/jobs/remote/verify-remote.sh   # jobs.submit
```

**Accettazione.** Entrambe le probe escono 0; il controllo negativo senza
header esce 401/403; un payload con `publishing_targets: ["@Gossipando"]`
supera il preflight e arriva a `delivery_status=SUCCEEDED`.

### M2 — separare le route GET da `jobs.submit` ➖

Non è necessario per sbloccare la pubblicazione: basta M1. È un cambio di
contratto e va fatto **solo** se il prodotto vuole una chiave di sola lettura.
Patch minima nel DataServer:

```go
// routes.go, prima delle route social
socialReadAuth := NewM2MJwScopeAuthMiddleware(h.cfg, h.store, nil, "social.channels.read")
r.GET("/api/v1/social/channels", socialReadAuth, h.PublishingChannels())
r.GET("/api/v1/social/channels/:destination_id/videos", socialReadAuth, h.PublishingChannelVideos())
// POST publish/retry restano su m2mJobsAuth: il handler richiede entrambi.
```

Attenzione: `NewM2MJwScopeAuthMiddleware` deve usare lo stesso `store` e lo
stesso rate limiter; i test di ownership/workspace vanno rieseguiti. Se non
c'è una richiesta esplicita di chiave read-only, **non farlo**.

### M3 — consegna Drive single-hop ✅ IN-REPO + ✅ LIVE (2026-12-09)

**Cosa è già pronto.**

- DataServer: `driveDeliveryReceipt` + sostituzione di `artifact_url` solo su
  `SUCCEEDED` con link HTTPS; `drive_file_id`, `sha256`, `artifact_size_bytes`
  nel poll; `worker_runtime` nel job status.
- Test `drive_delivery_receipt_test.go`.
- Producer: `remote_final_job_artifact.go` proietta `DeliveryStatus`,
  `DriveFileID`, `ArtifactURL`; il download viene saltato quando l'URL è già
  Drive (`internal/app/modules/script/remote_final_job_artifact.go`).

**Verifica live eseguita (2026-12-09).** Final job reale
`totti-ilary-20261209-glitch-r6`: Producer
`job_1796839654608265002_76d9a9f2`, target Master `job_6a8616af950579a6`,
worker `host_57_129_132_133`.

```bash
set -a; . ~/creator-77-master.env; set +a
curl -fsS "${VELOX_MASTER_URL%/}/api/v1/jobs/job_6a8616af950579a6" \
  -H "Authorization: Bearer $VELOX_M2M_SECRET" \
  | jq '{status, delivery_status, drive_file_id, artifact_url, sha256,
         artifact_size_bytes, deliveries}'
```

Output (estratto):

```json
{
  "status": "SUCCEEDED",
  "delivery_status": "SUCCEEDED",
  "drive_file_id": "1VH1osfAzTk9szwgUV6fzDLedR5XIYOTt",
  "artifact_url": "https://drive.google.com/file/d/1VH1osfAzTk9szwgUV6fzDLedR5XIYOTt/view?usp=drivesdk",
  "sha256": "164e291c1a3e7b61c2201f3702eec822d04a2e8d8e4356d73b9327f83531790a",
  "artifact_size_bytes": 499549233,
  "deliveries": [
    {
      "delivery_id": "jbd_comp_28d3bde2fc1a181d942adf4b73baf044__drive-production",
      "destination_id": "drive-production",
      "status": "SUCCEEDED",
      "attempt": 1,
      "platform_media_id": "1VH1osfAzTk9szwgUV6fzDLedR5XIYOTt",
      "platform_url": "https://drive.google.com/file/d/1VH1osfAzTk9szwgUV6fzDLedR5XIYOTt/view?usp=drivesdk",
      "completed_at": "2026-12-09T18:19:11Z"
    }
  ]
}
```

**Nessun download dal Master.** Il manifest del Producer per lo stesso job
contiene il `final_video` con `path: ""`, `remote_file_id` e `drive_file_id`
uguali al file Drive, `size_bytes: 499549233`, SHA-256
`164e291c…31790a` e `artifact_metadata.delivery_status: "SUCCEEDED"`. Il codice
`materializeArtifact` (`internal/app/modules/script/remote_final_job_artifact.go`)
salta il download proprio quando `delivery_status=SUCCEEDED`, `drive_file_id`
non è vuoto e l’URL è HTTPS. Il receipt `output_media_receipt` riporta lo
stesso SHA e `available=true`; il video non viene riscaricato dal Producer.
Il timing del worker mostra l’upload del worker (`11471 ms`) verso il Master e
la consegna Drive lato Master, senza un handoff Producer ← Master.

Atteso in ogni rerun: `delivery_status=SUCCEEDED`, `drive_file_id` non vuoto,
`artifact_url` che inizia con `https://drive.google.com/`. Se `artifact_url`
è ancora il Master, controllare la riga `job_deliveries`:

```sql
SELECT status, remote_id, remote_url
FROM job_deliveries
WHERE artifact_id = '<artifact-id>'
  AND destination_id IN (SELECT destination_id FROM delivery_destinations
                         WHERE provider = 'google_drive');
```

Se `status=SUCCEEDED` ma `remote_url` è vuoto o `velox-drive://`, il problema
è a monte: il delivery Drive non ha restituito il web link. Non è un difetto
del receipt.

**Accettazione.** Un video lungo reale produce il receipt Drive diretto; il
Producer non scarica i 250–850 MB dal Master; `handoff`/`download_ms` mostrano
un solo trasferimento.

### M4 — split PREPARE pre-audio 🔒 + parziale

**Cosa esiste.** `VELOX_FINAL_JOB_SPLIT_PREPARE` (knob in
`internal/app/knobs/registry.go`), `remote_final_job_split.go`,
`final_job_split.go`, capability Master `overlay_projection_finalize`
(`FinalJobOverlayProjectionCapability`). Il gate è fail-closed: se il Master
non annuncia la capability, il Producer non invia il PREPARE anticipato.

**Cosa manca.** Il taglio vero richiesto dall'analisi è separare
`prepare.plan_independent` (finestre clip, overlay, font, piani immagine) da
`prepare.audio_dependent` (solo ciò che richiede `FinalAudio`), con un
`join_barrier` che attende entrambe. Oggi lo split overlap la parte overlay,
ma il piano base nasce comunque dopo le dipendenze ricostruite in
`BuildFinalJobSourceHandoff`.

**Passi.**

1. Misurare prima: `handoff_ms`, `split_prepare_ms`, `prepare_join`,
   `audio_compile`, `worker.download_ms` su un longform. Senza questi numeri
   non si sa se il taglio paga.
2. Sul Master: verificare che la capability `overlay_projection_finalize` sia
   annunciata e che il worker accetti un PREPARE senza audio.
3. Nel builder final job: estrarre una fase `BuildPlanIndependent` che produca
   finestre clip/overlay/font/immagini e una `BuildAudioDependent` che leghi
   `FinalAudio`; il join attende entrambe. La fase indipendente parte durante
   TTS/overlay.
4. Test: un piano senza audio non deve essere rifiutato in PREPARE; il
   FINALIZE deve fallire se l'audio manca davvero; nessuna finestra clip deve
   cambiare quando arriva l'audio.
5. Accettazione: `handoff_ms` scende di ~40–50 s sul longform, il wall del job
   non peggiora, nessun `lease expired`, il video finale è identico byte per
   byte a quello del percorso seriale (stesso SHA, a parità di encoding).

**Blocco.** Richiede una build coordinata Master 51 + worker 57 e una run
reale. Non è una modifica sicura da fare “alla cieca” in questo checkout.

### M5 — allineamento avcC 🔒 condizionale

**Fatto verificato.** `internal/kernel/media/assembly_contract.go` dichiara
**due** identità certificate:

- `CanonicalVideoExtradataSHA256` (x264 canonico);
- `NVENCVideoExtradataSHA256` (NVENC misurato).

`DefaultCutModeResolver` accetta entrambe come “certified”; il commento dice
esplicitamente che il final-job handoff negozia l'identità condivisa e
**ripiega su libx264 quando un piano mescolerebbe due lane**. Quindi
`SOURCE_CERTIFICATION_INCOMPATIBLE` non è una condanna automatica: è il
risultato del mix.

**Decisione.**

| Scelta | Conseguenza | Quando |
|---|---|---|
| tenere il pass x264 su 77 | nessuna coordinazione, +~15,7 s/clip | default sicuro |
| togliere x264 | tutti i segmenti (stock, clip, overlay) devono condividere **una** lane certificata | solo dopo la ricertificazione NVENC e con Master/worker allineati |

Se si toglie x264:

1. impostare la lane NVENC su stock, clip, Master e worker **nello stesso
   deploy**;
2. per la cache overlay usare `VELOX_OVERLAY_CACHE_BITSTREAM_LANE` con il valore
   NVENC, altrimenti gli overlay canonici vengono scartati;
3. rieseguire la certificazione `native_avcc_sha256` sul worker;
4. verificare che il piano final job non mescoli lane: se mescola, il resolver
   normalizza e il risparmio sparisce (ma il job resta corretto).

**Accettazione.** `extradata_sha256` identico su tutti i segmenti del piano;
nessun `SOURCE_CERTIFICATION_INCOMPATIBLE`; `encode_ms` per clip ridotto del
pass x264; il video finale ha lo stesso SHA del percorso canonico a parità di
contenuto (o differenza documentata e approvata).

### M6 — igiene DB SQLite del Master 🔒

**Stato reale.** Le cifre 8,39 GB / 676 quarantena / 1.406 FK sono
**affermazioni d'audit non riprodotte**. La misura del 2026-12-07 dà ~806 MB
totali e 0 byte reclamabili. Non eseguire `VACUUM` senza una nuova misura.

**Procedura (sola lettura, su copia).**

```bash
# Sull'host Master, con il servizio fermo o su uno snapshot.
DB=/var/lib/velox/master.db   # confermare il path reale con systemctl cat
cp --reflink=auto "$DB" /tmp/master-ro.db
sqlite3 /tmp/master-ro.db "PRAGMA integrity_check;"
sqlite3 /tmp/master-ro.db "PRAGMA foreign_key_check;" | wc -l
sqlite3 /tmp/master-ro.db "SELECT status, count(*) FROM assets GROUP BY 1;"
sqlite3 /tmp/master-ro.db "SELECT count(*) FROM assets WHERE status='QUARANTINED';"
sqlite3 /tmp/master-ro.db "SELECT count(*) FROM assets WHERE status='DELETED';"
sqlite3 /tmp/master-ro.db "PRAGMA page_count; PRAGMA freelist_count; PRAGMA page_size;"
sqlite3 /tmp/master-ro.db "VACUUM INTO '/tmp/master-compact.db';"
ls -lh "$DB" /tmp/master-compact.db
rm -f /tmp/master-ro.db /tmp/master-compact.db
```

`reclaimable = freelist_count × page_size`. Se è <10% del file e <100 MB, il
`VACUUM` non vale la finestra. Se ci sono FK violate, **non** accendere
`PRAGMA foreign_keys=ON` sul DB vivo: il Master non partirebbe; prima si
correggono i dati su una copia con un piano di ripristino.

**Accettazione.** Un report con i numeri reali e il path del DB; se i numeri
sono confermati, un ticket di remediation separato; se non lo sono, chiudere
`audit-lean-20261207/15` come “claim non riprodotto”.

### M7 — visibilità del build worker ✅ parziale + ➖

**Cosa c'è già.** Il job status espone `worker_runtime` con `git_sha`,
`worker_version`, `engine_version`, `ffmpeg_version`, `docker_image_digest`,
`config_hash` (`enqueue_persistence.go`). L'admin espone
`GET /api/v1/admin/workers/:worker_id/health` con i quattro livelli, e
`fleetctl` stampa health/readiness/digest.

**Cosa manca.** `GET /health` e `GET /api/health` sono solo liveness +
`RuntimeInfo` del Master (version/build_time/commit/gRPC); non includono i
worker connessi. Per accorgersi di un Master aggiornato e un worker no, oggi
bisogna aprire un job o l'admin.

**Patch opzionale (DataServer).** Aggiungere una readiness capability
`workers` che riporti una mappa `worker_id -> {git_sha, worker_version,
connected, health}` dal registry, oppure un endpoint
`GET /api/v1/health/workers` dietro admin auth. Non mettere segreti né
payload; il costo è basso ma è codice di un altro repository, quindi va
concordato. Nel frattempo usare:

```bash
curl -fsS "$MASTER/api/v1/admin/workers/<worker-id>/health" -H "$ADMIN_AUTH" | jq
curl -fsS "$MASTER/api/health" | jq '{version, commit, build_time}'
```

**Accettazione.** Un mismatch Master/worker è visibile senza aprire un job;
il dato è read-only e non altera la readiness del Master.

---

## 5. Host 77 — prestazioni e payload

### P1 — lane GPU e job slot: misurare prima di alzare ⚠️

**Stato versionato.** `refactored/scripts/systemd/pipelinegen.service.d/gpu-slots.conf`
pinna `RENDERINGGEN_GPU_LANES=1` e `RENDERINGGEN_GPU_SLOTS=1`, con la storia
delle misure. `internal/app/modules/rendering/runtime.go` verifica la parità
all'avvio e fallisce se i due valori non coincidono. Un solo demone Chronon
esegue un `RENDER_JOB` alla volta; `CHRONON_RENDER_JOB_SLOTS` è la capacità
richiesta al demone, non una leva indipendente.

**Procedura.**

```bash
# 1. Config live (non assumere i file del repo)
systemctl cat renderinggen-worker chronon3d | grep -E 'gpu_lanes|RENDER_JOB_SLOTS|RENDERINGGEN_GPU'
grep -nE 'gpu_lanes|socket_paths' /etc/renderinggen/renderinggen.yaml
ls -l /run/chronon3d/*.sock

# 2. Misura, non stimare
refactored/tests/operational/measure_gpu_admission.sh \
  --renderinggen-config /etc/renderinggen/renderinggen.yaml
nvidia-smi --query-gpu=memory.used,memory.total,utilization.gpu --format=csv
```

**Regola.** Se c'è **un** demone, il massimo utile è 1 lane. Per 2–3:
creare `chronon3d-b`/`chronon3d-c`, aggiornare `socket_paths` e
`worker.gpu_lanes`, allineare `RENDERINGGEN_GPU_LANES`/`SLOTS`, poi misurare
VRAM con Ollama residente. Senza la certificazione VRAM, il guadagno teorico
si paga in `VK_ERROR_OUT_OF_DEVICE_MEMORY`.

**Accettazione.** `lane_wait_ms` per clip scende e la GPU supera il 19% di
utilizzo misurato il 2026-12-09 **senza** errori Vulkan/OOM; il numero di
demoni, socket, lane e slot è coerente in un solo commit.

### P2 — igiene payload ✅ (leva operativa)

Nel payload del prossimo longform:

- `force_refresh: false` (il campo esiste ma **non** bypassa la cache di
  render: `internal/capabilities/cliprender/fingerprint.go`); per forzare un
  nuovo render usare la cache mode esplicita, non `force_refresh`;
- `script_params.concurrency: 3` (dopo la verifica VRAM di P1);
- niente `min_words`/`duration_ms` copiati a mano: usare `duration_ms: 0` per
  far derivare la durata dal catalogo (fix P0-2 del ticket 16);
- per le clip fisse, verificare i timed cue prima del submit: il preflight
  HTTP ora usa lo stesso predicato del runner (ticket 16, P0-4).

**Accettazione.** Il payload passa `VELOX_PREFLIGHT_ONLY=1` senza
`TEXT_GENERATION_FAILED`, `CLIP_DURATION_MISMATCH` o
`SOURCE_SUBTITLES_UNUSABLE`; la fase `generate` scende rispetto alla baseline
seriale senza saturare Ollama/GPU.

### P3 — doppio encode NVENC → x264 🔒

Misurato: ~15,7 s di x264 per clip dopo un render NVENC da ~48 s
(`perf-garlasco-longform-20261209/02-canonical-x264-dopo-nvenc.md`). Non è un
bug: è il prezzo della lane canonica unica. Si toglie solo insieme a M5. Se M5
non è pronto, **lasciare il pass x264**: il risparmio non vale un
`SOURCE_CERTIFICATION_INCOMPATIBLE` su un longform da 90 segmenti.

---

## 6. O1 — `velox preview-frame` ➖ facoltativo

**Stato.** Non implementato. Non è un criterio di accettazione del ticket 16:
è un'attrezzo per evitare di scoprire dopo 20 minuti che un effetto è
invisibile.

**Progetto minimo, se lo si vuole.**

1. `cmd/velox/preview_frame.go`: sottocomando
   `velox preview-frame PAYLOAD.json --scene <id> --out frame.png`.
2. Riusare il resolver del payload e il renderer di un singolo frame; non
   avviare TTS, generazione testo o final job.
3. Accettare `--effect` per sovrascrivere l'EffectStack della scena e
   `--at-ms` per scegliere il frame.
4. Test: payload con scanlines `amount=0.08/wavelength=0.12` produce un
   warning `EFFECT_NEARLY_INVISIBLE` (già in `payloadcheck`) e un PNG;
   nessuna chiamata di rete.
5. Accettazione: un frame in <2 s su una scena già materializzata, exit 0,
   PNG leggibile.

**Perché è rimandato.** Richiede un percorso di render locale che oggi non è
esposto dalla CLI; il valore è reale solo se il renderer è già caldo. Il
warning di perceptibilità (ticket 16, P2-7) copre il caso che ha bruciato v4
senza nuovo codice di rendering.

---

## 7. Sequenza live consigliata (una sola passata)

Eseguire in quest'ordine. Ogni passo produce un output da allegare al ticket.

### Passo 0 — bonifica e attribuzione

```bash
cd refactored
git status --porcelain
git log --oneline -1
# Non committare modifiche di altre sessioni. Il deploy deve partire da un
# commit identificabile; se il tree è sporco, usare una release tree pulita.
```

### Passo 1 — deploy Producer + tool

```bash
cd refactored
scripts/deploy/pipelinegen_deploy.sh --dry-run
scripts/deploy/pipelinegen_deploy.sh
# Salvare: SHA del commit, sha256 di bin/pipelinegen, SHA di bin/velox e
# bin/admin stampati dal deploy (build-tools), output di /health.
```

### Passo 2 — matrice preflight (nessun job)

```bash
cd refactored
for f in v2 v3 v8 v9d v9e; do
  echo "=== $f ==="
  VELOX_PREFLIGHT_ONLY=1 scripts/submit-and-poll.sh \
    "ops/jobs/garlasco_gM_7UnW1YZw_20261209/<payload-$f>.json" garlasco
done
```

Attesi: v2 → `SOURCE_SUBTITLES_UNUSABLE`; v3 → 6
`SCENE_WITHOUT_VISUAL_SOURCE`; v8/v9d → `CLIP_DURATION_MISMATCH`; v9e → `ok`.

### Passo 3 — lane longform

```bash
# Tre longform insieme; atteso 1 RUNNING, 2 in attesa, nessun lease scaduto.
# Il deferral deve comparire nei log come script_longform_deferred.
```

### Passo 4 — replay v7 con cache per segmento

Modificare **un** segmento del payload v7 e rilanciare. Atteso ≥89/90 cache
hit, nessun kill per word-count, tempo di generazione quasi nullo.

### Passo 5 — worker 57

```bash
ssh root@<worker-57> 'hostname -I; docker ps; curl -fsS http://127.0.0.1:8081/health/ready'
# Aggiornare l'immagine al commit che contiene d24448bd + i test del worktree.
# Canary corto + canary >30 min: verificare SHA, probe_ms, nessun PROBE_* nel
# codice d'errore, /dev/shm vuoto dopo il job.
```

### Passo 6 — scope M2M

```bash
# Sul Master: provision/rotate con entrambi gli scope (M1).
# Sul Producer: aggiornare ~/creator-77-master.env e lanciare le due probe.
```

### Passo 7 — Drive single-hop — ✅ eseguito il 2026-12-09

Il final job reale `totti-ilary-20261209-glitch-r6` (target
`job_6a8616af950579a6`) ha prodotto `delivery_status=SUCCEEDED`,
`drive_file_id=1VH1osfAzTk9szwgUV6fzDLedR5XIYOTt`, `artifact_url` Drive e
nessun download Producer (manifest con `path` vuoto). Output completo in §12.
Ripetere la prova dopo ogni deploy del DataServer.

### Passo 8 — DB read-only

Eseguire M6 su una copia e allegare i numeri. Nessun `VACUUM` se
`reclaimable` è trascurabile.

### Passo 9 — host 77 A/B

Solo dopo P1 misurato: una run con la topologia attuale e una con la nuova,
stessi 3 payload. Confrontare `lane_wait_ms`, `render_ms`, `encode_ms`,
`handoff_ms`, wall. Se la GPU non regge, tornare a 1 lane e chiudere il test
come “non conveniente”.

---

## 8. Criteri di accettazione

### Chiusi in-repo (con prova)

- [x] W1 — classificazione probe + retry + artifact-first; test
      `internal/publisher` verdi.
- [x] W2 — tetto tmpfs 256 MiB + cleanup; test `internal/taskrunner/executors`
      verdi.
- [x] M3 — receipt Drive single-hop nel DataServer + test
      `drive_delivery_receipt_test.go`; Producer proietta
      `DeliveryStatus/DriveFileID`.
- [x] M7 (parziale) — `worker_runtime` con `git_sha/worker_version` nel job
      status e health admin per worker.
- [x] P2 — leve payload e preflight già disponibili (ticket 16).

### Chiusi live (con prova)

- [x] M3 — receipt Drive verificato il 2026-12-09 su un final job reale:
      target `job_6a8616af950579a6`, `delivery_status=SUCCEEDED`,
      `drive_file_id=1VH1osfAzTk9szwgUV6fzDLedR5XIYOTt`, `artifact_url` Drive,
      Producer senza download (manifest `path=""`). Output in §12.

### Da distribuire

- [ ] W1/W2 — immagine worker 57 aggiornata e canary con SHA allegato.
- [ ] Ticket 16 — matrice preflight, lane, v7 replay e deploy con SHA.

### Live-only / bloccati

- [ ] W3 — hit rate e `transfer_cancelled` misurati prima/dopo il tuning.
- [ ] M1 — chiave `creator-77-master-01` con entrambi gli scope; due probe 200.
- [ ] M4 — split PREPARE completo con misura di `handoff_ms`.
- [ ] M5 — decisione avcC e, se si toglie x264, certificazione NVENC.
- [ ] M6 — report DB reale; eventuale remediation separata.
- [ ] P1/P3 — misura GPU e A/B encode su host 77.
- [ ] O1 — `preview-frame`, solo se il prodotto lo chiede.

---

## 9. Rischi e rollback

| Modifica | Rischio | Rollback |
|---|---|---|
| immagine worker 57 | regressione probe o staging | ripristinare l'immagine precedente; il commit è isolato |
| tuning cache | eviction troppo conservativa → disco pieno | ripristinare i default 3 min/80%/72%; monitorare `df` |
| rotazione chiave M2M | il Producer perde l'accesso finché non aggiorna l'env | tenere la vecchia chiave attiva fino alla probe verde, poi disabilitarla |
| route GET separate | client che si aspettano `jobs.submit` | rimontare `m2mJobsAuth`; è un cambio di contratto |
| 2–3 lane GPU | OOM Vulkan, job falliti | tornare a 1 lane/1 slot; nessun dato perso |
| togliere x264 | mix avcC → fallback o incompatibilità | riattivare il pass x264; è il default sicuro |
| `VACUUM` | corruzione se eseguito su DB vivo | mai sul vivo; `VACUUM INTO` su copia, backup prima |

---

## 10. Riferimenti

- `docs/tickets/incident-2026-12-09/16-run-bruciate-20261209-analisi-e-rimedi.md`
  — gli otto difetti del Producer, stato in-repo e prove live.
- `docs/tickets/incident-2026-12-09/01-final-output-invalid-probe-ucciso.md`
  — probe ffprobe e artifact-first.
- `docs/tickets/incident-2026-12-09/09-drive-upload-grandi-e-scope-m2m.md`
  — upload canonico, single-hop, scope.
- `docs/tickets/audit-lean-20261207/08-prepare-pre-audio-e-upload-diretto.md`
  — split PREPARE e doppio hop.
- `docs/tickets/audit-lean-20261207/15-verifica-master51-remoto.md`
  — verifica DB, con le cifre ancora non riprodotte.
- `docs/tickets/totti-ilary-certification-2026-11-30/35-STEP4-STEP5-MULTILANG-SPEED-AND-REMOTE-WORKER.md`
  — cache/prefetch e receipt Drive.
- `docs/tickets/perf-garlasco-longform-20261209/01-gpu-lanes-serializzati-producer-renderinggen-chronon.md`
  e `02-canonical-x264-dopo-nvenc.md` — lane GPU e doppio encode.
- `docs/operations/m2m-scope-provisioning-and-probes.md`,
  `docs/operations/social-publishing-m2m-surface.md`,
  `docs/operations/db-offline-vacuum-and-growth.md`.
- `scripts/ops/verify-master-social-scope.sh`,
  `ops/jobs/remote/provision-key.sh`,
  `scripts/submit-and-poll.sh`,
  `scripts/deploy/pipelinegen_deploy.sh`.

---

## 11. Nota finale sullo stato

Il lavoro **raggiungibile in questo repository** è completo: i fix del ticket
16 sono implementati e i test degli otto package sono verdi su HEAD; i fix
worker W1/W2 sono già nel repository del worker e i test dedicati sono verdi;
il receipt Drive single-hop è già nel DataServer ed è stato **verificato live**
il 2026-12-09 (§12). Non esiste, in questo checkout, un altro criterio di
accettazione eseguibile senza deploy o job reale.

Le voci non spuntate nella §8 non sono “lavoro dimenticato”: sono prove che
richiedono un host, una chiave o un video. Vanno eseguite nella sequenza della
§7 e allegate qui con gli output. Solo allora il ticket 17 può passare a
**CHIUSO**.

---

## 12. Appendice — log verifica M3 (2026-12-09)

**Contesto.** Final job reale `totti-ilary-20261209-glitch-r6`, Producer
`job_1796839654608265002_76d9a9f2`, target Master `job_6a8616af950579a6`,
worker `host_57_129_132_133` (`worker_version=v1.4.61`, image digest
`ab1ca4ee…ca13e`).

**Comando.**

```bash
set -a; . ~/creator-77-master.env; set +a
BASE="${VELOX_MASTER_URL%/}"
curl -fsS "$BASE/api/v1/jobs/job_6a8616af950579a6" \
  -H "Authorization: Bearer $VELOX_M2M_SECRET" \
  | jq '{status, delivery_status, drive_file_id, artifact_url, sha256,
         artifact_size_bytes, deliveries}'
```

**Ricevuto.** HTTP 200, `status=SUCCEEDED`, `delivery_status=SUCCEEDED`,
`drive_file_id=1VH1osfAzTk9szwgUV6fzDLedR5XIYOTt`, `artifact_url` Drive,
`sha256=164e291c…31790a`, `artifact_size_bytes=499549233`. Una sola delivery:
`drive-production`, `attempt=1`, `platform_media_id` uguale al file Drive,
`completed_at=2026-12-09T18:19:11Z`.

**Nessun download.** Nel `job_results.result_payload` del Producer il
`final_video` ha `path=""`, `remote_file_id=1VH1osfAzTk9szwgUV6fzDLedR5XIYOTt`,
`drive_file_id` uguale, `size_bytes=499549233`, SHA uguale e
`artifact_metadata.delivery_status=SUCCEEDED`. `materializeArtifact` salta il
download quando il receipt è SUCCEEDED con DriveFileID e URL HTTPS; il file è
rimasto su Drive e non è stato scaricato dal Master.

**Limiti noti.** `worker_runtime.git_sha` è vuoto: il receipt prova la consegna,
non l'identità git dell'immagine worker. Per W1/W2 resta valido il canary con
SHA dell'immagine richiesto nella §8. La query SQL diretta su `job_deliveries`
non è stata eseguita: il DataServer è sul Master remoto e questa sessione non
ha accesso SSH/DB. Il poll M2M espone la stessa riga (`deliveries[0]`) ed è la
prova usata qui.
