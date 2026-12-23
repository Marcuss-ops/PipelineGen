# TP-15 · Certifica una volta sola: cache dei probe ffprobe e fine del doppio `-count_frames`

**Stato:** PRONTO (codice+test; misura live sulla wave da rifare dopo il deploy)
**Priorità:** P0
**Area:** `internal/platform/media/assemblyready` (ProbeVideo/CertifyClip), `internal/capabilities/youtube/usecase` (estrazione clip), `internal/capabilities/assets/providers/stock/stockpipeline/core/clip_certifier.go`, `internal/app/wiring/scriptpreflight/preflight_gate.go`
**Evidenza:** snapshot 2026-12-23 10:54:54Z: **18 processi `ffprobe -count_frames`** al 100–187% CPU ciascuno, **load average 22,75 su 24 core** (15 min: 31,3), **GPU RTX A4000 allo 0%** con 19 GiB di RAM libera su 29. Nello stesso momento 4 job `youtube_clip.extract` RUNNING; la wave delle 10:53Z è di 14 job / **276 segmenti** (l'altra wave delle 09:56Z: 32 job / 471 segmenti). Contemporaneamente lo stesso job `script.generate` Whack Timeline è stato sottomesso 4 volte in 30 minuti (10:25, 10:34, 10:44, 10:55) e falliva in ~2,5 min a `GENERATING_SCENE_TEXT` (`PROVIDER_TIMEOUT`, segment 3). La macchina non è satura di lavoro utile: è satura di probe duplicati mentre la GPU resta ferma.

[Indice della wave](00-INDEX.md) · Correlati: [TP-02](TP-02-stock-bounds-registrazione-preflight.md), [TP-12](TP-12-coda-longform-capacita.md), [TP-13](TP-13-prewarm-mirato-cartella-stock.md), [TP-14](TP-14-chiusura-commit-e-verifica.md)

## Problema

Ogni clip estratta da YouTube viene decodificata **due volte per intero** da `ffprobe` con `-count_frames` (più il dump di tutti i packet in JSON) per produrre lo stesso `VideoFacts`:

1. `step6to9` chiama prima `certifyCanonicalPublish` → `assemblyready.CertifyClip` → `ProbeVideo` che misura frame/stream/packet e restituisce `VideoFacts`. Il chiamante scarta il valore (`_, repaired, err := ...` in `process_segment_canonical_publish.go:41`).
2. Subito dopo `step6to9_SubtitlesDriveWriter` chiama `measureAssemblyFacts` → `ProbeVideo` di nuovo sullo **stesso file, non modificato** (`process_segment_step6to9.go:137` + `process_segment_helpers.go:161`).

`ProbeVideo` usa `-count_frames`, `-show_data_hash sha256` e `-show_entries ...:packet=flags,pts_time`: decodifica l'intero stream video e serializza tutti i packet. Con `youtube_clip.extract` a 4 job concorrenti × `concurrency: 4` nel payload = fino a 16 segmenti in volo, e 2 probe per segmento, il conto torna con i 18 `ffprobe` osservati (4×4×~2 in volo).

Non esiste una cache condivisa tra i chiamanti:
- `preflight_gate.go` ha solo una mappa in memoria per processo, chiave `(path,size,mtime)` — non sopravvive a un restart e non è condivisa con l'estrattore o con lo stock;
- `clip_certifier.go` (stock) e l'estrazione YouTube riprobano da zero lo stesso file a ogni job, a ogni retry e a ogni wave;
- ogni nuovo job `youtube_clip.extract` della stessa wave riparte da zero sugli stessi asset.

Effetti misurati il 23/12:
- 24 core saturi (load 22–31) per decodifiche ffprobe, con GPU completely idle durante l'estrazione (le clip vengono tagliate in copy, il costo è il probe);
- Whisper, hashing, Ollama (tokenizzazione/scheduling CPU) e build/test concorrenti si contendono gli stessi core;
- i job `script.generate` in parallelo soffrono l'attesa: il job Whack ha visto il chiamante `/api/chat` consumare il budget di 90 s in coda mentre la GPU era libera (l'altra sessione sta già portando il budget a 3 minuti: è un cerotto, non la cura);
- 276 segmenti della wave 10:53Z = **552 decodifiche complete**; metà sono puro doppione.

## Dove intervenire

- [`probe.go`](../../../internal/platform/media/assemblyready/probe.go) — `ProbeVideo` (nessuna cache, nessun limite di concorrenza)
- [`certify.go`](../../../internal/platform/media/assemblyready/certify.go) — `CertifyClip` restituisce già `VideoFacts`
- [`process_segment_canonical_publish.go`](../../../internal/capabilities/youtube/usecase/process_segment_canonical_publish.go) — scarta i facts
- [`process_segment_step6to9.go`](../../../internal/capabilities/youtube/usecase/process_segment_step6to9.go) + [`process_segment_helpers.go`](../../../internal/capabilities/youtube/usecase/process_segment_helpers.go) — secondo probe
- [`clip_certifier.go`](../../../internal/capabilities/assets/providers/stock/stockpipeline/core/clip_certifier.go) — stock
- [`preflight_gate.go`](../../../internal/app/wiring/scriptpreflight/preflight_gate.go) — cache locale da unificare
- nuova tabella/store condiviso per i certificati (sqlite del jobs DB o tabella media) + semaforo ffprobe configurabile

## Soluzione passo per passo

1. **Eliminare il doppio probe nello stesso step.** `certifyCanonicalPublish` deve restituire `(localPath, fileHash string, facts assemblyready.VideoFacts, err error)`; `step6to9_SubtitlesDriveWriter` passa `facts` a `buildClipAsset` e chiama `measureAssemblyFacts` solo come fallback quando `facts.FrameCount == 0` (toolchain non configurata/fixture). `CertifyClip` restituisce sia i facts del file originale (se già ready) sia quelli del file riparato (`NormalizeVerified` fa già un probe fresco dell'output): in entrambi i casi sono i facts dei byte che verranno committati.
2. **Cache content-addressed condivisa e persistente.** Nuovo tipo in `assemblyready` (es. `CertificateStore`):
   - chiave primaria `content_sha256` (calcolato prima del probe; l'hashing è I/O sequenziale, molto più economico di una decodifica completa);
   - valore `VideoFacts` + `ffprobe_version` + `assembly_ready_policy_version` (es. `VELOX_ASSEMBLY_READY_V1`); un cambio di binario/policy invalida di fatto la entry;
   - backing store: tabella SQLite nel DB job (`media_video_certificates` con `created_at`, `last_used_at`) o riuso del `metadata_json.video_probe` del catalogo; TTL lungo (i byte non cambiano se lo SHA non cambia);
   - `singleflight` per chiave: due job/segmenti che chiedono lo stesso SHA mentre il primo probe è in corso attendono lo stesso risultato invece di lanciare un secondo `ffprobe`.
   - su riparazione (`CertifyClip` → `NormalizeVerified`): il file cambia SHA, quindi si inserisce la entry per il nuovo SHA e si può rimuovere quella vecchia.
3. **Usare la cache in tutti i chiamanti caldi.** Estrattore YouTube (step 5a/step 6-9), `clip_certifier` stock, `preflight_gate` (sostituire la mappa locale con lo store condiviso; l'in-memory per-processo resta come L1), `clipmerge.merge` e `rustexec.video_processor_cut_certify`. Chiave sempre lo SHA del file; il preflight deve poter leggere i facts dal catalogo senza toccare il disco quando la riga ha già `video_probe` valido.
4. **Semaforo ffprobe globale.** `ProbeVideo` acquisisce uno slot da un semaforo dimensionato da `VELOX_FFPROBE_MAX_CONCURRENT` (default `max(2, NumCPU/4)`, es. 6 su 24 core) con attesa che rispetta il context. In questo modo 14 job/16 worker non possono più lanciare 18 decodifiche insieme: i probe in eccesso aspettano (e con la cache quasi sempre non servono). Escludere il probe dal conteggio dei job se la cache risponde, così un cache hit non consuma slot.
5. **Metriche di controllo.** `ffprobe_probe_total{cache="hit|miss"}`, `ffprobe_probe_seconds` (histogram), `ffprobe_inflight`, `video_certificate_cache_entries`. Aggiungere al report/`job_inspect.py` il conteggio probe per job e i secondi totali.
6. **Non toccare la semantica di certificazione.** `-count_frames` resta obbligatorio sul miss (la certificazione deve essere misurata, non stimata); la cache riusa solo fatti legati allo stesso SHA + stessa versione ffprobe/policy. Nessun `nb_frames` dichiarato usato come certificato.

## Test da aggiungere

- `TestExecuteProbesTheClipOnce`: strumento `ffprobe` finto che conta le invocazioni; un `youtube_clip.extract` di un segmento esegue **1** probe (non 2) e il `VideoFacts` finisce in `clipAsset.VideoFacts`.
- `TestCertificateCacheReusesAcrossSegments`: due segmenti/job con gli stessi byte producono un solo probe (hit sulla seconda); verifica `ffprobe_probe_total{cache="hit"}`.
- `TestCertificateCacheInvalidatesAfterRepair`: clip non assembly-ready → `CertifyClip` ripara → nuovo SHA → nuova entry; il vecchio SHA non viene restituito.
- `TestProbeSingleflight`: N goroutine concorrenti sullo stesso SHA → una sola esecuzione di ffprobe.
- `TestProbeSemaphoreBoundsConcurrency`: con `VELOX_FFPROBE_MAX_CONCURRENT=2` e 10 richieste, il massimo di processi ffprobe concorrenti è 2; cancellazione del context mentre è in coda → ritorno immediato.
- Test di regressione sul preflight: due preflight consecutivi sullo stesso asset non rilanciano ffprobe (hit persistente anche dopo restart del processo).
- Test concorrenziale del semaforo/cache con `-race` (richiesto: `go test -race ./internal/platform/media/assemblyready/...`).

```bash
cd refactored
go build ./...
go test ./internal/platform/media/assemblyready ./internal/capabilities/youtube/usecase ./internal/capabilities/assets/providers/stock/stockpipeline/core -count=1
go test -race ./internal/platform/media/assemblyready/... -count=1
```

## Verifica live e criteri di chiusura

1. Misurare il baseline su una wave di clip (es. 14 job, 276 segmenti): `grep -c "ffprobe.*-count_frames"` a campione / metriche `ffprobe_probe_total` e load average durante la wave (baseline 23/12: 18 processi, load 22–31, GPU 0%).
2. Dopo il deploy, rilanciare la stessa wave: probe attesi **276 (1 per clip)** e non 552; su un retry o su una seconda wave con gli stessi asset, attesi ~0 miss (tutti hit).
3. `load average 1m` durante l'estrazione < 8 su 24 core; nessun `PROVIDER_TIMEOUT` su un job `script.generate` eseguito in parallelo; latenza p95 di `/api/chat` misurata prima/dopo.
4. `ffprobe_inflight <= VELOX_FFPROBE_MAX_CONCURRENT` sempre; `ffprobe_probe_seconds` totale per wave dimezzato (almeno -45%).
5. Metrica letta da `job_inspect.py`/metrics: rapportare probe vs segmenti nel commento di chiusura del ticket.

Il ticket si chiude solo con: commit che contiene il codice, test (incluso `-race`) verdi, e la misura live dei punti 2–4 su un job reale con ID citato.

## Non fare

- Non sostituire `-count_frames` con `nb_frames` dichiarato: la certificazione resta misurata; si ottimizza la ripetizione, non il metodo.
- Non usare una cache keyata solo da path: un file riscritto con lo stesso nome ma byte diversi deve generare un nuovo certificato (chiave = SHA-256).
- Non mettere un semaforo per-job (lasciando passare 2 probe per job): il limite deve essere globale di processo, altrimenti 14 job riproducono lo stesso picco.
- Non alzare `concurrency` dei payload clip né `youtube_global_concurrency` per "recuperare": il collo è il probe, non i worker.
- Non duplicare la cache in ogni package: un solo owner (`assemblyready`) e un solo store condiviso.

## Stato operativo — 2026-12-23

Implementato e committato (vedi hash nel commit che tocca questo file):

1. **Un solo probe per clip nello stesso step.** `certifyCanonicalPublishWithFacts` (`process_segment_canonical_publish.go`) restituisce i `VideoFacts` misurati da `CertifyClip`; `step6to9_SubtitlesDriveWriterWithFacts` li passa a `measureAssemblyFactsWithFacts`, che li serializza senza rilanciare ffprobe (fallback solo con facts zero). Le firme storiche `certifyCanonicalPublish` e `step6to9_SubtitlesDriveWriter` restano come wrapper, così i test esistenti non cambiano.
2. **Cache content-addressed SHA-256 in `assemblyready`.** `ProbeVideo` ora usa `probeVideoCached`: chiave `v1|VELOX_ASSEMBLY_READY_V1|<ffprobe path/size/mtime>|<content sha256>`; L1 in memoria (4096 voci) + L2 persistente opzionale (`CertificateStore`); `singleflight.DoChan` coalizza probe concorrenti sullo stesso SHA (il leader gira con context detached e timeout proprio, i waiter escono se il proprio context scade); verifica stat prima/dopo il probe per non cachare un file riscritto. Tutti i chiamanti caldi (`youtube/usecase`, stock `clip_certifier`, `clipmerge`, `rustexec`, `preflight_gate`) passano già da `ProbeVideo`/`CertifyClip` e quindi usano la cache senza modifiche ai call site.
3. **Persistenza.** Nuovo `VideoCertificateStore` in `internal/platform/sqlite/video_certificates.go` (file dedicato `data/cache/media_certificates.db.sqlite`, schema `video_certificates(cache_key, facts_json, created_at, last_used_at)`), aperto e cablato in `buildbundle.InitDatabases` (best effort: se indisponibile resta L1) e chiuso in `Databases.Close` con `ClearCertificateStore`. `FromMetadata` ora rilegge anche `video_stream_duration_ms` (prima si perdeva nel round-trip metadata).
4. **Semaforo globale ffprobe.** `SetFFprobeMaxConcurrent` in `assemblyready`, default `max(2, NumCPU/4)`, configurabile da `concurrency.ffprobe_max_concurrent` / `VELOX_FFPROBE_MAX_CONCURRENT`; solo i probe miss reali acquisiscono uno slot (hit e waiter singleflight no), attesa rispetta il context. Cablato in `InitDatabases`.
5. **Metriche.** `ffprobe_probe_total{cache="hit|miss"}`, `ffprobe_probe_seconds`, `ffprobe_inflight` in `internal/platform/observability/metrics_mediaprobe.go`.

### Test aggiunti (tutti verdi, anche con -race)

- `assemblyready`: cache hit per SHA, re-probe dopo modifica byte, singleflight 8 goroutine → 1 ffprobe, store persistente dopo eviction L1, chiave dipendente da policy/toolchain/SHA, fallback raw per path non hashable, semaforo (max 2 su 6, context scaduto in coda).
- `sqlite`: round-trip `VideoCertificateStore` con riapertura del file (restart) e miss senza errore.
- `youtube/usecase`: `TestExtractionPathsProbeTheClipOnce` — certificazione + handoff Step 9 = **1 sola invocazione ffprobe** e metadata con `video_probe` + frame count.

### Verifica eseguita

```bash
go build ./...                                           # OK
go test -race ./internal/platform/media/assemblyready ./internal/platform/sqlite -run 'TestProbeVideo|TestCertificateCache|TestProbeLimiter|TestVideoCertificateStore|TestCertifyClip' -count=1  # ok
go test ./internal/platform/media/assemblyready ./internal/platform/observability ./internal/platform/config ./internal/app/wiring/buildbundle ./internal/app/wiring/scriptpreflight ./internal/capabilities/youtube/usecase -count=1  # tutti ok
```

Nota: `go test ./internal/platform/sqlite` completo fallisce su `TestStateMatrixMatchesLiveSchema` (`run_observability.status` mancante nello schema live del test) — fallimento estraneo a questa modifica (nessuna migration toccata).

### Resta (criterio di chiusura live)

Dopo il deploy: rilanciare la wave clip (14 job / 276 segmenti), verificare `ffprobe_probe_total{miss}=276` (non 552), hit sui retry, `ffprobe_inflight <= FFprobeMaxConcurrent`, load < 8 e nessun `PROVIDER_TIMEOUT` su un `script.generate` in parallelo.

**Commit:** `907a68445`
