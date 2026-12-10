# 20 — A3: freni legacy in `config.yaml` e nelle unit systemd

**Stato:** fatto nel repository e applicato live il 2026-12-10 (con una sola eccezione motivata: `VELOX_FINAL_JOB_SPLIT_PREPARE`).

## Sintomo

Un host da 24 thread lavorava con metà CPU ferma, un pool generale da 4
worker e upload Drive sincroni nel critical path di ogni clip.

## Cause e fix

### 1. `jobs.max_parallel_per_project: 1` — **fatto**

`internal/app/modules/lifecycle/jobrunner.go:74-79` fa
`max(4, MaxParallelPerProject)`: il valore 1 non significava “uno alla volta”
(quello è il compito dello scheduler), significava “pool generale = 4”.
Portato a **16** (il default del campo in `internal/platform/config/jobs.go:72`).

### 2. `concurrency.max_concurrent_stock_cuts: 3` — **fatto**

3 tagli × `video.encoder_threads: 4` = 12 thread su 24. Portato a **5**
(20 thread), coerente con la misura già citata nel commento: 0,91 s/clip a 12
concorrenti contro 1,35 s a 3.

### 3. `youtube_clip_delivery_mode` — **fatto**

Era al default `sync` (`internal/platform/config/jobs.go:107-112`): due upload
Drive bloccanti per clip. Aggiunto `jobs.youtube_clip_delivery_mode: "deferred"`
in `config.yaml`; l'outbox a 4 worker è già implementato.

### 4. `reranker.enabled: true` con :8091 spento — **fatto**

`config.yaml` ora ha `reranker.enabled: false`. Con il server assente una
ricerca semantica veniva **rifiutata** (fail-closed), non solo rallentata.
Riattivare solo dopo aver avviato `scripts/reranker_server.py` e verificato
`curl -s http://127.0.0.1:8091/rerank`.

### 5. `logging.level: "debug"` — **fatto**

Portato a `"info"`. Il volume di log non cambia il comportamento ma satura I/O
e rende illeggibili le tracce utili.

### 6. `chronon3d-b.service` senza session reuse — **fatto**

Aggiunto `Environment=CHRONON_ENCODER_SESSION_REUSE=1`, come l'unit primaria.
Metà dei render overlay pagava l'init NVENC (~0,6 s) e perdeva il riuso.

### 7. Whisper `PARALLEL=1` vs `MAX_CONCURRENCY=4` — **respinto con evidenza**

Il commento dell'unit e la misura del 2026-12-10 (4 richieste: 17,46 s contro
17,15 s per una) mostrano che CTranslate2 non parallelizza l'inferenza. Alzare
`VELOX_WHISPER_DAEMON_PARALLEL` aumenterebbe solo VRAM e contesa. Il client può
tenere 4 richieste in volo: è una coda, non un freno.

### 8. Drop-in live da rimuovere — **azione operativa**

Nel systemd live (non nel repository):

```bash
systemctl cat pipelinegen.service
# cercare:
#   VELOX_FINAL_JOB_SPLIT_PREPARE=false
#   VELOX_MEDIA_MANIFEST_PATH=.../pinned-garlasco-production.json
```

**Eseguito il 2026-12-10 17:23 UTC:**

- `media-manifest.conf` → rinominato in
  `media-manifest.conf.disabled-20261210`; `daemon-reload`; Producer riavviato
  (`/ready` 200, build invariata `452ba2207`).
- `chronon3d-b.service.d/10-session-reuse.conf` creato con
  `CHRONON_ENCODER_SESSION_REUSE=1`; unit riavviata. Verificato con
  `systemctl show chronon3d-b.service -p Environment`.
- `final-job-split-prepare.conf` **lasciato attivo di proposito**: il commento
del drop-in documenta un guasto di correttezza (FINALIZE remoto
`SUCCEEDED` con un MP4 che conteneva solo la clip base). Riabilitare il
PREPARE parallelo solo dopo il confronto pixel a pixel descritto nel ticket
20/A3; fino ad allora la velocità non vale un output sbagliato.

Verifica:

```bash
systemctl show pipelinegen.service -p Environment | tr ' ' '\n' | grep -E 'SPLIT_PREPARE|MEDIA_MANIFEST'
# atteso: solo VELOX_FINAL_JOB_SPLIT_PREPARE=false
systemctl show chronon3d-b.service -p Environment | grep CHRONON_ENCODER_SESSION_REUSE
# atteso: CHRONON_ENCODER_SESSION_REUSE=1
```

## Verifica

```bash
cd refactored && go test ./internal/platform/config/ ./internal/app/modules/lifecycle/
```

Dopo il restart: `/ready`, poi un job stock con 6 download e 5 cut; controllare
`worker pool` nei log e che il delivery Drive avvenga dopo l'estrazione.

## Rollback

Ogni voce è indipendente: ripristinare il singolo valore YAML e riavviare. Per
`chronon3d-b` basta togliere la riga `Environment` e riavviare l'unit.
