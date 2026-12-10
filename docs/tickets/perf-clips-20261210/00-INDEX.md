# Performance clip e stock — 2026-12-10

Pacchetto nato dai job Sauce Walka (28 clip) e Lil Durk / OTF Jam (20 clip) e
dal benchmark sul cutter. Ogni ticket contiene: sintomo misurato, causa,
procedura completa di risoluzione, verifica e rollback.

| # | Ticket | Stato | Guadagno atteso |
|---|--------|-------|-----------------|
| 01 | [Whisper daemon in crash-loop](01-whisper-daemon-crash-loop.md) | **RISOLTO** | ~40–46% dell'estrazione (15–24 s → 2 s/clip) |
| 02 | [Outbox media seriale](02-outbox-media-seriale.md) | **RISOLTO** (da validare su job) | coda post-estrazione 2m01s → ~30–40 s |
| 03 | [Payload a concurrency 3](03-payload-concurrency-3.md) | **RISOLTO** | estrazione ~1,5–1,7× con 5 lane |
| 04 | [Filtri scale→fps](04-filtri-scale-prima-di-fps.md) | **RISOLTO e deployato** | meno lavoro CPU sui sorgenti 60 fps; output identico |
| 05 | [Stock: publish seriale dopo tutti i cut](05-stock-publish-seriale.md) | **RISOLTO nel codice**, da distribuire e misurare | coda publish 1m30–2m05 → <30 s |
| 06 | [NVENC: identità avcC e semaforo](06-nvenc-identita-e-semaforo.md) | **CHIUSO — NON ATTIVABILE**: FFmpeg produce `3bfc8edd…`/`02dd5a97…`, non `fee62853…`; resta libx264 | encode 18,5 s → 6,4 s (≈3,3×) |
| 08 | [Metodo hash `avcC`](08-metodo-hash-extradata.md) | **RISOLTO**: `-show_data_hash` è autoritativo; il parser del dump testuale perdeva il primo byte | — |
| 09 | [Final job: lease TTL del Master](09-final-job-master-lease-ttl.md) | **APERTO — P0**: `REMOTE_JOB_STALE` dopo 67/67 render; il retry ha poi chiuso con riuso degli artefatti, causa lease/heartbeat aperta | job finale 11:27:27 → SUCCEEDED 11:31:06 |
| 10 | [Probe 20 clip: wall time](10-probe-cut-wall-time.md) | **APERTO — P1**: 20/20 OK ma 207 s contro 120 s; `segment_fanout` 99,85% | 4m52s → 3m27s |
| 11 | [`INCOMPLETE_RENDER_SET`](11-incomplete-render-set.md) | **APERTO — P0**: 67 successi + 4 falliti su 67 attesi; job r5 in DLQ | — |
| 12 | [Sottotitoli seriali nel delivery](12-texttracks-delivery-seriale.md) | **APERTO — P0**: job E2E al 95% per >10 min; 2 upload per asset in sequenza | target ≤25 s |
| 07 | [Sidecar e `write_summary`](07-sidecar-e-write-summary.md) | **RISOLTO (Parte A)** | evita upload orfani; rimuove un flag morto |

## Ordine di esecuzione consigliato

1. Ticket 01–04: già applicati; il prossimo job clip li usa senza altre azioni.
2. Ticket 05: implementato; misurare la coda publish al prossimo job stock.
3. Ticket 06: bloccato dalla misura `3bfc8edd…`; serve una terza identità o la
   ricetta nativa di Chronon3d. Non attivare NVENC nel frattempo.
4. Ticket 07: `write_summary` rimosso con test; sidecar resta seriale per clip.

## Verifica rapida dello stato

```bash
systemctl is-active velox-whisper-daemon pipelinegen.service
systemctl show pipelinegen -p Environment | tr ' ' '\n' | grep -E 'CONCURRENT|OUTBOX'
curl -s http://127.0.0.1:8000/ready
```

## Rollback globale

- Whisper: `sudo systemctl stop velox-whisper-daemon`; il client Go torna al
  bridge subprocess (più lento, stessa correttezza).
- Outbox: `VELOX_MEDIA_OUTBOX_CONCURRENCY=1` + restart.
- Filtri: ricostruire il crate dal commit precedente e sostituire
  `refactored/bin/pipelinegen-muscles`; il backup locale usato in questo run è
  `/tmp/pipelinegen-muscles.pre-fps`.
- Payload: riportare `concurrency` a 3 nei `build_payload.py`.
