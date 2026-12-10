# 20 — A3: freni legacy in `config.yaml` e nelle unit systemd

**Stato:** fatto nel repository; i drop-in live vanno rimossi a mano.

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

Il primo disattiva il PREPARE remoto in parallelo agli overlay; il secondo è un
manifest globale vecchio. Rimuovere i drop-in, `daemon-reload`, restart.
Verificare con `systemctl show pipelinegen.service -p Environment`.

## Verifica

```bash
cd refactored && go test ./internal/platform/config/ ./internal/app/modules/lifecycle/
```

Dopo il restart: `/ready`, poi un job stock con 6 download e 5 cut; controllare
`worker pool` nei log e che il delivery Drive avvenga dopo l'estrazione.

## Rollback

Ogni voce è indipendente: ripristinare il singolo valore YAML e riavviare. Per
`chronon3d-b` basta togliere la riga `Environment` e riavviare l'unit.
