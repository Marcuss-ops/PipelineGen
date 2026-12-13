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
| 09 | [Final job: lease TTL del Master](09-final-job-master-lease-ttl.md) | **BLOCCATO — P0**: `LEASE_EXPIRED` sul task lease da 30m (`sqlite_task_lease_expire.go`), non sul prepare TTL da 45m; serve renew lato Master (ticket 13) e deploy | job finale 11:27:27 → SUCCEEDED 11:31:06 |
| 10 | [Probe 20 clip: wall time](10-probe-cut-wall-time.md) | **APERTO — P1**: 20/20 OK ma 207 s contro 120 s; `segment_fanout` 99,85% | 4m52s → 3m27s |
| 11 | [`INCOMPLETE_RENDER_SET`](11-incomplete-render-set.md) | **RISOLTO nel codice** (`bcf329e9a`): set certificato per identità, fallimenti stale potati, `failed_ids` nel report; r5 da riaccodare dopo il deploy | — |
| 12 | [Sottotitoli seriali nel delivery](12-texttracks-delivery-seriale.md) | **RISOLTO nel codice** (`52320b2ac`): batch `texttracks.materialize` con pool da 4, ordine preservato, fallimenti isolati; misura E2E da rifare | target ≤25 s |
| 13 | [Task lease renew per il final job](13-task-lease-renew-final-job.md) | **APERTO — P0 esterno**: diagnosi e fix in `VeloxEditiingg/DataServer` + heartbeat producer | elimina `LEASE_EXPIRED` nei run >30m |
| 14 | [Deploy del candidato e test live 3–5](14-deploy-e-test-live.md) | **APERTO — operativo**: il binario live è precedente ai fix 11/12; mancano misure E2E e cartella stock di test | chiude i criteri live di 11/12/10/05 |
| 15 | [Drift Git dei submodule](15-drift-git-submodule.md) | **APERTO — igiene**: modifiche non committate in BrainRust/RenderingGen/VeloxEditiingg, 2 commit Master non pushati | allinea codice e binari live |
| 16 | [`active_key` terminale blocca il replay](16-active-key-terminal-blocca-replay.md) | **RISOLTO nel codice**: l'indice UNIQUE copriva i job terminali; il batch identico non veniva riaccodato e il parent restava al 95% | rerun E2E dopo la migrazione 011 |
| 17 | [Evento Drive soppresso dal replay](17-drive-outbox-suppressed-replay.md) | **RISOLTO nel codice**: la chiave content-only dell'outbox Drive sopprimeva il re-delivery verso una folder diversa; ora la chiave include il digest del payload | chiude `drive_pending=20` |
| 07 | [Sidecar e `write_summary`](07-sidecar-e-write-summary.md) | **RISOLTO (Parte A)** | evita upload orfani; rimuove un flag morto |

> **Aggiornamento 2026-12-12 19:41Z** — il binario live è `8317b62b7`
> (18:23:55Z) e **contiene `bcf329e9a` e `52320b2ac`**: il ticket 14 non è più
> «deploy mancante», restano le misure E2E e la cartella stock di test. Il
> ticket 09/13 (lease renew) resta bloccato sull'accesso a Master 51. Dettaglio
> in [APERTI-20261212-COSA-MANCA.md](../APERTI-20261212-COSA-MANCA.md).

## Ordine di esecuzione consigliato

1. Ticket 01–04: già applicati; il prossimo job clip li usa senza altre azioni.
2. Ticket 05: implementato; misurare la coda publish al prossimo job stock.
3. Ticket 06: bloccato dalla misura `3bfc8edd…`; serve una terza identità o la
   ricetta nativa di Chronon3d. Non attivare NVENC nel frattempo.
4. Ticket 07: `write_summary` rimosso con test; sidecar resta seriale per clip.
5. Ticket 13: senza il renew del task lease, ogni final job oltre i 30 minuti
   può tornare `REMOTE_JOB_STALE` anche con tutti i render certificati.
6. Ticket 14: solo dopo il deploy del binario che contiene `bcf329e9a` e
   `52320b2ac` si possono chiudere i criteri live di 11 e 12 e il Test 3 a host
   idle. Il Test 5 richiede una cartella Drive dedicata.
7. Ticket 15: allineare i submodule prima di costruire un nuovo binario, per
   non perdere le modifiche già presenti solo nel working tree.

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
