# 09 — [P2] Retention non ancora eseguita col nuovo binario, DB 2,49 GB + 741 MB, bug latente `incremental_vacuum`

**Data:** 2026-12-16
**Stato:** CHIUSO (20:12Z) — fix `IncrementalVacuum` + test (commit `9dddca580`), cleanup live col nuovo binario `9dddca580` (job `job_1797451592359152214_2fbc1942`), secondo fix skip-doppio-VACUUM in `run_cleanup.go` + test (commit `1dd0103ac`, `477ae0f62`), deploy `cc03093a3`.
**Area:** `internal/platform/sqlite/retention_plans.go`, `retention.go`, `cmd/admin/internal/database/db_retention.go`, `internal/platform/sqlite/assets/imagesregistry/maintenance_repository.go:58`, scheduler manutenzione 24h/6h

## Evidenza (19:40Z)

- Cleanup del 18:51–18:52 girato col binario **vecchio** (`aa53b6ab46c9`, avviato 18:48:57): la retention nuova (7 g registri, 14 g steps/results, 5 g `run_observability`, 3 g snapshots) **non è stata applicata**. Il binario nuovo `164648f30` è attivo dalle 19:00; il prossimo giro automatico è a ~24 h.
- Dimensioni file:
  - `data/jobs/jobs.db.sqlite` **2.486.837.248 B (2,49 GB)**: `job_registry_events` **1301 MB**, `job_results` 503 MB, `job_steps` 277 MB, `job_events` 170 MB, `job_payloads` 28 MB.
  - `data/observability/api_requests.db.sqlite` **740.696.064 B**: `run_observability` 422 MB (26.102 righe), `run_report_snapshots` 158 MB, `run_operation_observations` 27 MB, `run_stage_observations` 16 MB. `api_requests` ha 0 righe ma il file non si è rimpicciolito.
  - `data/media/media.db.sqlite` 792 MB (fuori retention job).
- `job_registry_events`: 29.299 righe `JOB_CLAIMED` (1.087 MB) e **18.149 righe più vecchie del cutoff 7 g (~97 MB)**; `PRAGMA auto_vacuum=0`, `freelist_count=0`.
- Bug latente: `IncrementalVacuum` fa `PRAGMA incremental_vacuum(n)` e ritorna `nil` anche con `auto_vacuum=0` (no-op): il chiamante non riceve errore e il fallback `FullVacuum` non parte mai.

## Soluzione passo-passo

### Passo 1 — Backup concettuale e spazio disco
```bash
cd refactored
df -h . ; df -i .
du -sh data/jobs data/observability data/media
mkdir -p data/backups
# backup logico online (sicuro con servizio attivo; richiede ~3 GB liberi)
sqlite3 data/jobs/jobs.db.sqlite ".backup data/backups/jobs-pre-retention-$(date -u +%Y%m%dT%H%M).sqlite"
sqlite3 data/observability/api_requests.db.sqlite ".backup data/backups/obs-pre-retention-$(date -u +%Y%m%dT%H%M).sqlite"
```
VACUUM su `jobs.db` richiede fino a ~2× lo spazio del DB: se il disco non ha margine, esegui prima `--no-vacuum` e poi `VACUUM` in una finestra con più spazio, oppure esegui dopo aver liberato spazio (log/artefatti vecchi).

### Passo 2 — Dry-run col binario nuovo
Il `bin/admin` presente è vecchio e da albero sporco (`32858a9f3c6b`): ricostruiscilo.
```bash
go build -o bin/admin ./cmd/admin
./bin/admin db-retention --data-dir ./data --dry-run
```
Leggi il JSON: `databases[].tables[]` con righe da cancellare per tabella e `bytes_reclaimed` stimati. I cutoff di default vengono da `config.yaml` (`jobs.retention_days`, `storage.observability_max_age_days`) più i valori fissi del piano.

### Passo 3 — Esecuzione (a coda job vuota, servizio attivo)
```bash
sqlite3 -readonly data/jobs/jobs.db.sqlite \
  "select id,status from jobs where status in ('QUEUED','RUNNING','RETRY_WAIT');"
./bin/admin db-retention --data-dir ./data
```
`ApplyRetentionPlan` esegue VACUUM se `deletedTotal > 0`. Non usare `--no-vacuum` per la chiusura del ticket. Il comando può durare minuti su 2,5 GB: lancialo in background/`tee` su log e attendi la fine. Non avviare `script.generate` nella finestra (SQLite lock durante VACUUM).

### Passo 4 — Verifica
```bash
sqlite3 -readonly data/jobs/jobs.db.sqlite "pragma quick_check; pragma freelist_count; pragma page_count;"
sqlite3 -readonly data/jobs/jobs.db.sqlite \
  "select count(*) from job_registry_events where created_at < datetime('now','-7 days');"
sqlite3 -readonly data/observability/api_requests.db.sqlite "pragma quick_check; pragma freelist_count;"
ls -l data/jobs/jobs.db.sqlite data/observability/api_requests.db.sqlite
```
Atteso: `quick_check = ok`; 0 righe oltre cutoff; file ridotti; `freelist_count` 0; nessun errore API durante la finestra.

### Passo 5 — Fix del bug latente `IncrementalVacuum`
1. In `internal/platform/sqlite/assets/imagesregistry/maintenance_repository.go:58`:
   - leggi `PRAGMA auto_vacuum`; se il valore != 2 (`INCREMENTAL`), ritorna un errore sentinella esportato (es. `ErrIncrementalVacuumUnsupported`) prima di eseguire il pragma;
   - in alternativa cambia la firma a `(bool, error)`.
2. Nei chiamanti che fanno fallback a `FullVacuum` (cerca `IncrementalVacuum(` in `internal/`): tratta l'errore sentinella come "servono `FullVacuum`/`WALCheckpoint(TRUNCATE)`", non come successo.
3. Test unitario: DB con `auto_vacuum=0` → `IncrementalVacuum` ritorna errore sentinella; il chiamante esegue `FullVacuum` (o segnala esplicitamente); DB con `auto_vacuum=2` → nessun errore.
4. `go test ./internal/platform/sqlite/... ./internal/capabilities/assets/maintenance/... -run 'Vacuum|Retention' -count=1` e build/release standard.

## Rollback

Ripristina i backup `.backup` solo se necessario e solo a servizio fermo:
```bash
sudo systemctl stop pipelinegen
cp data/backups/jobs-pre-retention-*.sqlite data/jobs/jobs.db.sqlite
cp data/backups/obs-pre-retention-*.sqlite data/observability/api_requests.db.sqlite
sudo systemctl start pipelinegen && curl -fsS http://127.0.0.1:8000/ready -o /dev/null && echo ready
```

## Criteri di chiusura

- [x] Dry-run e run reale col binario `164648f30` o successivo allegati (esito 20:12Z).
- [x] `jobs.db` e `api_requests.db` ridotti, `quick_check ok`, 0 righe oltre cutoff, `freelist_count=0` (esito 20:12Z; ricontrollo 20:20Z: `quick_check=ok`, 0 righe oltre cutoff su entrambi, jobs `freelist_count=0`, obs 90 pagine libere per scritture attive).
- [x] Bug `IncrementalVacuum` corretto con test che dimostra il fallback.
- [ ] Prossimo giro scheduler verificato (prossima esecuzione automatica a 24h; il timeout 2 min è stato alzato a 30 min, ticket 14).

## Esito 20:12Z

- Dry-run admin nuovo (`bin/admin` compilato dal commit `9dddca580`): 23.699 righe da cancellare col piano admin (history 30 g default); il piano canonico `system.cleanup` usa 7 g per `job_registry_events`/`job_events` e 5/3 g per l'osservabilità.
- Job live `system.cleanup` `job_1797451592359152214_2fbc1942` (20:06:32Z, binario `9dddca580` con fix `IncrementalVacuum`): `retention_db_0` jobs 9.094 righe, `retention_db_1` observability 46.237 righe, `retention_db_2` media 6.830 righe; `Vacuumed=true` su tutti e tre (e log `Full VACUUM completed` su db0 = fallback attivo).
- Dimensioni dopo: `jobs.db` 2.486.837.248 → 2.344.660.992 B (-142 MB); `api_requests.db` 740.696.064 → 541.896.704 B (-199 MB); `media.db` 792.834.048 → 787.263.488 B; WAL media 792 MB troncato a 0 con `PRAGMA wal_checkpoint(TRUNCATE)` (osservabilità idem, jobs WAL 540 KB).
- Verifica DB: `quick_check = ok`, `freelist_count = 0`, `job_registry_events` con 0 righe più vecchie di 7 g (66.064 rimaste, tutte recenti).
- Problema emerso durante il cleanup live: `ApplyRetentionPlan` aveva già fatto VACUUM, poi `runDBOptimize` ha rifatto `FullVacuum` e il contesto del job (120 s) è scaduto su db1/db2/db3, lasciando il WAL media da 792 MB. Corretto con skip del secondo VACUUM quando la retention ha già vacuumato (test `TestRunDBOptimizeSkipsSecondVacuumAfterRetention`, `TestRunDBOptimizeFallsBackToFullVacuum` verdi).
- Non rieseguito un secondo cleanup live con `cc03093a3`: il prossimo giro scheduler (24 h) o un cleanup manuale userà lo skip; i dati sono già coerenti.
- 20:22Z: alzato il timeout di `system.cleanup` da 2 a 30 min (`registry_media.go`) così il prossimo giro non taglia `VACUUM`/checkpoint a metà; test scheduling verdi, build `./cmd/server` ok (dettaglio ticket 14).
