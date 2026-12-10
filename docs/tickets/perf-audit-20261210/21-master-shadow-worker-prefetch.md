# 21 — A4: Master in shadow (4× I/O) e Worker 57 con prefetch a 2

**Stato:** **fatto nel codice** (`VeloxEditiingg` commit `4509c8be`); resta il
deploy del Master 51 e del Worker 57. Il canary enforce va confrontato con lo
shadow prima di considerarlo chiuso in produzione.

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

## Fix applicato (2026-12-10)

1. I due default sono ora `"enforce"` in
   `DataServer/internal/config/config_runtime.go`; `blobstore.go` usa già
   `os.Rename` same-device e ricade sulla copia cross-device (test
   `TestPromoteDurableEnforceRenamesOnSameFilesystem`).
2. Worker: `PrefetchMaxConcurrent=6`, `VELOX_ASSET_CHUNKED_DOWNLOAD=true` di
   default con un tri-state (`AssetChunkedDownloadSet`) che preserva un falso
   esplicito da JSON/env.
3. I fetch diretti di `asset_transferer.go` usano il transport pooled da 64
   connessioni, non `http.DefaultTransport`.
4. Verifiche: `go build ./...` in DataServer e worker-agent-go; test
   `internal/config`, `internal/deliveries`, `pkg/config`, `internal/worker`,
   `internal/mediarange`, `internal/publisher` verdi.

## Parità enforce (canary obbligatorio)

La parità shadow non è stata eseguita prima del flip: i test coprono rename e
fallback, non un artefatto reale. Al primo deploy eseguire:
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
   numero di `capacity_full` prima/dopo. Se un artefatto non è byte-identico
   allo shadow, rimettere `shadow` e aprire un ticket sul caso specifico.

## Verifica

- Parità byte: tre artefatti con lo stesso SHA-256 nei due modi.
- `velox_render_upload_overlap_seconds` non deve peggiorare.
- Nessun `staging` orfano dopo il promote in enforce.

## Rollback

Rimettere `shadow` per entrambe le variabili e riavviare Master e Worker. La
copia byte-per-byte in `blobstore.go` è il fallback sicuro.

## Perché resta aperto

Il codice è in `HEAD` (`4509c8be`), ma il Master 51 e il Worker 57 girano su
host remoti con binari propri. Il ticket si chiude quando i due binari sono
deployati e il canary enforce di tre artefatti passa.
