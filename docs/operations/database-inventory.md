# Inventario database — aggiornato 2026-12-23

**Owner tecnico:** pierone.
**Owner backup/secondario:** da nominare formalmente; deve poter eseguire
`docs/operations/database-backup-restore.md` e `database-failover-runbook.md`.

## Istanze

| ID | Istanza | Ruolo | Engine | Locazione | Dimensione | Ultimo controllo | RPO | RTO |
|---|---|---|---|---|---|---:|---|---|
| PG-1 | `pipelinegen_media` | Primario media (PipelineGen) + coda render (RenderingGen) | PostgreSQL 18.6 + pgvector 0.8.6, container `pipelinegen-postgres` | `127.0.0.1:16432`, volume `pipelinegen-postgres-data` | ~2,4 GB | 2026-12-23 (audit) | ≤ 24 h (≤ 5 min con WAL archiving) | ≤ 4 h (~3 min misurati) |
| PG-TEST | `pipelinegen_media_test` | Test/CI isolati | PostgreSQL 18.6 + pgvector, container `pipelinegen-postgres-test` | `127.0.0.1:16433`, volume `pipelinegen-postgres-test-data` | ~50 MB | 2026-12-23 | n/d (ricreabile) | n/d |
| SQ-1 | `refactored/data/media/media.db.sqlite` | Piano primary SQLite (artifact/script/folders) | SQLite WAL | host | ~40 MB dopo move-telemetry | 2026-12-23 | 24 h | 1 h |
| SQ-2 | `refactored/data/jobs/jobs.db.sqlite` | Piano job/queue | SQLite WAL | host | 169 MB | 2026-12-23 | 24 h | 1 h |
| SQ-3 | `refactored/data/observability/api_requests.db.sqlite` | Piano osservabilità (api_requests, resource_observations, run_*) | SQLite WAL | host | ~262 MB | 2026-12-23 | 24 h | 1 h |
| SQ-4 | `refactored/data/cache/cache.db.sqlite` | Cache derivata (non backuppata) | SQLite WAL | host | 12 MB | 2026-12-23 | n/d (rebuild) | — |
| ST-1 | `ChrononTemplate/catalog/geographic_catalog.v1.sqlite` | Catalogo statico geografico | SQLite | repo | 82 MB | 2026-12-23 | versionato in git | — |

Staging/QA/analytics/ETL: nessuno. Repliche streaming: nessuna su host singolo
(motivazione in `database-failover-runbook.md`). WAL archiving: attivo su
`/var/backups/pipelinegen/postgres/archive`. I database zombie del workspace
(`VeloxEditing/data/`) sono stati archiviati/rimossi (ticket 13).

## Ruoli e accessi

| Ruolo | Attributi | Uso |
|---|---|---|
| `pipelinegen` | LOGIN, NOSUPERUSER, NOCREATEDB, NOCREATEROLE, NOREPLICATION; owner di `pipelinegen_media`; membro di `pg_read_all_settings`, `pg_read_all_stats` | Applicazione (DSN in `.env`) e migrazioni media |
| `pipelinegen_admin` | LOGIN, SUPERUSER | Manutenzione (`docker exec ... psql -U pipelinegen_admin`); password in `/etc/pipelinegen/postgres-admin.env` (root 0600) |
| `pipelinegen_root` | bootstrap superuser (solo volume migrato dal container di test) | Emergenza; password in `/etc/pipelinegen/postgres-admin.env`; non usato dai servizi |

`pg_hba.conf`: `local all all trust` (solo dentro il container), TCP solo
loopback/bridge Docker con `scram-sha-256`; nessuna riga `host all all all`.
La password applicativa ruotata il 2026-12-23 vive solo in `.env` e
`/etc/pipelinegen/retention.env` (mai in git, placeholder nei documenti).

## Dipendenze applicazione ↔ tabelle

| Applicazione | Tabelle scritte | Tabelle lette | Migrator/ledger |
|---|---|---|---|
| PipelineGen media | `media_assets`, `asset_*`, `media_embeddings`, `media_asset_*`, `clip_folders`, `localized_render_reuse`, `clip_render_*`, `outbox_events`, `registry_events`, `media_embedding_families`, `worker_heartbeats` | tutte le media | `migrations/postgres/` via `mediaops.RunMediaMigrations` (ledger `media_schema_migrations`) |
| RenderingGen queue | `render_jobs`, `render_attempts`, `render_events`, `render_telemetry`, `render_artifacts`, `processing_metrics`, `rendering_workers` | `render_*`, `processing_metrics` | `RenderingGen/queue/migrations/` (ledger `schema_migrations`) |
| PipelineGen jobs (SQLite) | `jobs`, `job_*`, `operations`, `outbox_events`, `preparation_*` | — | `migrations/sqlite_jobs/` |
| PipelineGen observability (SQLite) | `api_requests`, `resource_observations`, `run_*`, `job_attempts`, `replay_bundles` | — | `migrations/sqlite/` (baseline + 301–314) |
| PipelineGen cache (SQLite) | `*_cache*`, `render_attempt_analytics` | — | `migrations/sqlite/` |

`worker_id` in `outbox_events`, `render_attempts`, `render_events` è **non
referenziale** (`''` = nessun worker; i worker sono effimeri): non è una FK.

## Backup e retention

| Oggetto | Finestra | Meccanismo |
|---|---|---|
| Dump PostgreSQL + SQLite | 14 g locale; off-host se `VELOX_BACKUP_OFFHOST_DIR` | `pipelinegen-db-backup.timer` 02:15 UTC, `scripts/db-backup-all.sh` |
| Restore drill | mensile (giorno 1, 03:00 UTC) | `pipelinegen-db-backup-restore-check.timer`, `scripts/db-restore-check.sh` |
| `outbox_events` completed | 30 g | `mediaops.Sweep` ogni 6 h |
| `registry_events` | 30 g | `mediaops.Sweep` |
| `worker_heartbeats` | 7 g | `mediaops.Sweep` |
| `render_events` | 30 g | RenderingGen queue retention |
| `processing_metrics`, `render_telemetry` | 14 g | RenderingGen queue retention |
| SQLite jobs/observability/media | vedi `internal/platform/sqlite/retention_plans.go` | `pipelinegen-retention.timer` 03:30 UTC |

Dettagli: `database-backup-restore.md`.

## Versioni e supporto

| Componente | Versione live (2026-12-23) | Supporto fino a |
|---|---|---|
| PostgreSQL | 18.6 | ~2030 (major 18) |
| pgvector | 0.8.6 | seguire release |
| pg_stat_statements / pgstattuple | installate | — |
| Immagine container | `pgvector/pgvector:pg18@sha256:2ba9ca5f…` (pinnata) | — |
| Ubuntu host | 22.04.5 | 2027-04 (pianificare 24.04 entro Q3 2026) |
| pgx | v5.10.0 | — |
| mattn/go-sqlite3 | v1.14.17 | — |

## Manutenzione schedulata

| Timer/job | Orario (UTC) | Cosa fa |
|---|---|---|
| `pipelinegen-db-backup.timer` | 02:15 | backup SQLite + PostgreSQL + quality gate |
| `objectstore-cleanup.timer` | 03:00 | pulizia object store |
| `drive_inventory` (cron) | 03:15 | inventario Drive |
| `pipelinegen-retention.timer` | 03:30 | retention SQLite + checkpoint |
| `retention_ops_jobs.sh` (cron) | 04:15 | retention ops/jobs |
| `pipelinegen-gc.timer` | 04:30 | GC file |
| `pipelinegen-scratch-gc.timer` | ogni 6 h | GC scratch |
| `pipelinegen-db-backup-restore-check.timer` | giorno 1, 03:00 | restore drill |

## Note sui modelli dati

- Schema media: `migrations/postgres/001`–`031` (ledger `media_schema_migrations`).
  La 026 (fase contract timestamp, applicata il 2026-12-23) ha rimosso le colonne
  TEXT legacy e convertito a TIMESTAMPTZ le altre colonne temporali; restano TEXT
  solo `media_assets.start_time`/`end_time` (stringhe finestra YouTube). La 030 ha
  convertito i 4 flag `smallint 0/1` in `boolean` nativi.
- Schema SQLite: baseline 000 + 301–314 (la 314 rimuove la telemetria dal piano
  media).
- Schema render: `RenderingGen/queue/migrations/001–036`.
- Nessuna stored procedure oltre ai trigger documentati (`media_embeddings`
  family validation; il trigger temporaneo `media_assets_sync_ts` è stato rimosso
  dalla migrazione 026).

## Documenti collegati

`database-backup-restore.md`, `database-tuning.md`, `database-access-policy.md`,
`database-failover-runbook.md`, `database-failover-log.md`, `database-restore-log.md`.
