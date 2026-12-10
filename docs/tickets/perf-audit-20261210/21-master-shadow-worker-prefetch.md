# 21 — A4: Master in shadow (4× I/O) e Worker 57 con prefetch a 2

**Stato:** bloccato su `VeloxEditiingg` + deploy del Master/Worker. Nessuna
modifica applicata in questo repository.

## Sintomo

Il Master assembla ogni video più volte su disco, con fsync e SHA-256
ripetuti; il Worker 57 scarica con un solo stream e un pool HTTP da 2
connessioni, e non avvia il task finché il prefetch non è finito.

## Cause (verificate)

1. `VeloxEditiingg/DataServer/internal/config/config_runtime.go:83-90`:
   `VELOX_CHUNKED_DIRECT_ASSEMBLY` e `VELOX_PROMOTE_MODE` hanno default
   `"shadow"`. In shadow il Master scrive l'assembly su disco + fsync, lo
   rilegge per un terzo SHA-256 e lo copia in temp + fsync.
2. `VeloxEditiingg/DataServer/internal/store/blobstore.go:196-284`: dopo aver
   verificato che `os.Rename` è fattibile, copia comunque il file byte per byte.
3. `VeloxEditiingg/RemoteCodex/native/worker-agent-go/pkg/config/config_defaults.go:24-28`:
   `PrefetchMaxConcurrent = 2`, `StrictPrefetchClaim = true`,
   `DefaultAssetDownloadConcurrency = 8`.
4. `VELOX_ASSET_CHUNKED_DOWNLOAD` è `false` di default: un solo stream TCP sui
   file ≥ 64 MiB.
5. `worker-agent-go/internal/worker/asset_transferer.go:362-372`: i fetch
   diretti usano `http.DefaultTransport` (2 connessioni/host) invece del pool
   da 64.

## Piano completo

1. Portare i due default a `"enforce"` **solo dopo** un run di parità:
   ```bash
   VELOX_CHUNKED_DIRECT_ASSEMBLY=enforce
   VELOX_PROMOTE_MODE=enforce
   ```
   Confrontare SHA-256 e durata di 3 artefatti contro il percorso shadow.
2. In `blobstore.go`, usare `os.Rename` quando source e destination sono sullo
   stesso filesystem (`device` uguale) e la verifica del digest è già passata;
   la copia resta il fallback cross-device.
3. Worker:
   ```bash
   VELOX_PREFETCH_MAX_CONCURRENT=6
   VELOX_ASSET_CHUNKED_DOWNLOAD=true
   ```
   Con `StrictPrefetchClaim=true` il task parte solo a prefetch finito: alzare
   il pool è la leva, non togliere lo strict.
4. Sostituire `http.DefaultTransport` in `asset_transferer.go` con il
   `http.Client` del pool già configurato (riusare il transport da 64
   connessioni del downloader, non crearne un secondo).
5. Misurare: tempo `wait_before_assets`, `asset.download` p50/p95, RSS, e
   numero di `capacity_full` prima/dopo.

## Verifica

- Parità byte: tre artefatti con lo stesso SHA-256 nei due modi.
- `velox_render_upload_overlap_seconds` non deve peggiorare.
- Nessun `staging` orfano dopo il promote in enforce.

## Rollback

Rimettere `shadow` per entrambe le variabili e riavviare Master e Worker. La
copia byte-per-byte in `blobstore.go` è il fallback sicuro.

## Perché è bloccato

Il Master 51 non gira su questo host e `VeloxEditiingg` è un repository
separato: la modifica va coordinata con il deploy del DataServer. Il ticket è
pronto per essere eseguito da chi ha accesso al Master.
