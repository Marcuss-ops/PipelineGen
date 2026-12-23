# Audit completo dei database — 2026-12-23

**Host:** `YOutube` (Ubuntu 22.04.5 LTS) · **Repo attivo:** `refactored/` · **Servizi:** `pipelinegen.service` (native, :8000), `renderinggen-queue`/`renderinggen-worker`, container Docker `pipelinegen-postgres-test`, `docker-objectstore`, `searxng`, `bgutil-provider`.
**Metodo:** ispezione live read-only di PostgreSQL e dei file SQLite, systemd/timer/cron, codice Go/Rust. Nessun comando distruttivo, nessun segreto stampato.
**Ticket:** [00-INDEX.md](00-INDEX.md)

---

## 1. Inventario e perimetro

### 1.1 Istanze trovate

| # | Istanza | Ruolo | Engine / versione | Dove | Dimensione | Responsabile | Ultimo controllo documentato |
|---|---|---|---|---|---|---|---|
| 1 | `pipelinegen_media` | **Primario** dominio media (PipelineGen) + piano render/queue (RenderingGen) | PostgreSQL 18.6 + pgvector 0.8.6 | container `pipelinegen-postgres-test`, bind `0.0.0.0:16432`, volume `postgres-test-data` | **2.394 MB**, 27 tabelle | PipelineGen media + RenderingGen queue (due migratori distinti sullo stesso DB) | **2026-12-23** (questo audit). Nessun controllo precedente documentato |
| 2 | `refactored/data/media/media.db.sqlite` | Piano SQLite "primary" (artifact/script/folder/telemetria) | SQLite (mattn v1.14.17), WAL | host | **536 MB** + WAL **523 MB** | PipelineGen | 2026-12-23 |
| 3 | `refactored/data/jobs/jobs.db.sqlite` | Piano job/queue | SQLite WAL | host | **169 MB** + WAL 4,8 MB | PipelineGen | 2026-12-23 |
| 4 | `refactored/data/observability/api_requests.db.sqlite` | Piano osservabilità (run_*, api_requests) | SQLite WAL | host | **262 MB** + WAL 5,0 MB | PipelineGen | 2026-12-23 |
| 5 | `refactored/data/cache/cache.db.sqlite` | Cache derivata (ricostruibile) | SQLite WAL | host | **12 MB** + WAL 11 MB | PipelineGen | 2026-12-23 |
| 6 | `refactored/data/jobs/backups/jobs-20261221-*.db.sqlite` | Backup manuali | SQLite | host | **167 MB** (2 file) | nessuno | 2026-12-21 (creazione) |
| 7 | PostgreSQL backup / replica / ETL / staging | **NON ESISTONO** | — | — | — | — | — |
| 8 | `VeloxEditing/data/*` (root workspace) | **Istanze zombie** (shell vuote) | SQLite | `/home/pierone/.../VeloxEditing/data` | 1,6 GB di directory (DB ~0 righe) | nessuno | non tracciato |
| 9 | `refactored/cmd/admin/internal/audit/data/*/*.sqlite` | Fixture vuote di audit | SQLite | repo | 4 × 4 KB | nessuno | non tracciato |
| 10 | file 0 byte in `refactored/data/` | Residui (`*.db`, `*.sqlite`, `pipelinegen.db`, `jobs.db`, …) | — | repo | 0 B (8 file) | nessuno | non tracciato |
| 11 | `ChrononTemplate/catalog/geographic_catalog.v1.sqlite` | Catalogo statico geografico (non transazionale) | SQLite | repo | 82 MB | Chronon | non transazionale |

**Non esistono** istanze separate di staging/QA/analytics/ETL. Il nome del container di produzione (`pipelinegen-postgres-test`) e l'uso del compose `docker-compose.test-postgres.yml` per il DB produzione creano confusione: è di fatto il primario (ticket 04/15).

### 1.2 Dati sensibili fuori posto

- **`api_requests` scritto nel DB media SQLite, non nell'observability DB.** `internal/app/wiring/wire_services_orchestration.go:116` costruisce `logsink.NewSQLiteRequestLogSink(root.DB.DB, log)`: `root.DB` è il piano primary/media. In `media.db.sqlite` ci sono **86.079 righe** (8,6 MB) di richieste HTTP con `client_ip`, `user_agent`, `user_id`, `path`. La tabella gemella in `observability/api_requests.db.sqlite` ha **0 righe**. → ticket 03.
- **`resource_observations` (telemetria risorse) scritta nel DB media.** `internal/app/wiring/lifecycle.go:108`: `out.Telemetry.PerformanceDB = deps.root.DB.DB`. In `media.db.sqlite` ci sono **830.428 righe** (≈510 MB con indici) dal 2026-12-18; in `observability` la tabella omonima è vuota. → ticket 03.
- **Credenziali/DSN**: `PIPELINEGEN_MEDIA_POSTGRES_DSN` in `.env` (presente, non stampato qui). Il container usa l'utente `pipelinegen` che è **superuser** PostgreSQL e la porta è pubblicata su `0.0.0.0:16432`. → ticket 04.

### 1.3 Database "zombie" / crescite anomale

| Oggetto | Evidenza | Classificazione |
|---|---|---|
| `pipelinegen_media.processing_metrics` | **1.546.940 righe**, heap 415 MB, indici 761 MB (**1,18 GB = 49% del DB**), nessuna retention, 0 scan statistici (tabella scritta da RenderingGen queue) | crescita non governata → ticket 05 |
| `pipelinegen_media.render_telemetry` | 13.217 righe, 115 MB, nessuna retention | crescita non governata → ticket 05 |
| `pipelinegen_media.registry_events` | 62.148 righe, 35 MB, `n_tup_del = 0` | crescita non governata → ticket 05 |
| `pipelinegen_media.outbox_events` | 57.772 righe, 101 MB; solo `completed` viene potato (30 g); 2.817 dead-letter | retention parziale → ticket 05 |
| `media.db.sqlite.resource_observations` + `api_requests` | 830k + 86k righe, ≈535 MB dei 536 MB del file | tabelle fuori piano → ticket 03 |
| `VeloxEditing/data/*` (root) | 4 file SQLite, tabelle principali con 0 righe (solo `schema_migrations`/`control_plane_meta`), non referenziati da systemd/cron | da archiviare → ticket 13 |
| Tabelle PG vuote e mai lette | `clip_render_cache`, `clip_render_chunk_cache`, `asset_renditions`, `media_asset_features`, `media_embedding_families` (0 righe, `idx_scan=0`; alcune hanno writer nel codice) | da confermare, ticket 05/14 |
| `media.db.sqlite-wal` | **523 MB** (1,02 GB prima del checkpoint notturno) | ticket 08 |

---

## 4. Schema, qualità e integrità dei dati

### 4.1 Vincoli mancanti o rotti

- **Orfani:** 0 su tutte le relazioni verificate (PG: `media_asset_sources`, `asset_text_tracks`, `asset_text_track_segments`, `asset_versions`, `asset_processing`, `asset_locations`, `outbox`; SQLite: `PRAGMA foreign_key_check` vuoto su tutti e 4 i DB). Quindi i dati sono coerenti **oggi**, ma le protezioni mancano.
- **Foreign key mancanti in PostgreSQL** (colonne che puntano a un asset/track/worker senza vincolo):
  `asset_renditions.asset_id`, `asset_text_tracks.asset_id`, `asset_text_tracks.source_track_id`, `clip_render_cache.asset_id`, `clip_render_chunk_cache.asset_id`, `media_asset_sources.asset_id`, `outbox_events.worker_id`, `registry_events.asset_id`, `render_attempts.worker_id`, `render_events.worker_id`. → ticket 06.
- **Enumerazioni senza CHECK:** `media_assets.lifecycle_state`, `index_state`, `rights_status`, `review_status`, `asset_state`; `asset_text_tracks.status`; `outbox_events.status` (solo il codice le governa). Booleani modellati come `smallint` + `CHECK (0,1)` (`is_primary`, `is_original`, `is_current`). → ticket 11.
- **FK enforcement SQLite:** il PRAGMA a riposo del file è 0 (è per-connessione) ma l'app lo attiva via DSN (`foreign_keys=on` in `internal/platform/sqlite/pragmas.go`). Verificato: nessuna violazione.

### 4.2 Duplicati e NULL anomali

- `media_assets` (56.049 righe): `content_sha256` mancante **11.311 (20,2%)**, `duration_ms` null/0 **24.058 (42,9%)**, `local_path` vuoto **26.536 (47,3%)**, `created_at_ts` NULL **762**, `lifecycle_state` vuoto **0**.
- `media_embeddings` (54.517 righe): chiave `(asset_id, embedding_type, model_id)` **unica** (0 duplicati); tutte `embedding_type='text'`, modello `intfloat/multilingual-e5-base`. L'indice HNSW visual è vuoto (0 righe visual).
- **Colonne legacy duplicate in `media_assets`** (deriva, doppia scrittura): `embedding_json` valorizzato su **55.648** righe, `transcript_embedding` **55.578**, `visual_embedding` **55.573**, `audio_embedding` **56.052** — tutti duplicano `media_embeddings` e gonfiano l'heap a 144 MB. `thumb_url` è ancora presente (tutti vuoti) perché la migrazione di contratto 013 non è mai stata applicata. → ticket 07.
- **Timestamp doppi** `created_at` TEXT e `created_at_ts` TIMESTAMPTZ: su `media_assets` 762 righe hanno solo il TEXT e 142 hanno valori discordanti. 35 colonne temporali in `text` in 16 tabelle. → ticket 07.
- **SQLite:** `PRAGMA integrity_check = ok` su tutti e 4 i DB; freelist 0–0,2%.

### 4.3 Deriva dello schema (schema drift)

- **Collisione ledger migrazioni (P0):** `pipelinegen_media.schema_migrations` è `(version TEXT PK, applied_at)` di RenderingGen (35 righe `001_render_jobs.sql … 035_…`). Il runner media `RunMediaMigrations` (`internal/platform/postgres/mediaops/migrate.go`) si aspetta `version BIGINT, migration_id, filename, checksum_sha256, duration_ms, app_git_sha`; `014_media_schema_migrations.sql` usa `CREATE TABLE IF NOT EXISTS` → è un no-op. Conseguenza: **nessuna migrazione media è tracciata**; `thumb_url` non è stata droppata; `RunMediaMigrations` fallirebbe su `SELECT checksum_sha256`. Inoltre **non è chiamato al boot** (`internal/app/modules/media/database.go` esegue solo il DDL di `clip_folders`). → ticket 02.
- **`clip_folders`:** SQLite 1.613 righe (ultimo update 2026-12-20 15:45) vs PostgreSQL 3.220 righe (ultimo update 2026-12-20 15:43). Stessa data, conteggi diversi: proiezione non allineata, nessun verifier. → ticket 12.
- **Migrazioni SQLite:** ledger presente e coerente con il baseline (`000_baseline_268*` + 301–313); `foreign_key_check` pulito.
- **Versioni:** Postgres 18.6 (supportato), pgvector 0.8.6, pgx v5.10.0, sqlite3 v1.14.17, Ubuntu 22.04.5. Image `pgvector/pgvector:pg18` non pinnata per digest. → ticket 10.

### 4.4 Validazione lato dati e freschezza

- Le regole di business (stati lifecycle, diritti, eleggibilità) sono presidiate solo dal codice Go; nel DB mancano CHECK/trigger sui campi critici. → ticket 11.
- Freschezza flussi: `outbox_events` più vecchio pending 0,0 h (ok); ultimo evento `outbox`/`registry_events`/`media_assets` 2026-12-23 10:28 UTC; `render_jobs` 08:50; `processing_metrics` 08:51. Nessun flusso silente fermo rilevato, ma non esiste un monitor/check automatico di freschezza → ticket 11/15.
- `outbox_events`: 43 pending, 9 processing, 2.817 dead-letter (retention volontaria per revisione).

---

## 5. Prestazioni, query e configurazione

- **Slow-query observability:** `pg_stat_statements` è disponibile ma **non installato** (`shared_preload_libraries` vuoto); `log_min_duration_statement = -1`; `statement_timeout = 0`; `idle_in_transaction_session_timeout = 0`. Nessun modo oggettivo di attribuire query lente o connessioni (nessun `application_name`). → ticket 09.
- **Configurazione:** `shared_buffers = 128 MB` (16.384 × 8 kB) su DB da 2,4 GB; `work_mem = 4 MB`; `maintenance_work_mem = 64 MB`; `random_page_cost = 4` (SSD); `max_connections = 100`; `max_wal_size = 1 GB`; `autovacuum = on`. `autovacuum_vacuum_scale_factor=0.02` configurato sulle tabelle calde. Dead tuple: `media_assets` 1.165 (2,0%), `outbox_events` 802; nessuna tabella critica sopra soglia. → ticket 09.
- **Connessioni:** 9–12 connessioni `idle` da `172.18.0.1` (host) con età fino a ~32 min, nonostante `conn_max_lifetime_seconds: 300`. `media_postgresql.max_open_connections: 10`, `max_idle_connections: 5`. Nessun `application_name`, quindi non si distingue server da worker/admin. → ticket 09.
- **Lock/deadlock:** nessun lock non concesso al momento dell'audit; `deadlocks = 0` da `pg_stat_database`. Un deadlock storico da bootstrap DDL è già mitigato dall'advisory lock (`internal/app/modules/media/database_bootstrap.go`).
- **Indici:** 48 indici con `idx_scan = 0` per **82 MB**; duplicati/ridondanti evidenti:
  - `asset_text_track_segments_track_id_sequence_no_key` (unique) ≡ `idx_asset_text_track_segments_track` (stessa colonna, stesso ordine);
  - `asset_locations_asset_id_location_kind_key (asset_id, location_kind)` rende ridondante `idx_asset_locations_asset (asset_id)` (e parzialmente `idx_asset_locations_primary`);
  - `idx_media_assets_created_at_ts` (btree, 1,9 MB) e `idx_media_assets_created_at_ts_brin` (24 kB) entrambi a 0 scan;
  - `processing_metrics` ha 3 indici per 761 MB, di cui `processing_metrics_pkey` (33 MB) mai usato.
  → ticket 14.
- **Storage:** disco root 319 GB, 196 GB usati (64%) al momento audit, 240 GB (79%) nel log retention 04:15 → crescita da tenere sotto controllo. `data/` = 21 GB (in gran parte media clip). DB SQLite + WAL = ~1,5 GB. → ticket 08/13.

---

## 6. Alta disponibilità, versioni e manutenzione

- **Replica / failover:** `pg_stat_replication = 0`, `pg_replication_slots = 0`. Unico container con `restart: unless-stopped`. Nessun test di failover documentato, nessun RTO/RPO definito. `wal_level = replica` ma nessuna archiviazione WAL. → ticket 10.
- **Backup:** **nessun backup automatico di PostgreSQL** in cron/systemd/timer (nessun `pg_dump`/`pg_basebackup`/`pgBackRest`); `admin db backup` e `DatabaseSet.BackupSet` coprono solo SQLite e non sono schedulati. Esistono solo due copie manuali del jobs DB (2026-12-21) senza retention. → ticket 01.
- **Job schedulati:** timer attivi `pipelinegen-retention` (03:33), `pipelinegen-gc` (04:30), `pipelinegen-scratch-gc` (ogni 6 h), `objectstore-cleanup` (03:00); ultimi run `Deactivated successfully`, nessuna unit failed. Cron utente: `drive_inventory` 03:15 e `retention_ops_jobs.sh` 04:15, log OK. Nota: la retention SQLite ha girato con `vacuumed:false` (0 righe da potare) e ha troncato un WAL pre-checkpoint di **1,02 GB** per media. → ticket 01/05/08.
- **Versioni/EOL:** PostgreSQL 18.6 e pgvector 0.8.6 sono supportati; Ubuntu 22.04.5 supportato (fino al 2027). Rischio: tag immagine mobile `pgvector/pgvector:pg18` non pinnata, container/volume denominati `*-test*` per il primario, `ChrononTemplate/catalog` non versionato nel piano DB. → ticket 10/13/15.
- **Documentazione:** esistono `docs/operations/db-offline-vacuum-and-growth.md`, ticket storici e `ARCHITECTURE.md`, ma manca un **inventario DB unico** con responsabile, ultimo controllo, RPO/RTO, policy di backup/accesso e dipendenze applicative↔tabelle. → ticket 15.

---

## Mappa problema → ticket

| Area | Problema | Ticket |
|---|---|---|
| 1 / 6 | Nessun backup schedulato PG/SQLite | 01 |
| 4 | Ledger migrazioni media in collisione, 013 non applicata | 02 |
| 1 / 4 | Telemetria + request log PII nel DB media | 03 |
| 1 / 5 / 6 | PG su 0.0.0.0, ruolo superuser, naming test | 04 |
| 4 / 5 | Nessuna retention PG (processing_metrics 1,18 GB) | 05 |
| 4 | FK mancanti | 06 |
| 4 | Timestamp doppi + embedding legacy duplicati | 07 |
| 5 | WAL SQLite 523 MB, VACUUM/checkpoint | 08 |
| 5 | pg_stat_statements/tuning/pool | 09 |
| 6 | Nessuna replica/failover, image non pinnata | 10 |
| 4 | Qualità dati, CHECK, freschezza | 11 |
| 4 | Deriva clip_folders SQLite↔PG | 12 |
| 1 | Istanze zombie e file morti | 13 |
| 5 | Indici inutilizzati/duplicati | 14 |
| 6 | Inventario/ownership documentati | 15 |
