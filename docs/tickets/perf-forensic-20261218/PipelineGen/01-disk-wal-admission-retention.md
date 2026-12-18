# 01 — [P0] Disco al limite: admission control, WAL e retention verificabile

**Stato:** aperto / da implementare o certificare. **Data:** 2026-12-18. **Owner tecnico:** PipelineGen. Fonte: report telemetrico fornito (13–17/12), repository main consultato il 18/12; i dati live non sono stati riletti. I target sono proposti, non risultati già ottenuti.

## Evidenza e diagnosi
Il report 13–17/12 dichiara 98% di utilizzo, 6,7 GB liberi, WAL jobs 2,38 GB e API 485 MB. Sono dati riportati, non una lettura live. Un output da 1 GB non è l'intero fabbisogno: backup, frammenti, download, tmpfs con spill e outbox amplificano il picco. Esiste già il fix retention del 16/12 (docs/tickets/risoluzione-20261216/09-P2-retention-db-e-dimensioni.md) e il runbook docs/operations/db-offline-vacuum-and-growth.md; non riproporre la vecchia correzione come nuova.
## Piano operativo (prima di altri interventi)
1. Rilevare filesystem e inode con df -hT, df -i, du -x --max-depth=2 sulle sole root dati; identificare mount di DB, staging, cache, outbox, workspace e backup; mappare i file a lease/job attivo. Misurare WAL/DB, file cancellati ancora aperti e journald. Non cancellare nessun WAL/SHM o asset referenziato.
2. Sospendere nuove ammissioni longform/ingest, lasciare terminare o checkpointare gli attivi mediante drain; salvare inventario job, hash e stato outbox. Recuperare spazio solo da cache ricostruibile non leased e log secondo policy; spostare backup consistenti su volume separato, non duplicarli sul disco quasi pieno.
3. Identificare writer e lettori lunghi. Dopo backup SQLite .backup e quick_check sul backup, usare PRAGMA wal_checkpoint(PASSIVE) e registrare la tripla busy/log/checkpointed. In finestra offline, dopo drain/stop concordati, TRUNCATE; se busy, diagnosticare transazioni/connessioni prima di riprovare. VACUUM o VACUUM INTO solo con spazio temporaneo calcolato (fino a ~2 volte DB) e rollback verificato, mai d'urgenza a disco pieno. Seguire runbook citato; confrontare conteggi job/outbox e integrity_check dopo.
4. In internal/platform/sqlite/retention.go e internal/capabilities/assets/maintenance/run_cleanup.go misurare risultati effettivi: non loggare checkpoint completato se busy; usare retention a batch, limite transazioni, pianificazione off-peak, cancellazione a età/stato e pin. Evitare doppio VACUUM (già corretto); verificare timeout reale e config deployata. journal_size_limit non limita un WAL bloccato da reader.
5. Introdurre un admission gate comune (spazio e inode per mount, stima bytes per job + riserva atomica condivisa, hysteresis e TTL/lease). Soglie iniziali proposte: warning 80%, stop nuove ammissioni 90% oppure spazio libero inferiore al budget prevedibile; riserva separata per DB. Ripristino automatico solo dopo margine stabile. Alert trend WAL, checkpoint busy, bytes per cache, outbox backlog, time-to-full.
## Test e chiusura
- Simulare ENOSPC, reader SQLite lungo, concorrenza 3 render e crash a metà GC su volume di test; nessuna eliminazione di file attivi, nessun job falsamente riuscito, backpressure typed e recovery.
- Eseguire dry-run retention e confronto prima/dopo; preservare job non terminali, risultati e delivery pendenti; quick_check/integrity_check ok; verificare restore in ambiente isolato.
- Monitorare 72 ore e almeno una wave: niente nuovi errori ENOSPC, spazio sempre sopra riserva, WAL non crescente indefinitamente, report per mount. Non chiudere per il solo checkpoint una tantum.
## Rollback
Disabilitare solo nuovo gate in emergenza autorizzata; mai ripristinare DB mentre writer attivi. Restore solo backup consistente dopo stop e verifica delle operazioni successive. Dipendenza: precede tutti i benchmark.

## Tracciamento
https://github.com/Marcuss-ops/PipelineGen/issues/136

## Evidenza live verificata — 2026-12-18 (letture read-only + dry-run)

Host `YOutube`, servizio `pipelinegen` attivo (`/health` ok, git_commit `b1ffe9981`, `git_dirty=false`).

**Filesystem e mount**
- `df -hT /`: ext4 319G, **243G usati, 63G liberi, 80%** (tmpfs `/tmp` 8.0G, 1.1G usati, 7.0G liberi).
- `df -i /`: inode 1,866,878 / 21,184,512 (**9%**).
- `journalctl --disk-usage`: **248.0 MB**.
- `du -x --max-depth=2 data`: **28G** totali — `data/media/clips` 9.8G, `data/cas/sha256` 8.3G, `data/final-job-fragments/sources` 1.4G, `data/stock/workspaces` 1.7G, `data/jobs` 2.3G. Repo 37G (inclusi `.venv` 2.5G, `.venv-whisper` 2.8G, `bin` 844M).
- File cancellati ancora aperti (`lsof +L1`): nessun DB/asset di produzione; solo memfd di pipewire e file temporanei SQLite di test in `/tmp`.

**SQLite (dimensioni e integrità)**
- `data/jobs/jobs.db.sqlite` 2,368,245,760 B, WAL **3.4 MB**;
  `data/media/media.db.sqlite` 933,646,336 B, WAL **5.5 MB**;
  `data/observability/api_requests.db.sqlite` 464,965,632 B, WAL **1.1 MB**;
  `data/cache/cache.db.sqlite` 4.8 MB, WAL 4.9 MB.
- `PRAGMA quick_check(1)` (read-only): **ok** su tutti e tre i DB (13.2s / 4.2s / 1.2s).
- Il WAL jobs del report (2,38 GB) **non è presente** oggi (3.4 MB); resta il DB principale da 2.3 GB.

**Retention: dry-run e run schedulato reale**
- `./bin/admin db-retention --dry-run` (cutoff telemetria 2026-12-11, storico 2026-11-18):
  5,215 righe eleggibili — `job_registry_metrics` 62, `resource_observations` 4,723, `api_requests` media 430; **0** su storico jobs (`job_events`/`job_payloads`/`job_results`/`job_registry_events`) e su osservabilità. `checkpoint_busy=false`, `vacuumed=false`, `bytes_reclaimed=0` (dry-run), 1.4 s totali.
- `pipelinegen-retention.timer` (giornaliero 03:30) → run reale di oggi 03:31→03:37 (`journalctl -u pipelinegen-retention.service`):
  14,559 righe cancellate (jobs 5, media observations 29, media `api_requests` 14,525);
  `vacuumed=true` su jobs (200 s, `bytes_reclaimed=-32,768`) e media (140 s, **3,911,680 B**); osservabilità senza VACUUM; `checkpoint_busy=false`; `wal_bytes=0` dopo il run; totale reclamato **3,854,336 B**.
  Nota: il VACUUM di `jobs.db` non recupera spazio (DB quasi tutto live entro i 30 giorni); la crescita di quel file va affrontata con retention storica/archiviazione, non con VACUUM.
- Cron ops `/home/pierone/retention_ops_jobs.sh --apply` (04:15): run 06:34 con `kept_recent=10 kept_young=122`, 0 file rimossi, disco riportato da 98% (8.8G liberi) a **81% (61G liberi)** dopo la pulizia precedente.
- `internal/platform/sqlite/assets/imagesregistry/maintenance_repository.go` rigetta `PRAGMA incremental_vacuum` quando `auto_vacuum != INCREMENTAL` (`ErrIncrementalVacuumUnsupported`), con test dedicato.

**Admission gate e configurazione deployata**
- `internal/app/wiring/disk_admission_adapter.go` implementa `scriptjobs.DiskAdmissionGate`; wired in `internal/app/wiring/wire_script_usecases.go:199` quando `cfg.Jobs.DiskAdmissionEnabled`.
- Config attiva (nessun override `VELOX_RETENTION_*`/`VELOX_DISK_ADMISSION_*` negli env dei servizi, `config.yaml` imposta solo `maintenance_interval=24h`, `backup_interval=6h`): default `retention_days=30`, `retention_interval=12h`, `disk_admission_enabled=true`, warning 80%, **stop 90%**, hysteresis 5%, reserve 512 MB, TTL 1800 s, stima 1024 MB/job.
- A disco 80% il gate è in zona **warning**, lo stop non è scattato.

**Test verdi eseguiti**
- `go test ./internal/platform/diskbudget/...` — soglie 80/90, isteresi, prenotazioni concorrenti atomiche, TTL lease, inode e fail-closed su statfs, release idempotente.
- `go test ./internal/platform/sqlite` (subset retention) — dry-run non cancella, VACUUM, tripla checkpoint pinned, solo payload terminali, tabelle mancanti, identificatori invalidi.
- `go test ./internal/capabilities/assets/maintenance/...` — retention ops/piani e guardia VACUUM.

**Residui (ticket non chiudibile oggi)**
- Finestra di monitoraggio **72 ore** (e una wave) senza ENOSPC e con WAL non crescente: servono più giorni di evidenza, oggi c'è solo lo snapshot 18/12.
- Simulazione ENOSPC e reader SQLite lungo su volume di test: nessun test nel repo (`grep ENOSPC` su `*_test.go` = 0); resta da aggiungere (es. tmpfs montato in test o FS iniettato).
- `PRAGMA wal_checkpoint(TRUNCATE)` offline e test di restore in ambiente isolato: non eseguiti (richiedono drain/stop concordato).
