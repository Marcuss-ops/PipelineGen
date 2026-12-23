# 15 · P2 · Inventario database, ownership e ultimo controllo non documentati

**Stato:** CHIUSO · 2026-12-23
**Area:** `docs/operations/`, `refactored/docs/`
**Evidenza:**
- Esistono documenti parziali (`docs/operations/AUDIT-BASELINE-2026-11-11.md`, `docs/operations/db-offline-vacuum-and-growth.md`, `ARCHITECTURE.md`, ticket storici) ma **non** un inventario unico con: elenco istanze, responsabile, data ultimo controllo, RPO/RTO, policy di backup/accesso, dipendenze applicazione↔tabelle.
- Il database di produzione si chiama `pipelinegen-postgres-test` in `docker-compose.test-postgres.yml`, con volume `postgres-test-data`: nome e documentazione inducono a errori (ticket 04).
- `media_postgresql` non è presente in `refactored/config.yaml` (solo env `PIPELINEGEN_MEDIA_POSTGRES_ENABLED/DSN`); `config.production.example.yaml` lo documenta ma senza indicare owner/backup.
- Nessuna data di "ultimo controllo" per i piani SQLite né per PostgreSQL prima di questo audit (2026-12-23).

**Impatto:** conoscenza concentrata su una persona; difficile capire chi possiede cosa, dove sono i backup, chi può accedere, quali tabelle dipendono da quali applicazioni; rischio di interventi sul DB sbagliato (vedi root `data/` del ticket 13).

---

## Soluzione completa, file per file

### 1. Nuovo documento `docs/operations/database-inventory.md`

Creare il file con questo contenuto (aggiornare i valori quando cambiano):

```markdown
# Inventario database — aggiornato 2026-12-23

## Istanze

| ID | Istanza | Ruolo | Engine/versione | Locazione | Dimensione | Owner tecnico | Owner backup | Ultimo controllo | RPO | RTO |
|---|---|---|---|---|---|---|---|---|---|---|
| PG-1 | `pipelinegen_media` | Primario media (PipelineGen) + render queue (RenderingGen) | PostgreSQL 18.6 + pgvector 0.8.6, container `pipelinegen-postgres` (ex `pipelinegen-postgres-test`) | `127.0.0.1:16432`, volume `pipelinegen-postgres-data` | 2.394 MB | PipelineGen media + RenderingGen queue | pierone | 2026-12-23 (audit) | 24 h (backup giornaliero; PITR se `archive_mode=on`) | 4 h |
| SQ-1 | `refactored/data/media/media.db.sqlite` | Piano primary SQLite (artifact/script/folders) | SQLite WAL | host, `refactored/data/media/` | ~40 MB dopo ticket 03 | PipelineGen | pierone | 2026-12-23 | 24 h | 1 h |
| SQ-2 | `refactored/data/jobs/jobs.db.sqlite` | Piano job/queue | SQLite WAL | host | 169 MB | PipelineGen | pierone | 2026-12-23 | 24 h | 1 h |
| SQ-3 | `refactored/data/observability/api_requests.db.sqlite` | Piano osservabilità | SQLite WAL | host | 262 MB | PipelineGen | pierone | 2026-12-23 | 24 h | 1 h |
| SQ-4 | `refactored/data/cache/cache.db.sqlite` | Cache derivata (non backuppata) | SQLite WAL | host | 12 MB | PipelineGen | — | 2026-12-23 | n/d (rebuild) | — |
| ST-1 | `ChrononTemplate/catalog/geographic_catalog.v1.sqlite` | Catalogo statico geografico | SQLite | repo | 82 MB | Chronon | — | 2026-12-23 | versionato in git | — |

Istanze di staging/QA/analytics/ETL: **nessuna**. Repliche: **nessuna** (vedi ticket 10).
Database zombie: rimossi con ticket 13.

## Backup e ripristino

- Timer: `pipelinegen-db-backup.timer` (02:15 UTC, ticket 01) → `/var/backups/pipelinegen/{sqlite,postgres}`.
- Copia off-host: object store locale + verifica integrità (`pg_restore --list`, `PRAGMA integrity_check`).
- Restore drill mensile: `pipelinegen-db-backup-restore-check.timer`; esito in `docs/operations/database-restore-log.md`.
- Retention: 14 giorni locale, 30 giorni off-host (configurabile).
- RPO/RTO: vedi tabella; il failover test è in `docs/operations/database-failover-log.md`.

## Accessi e privilegi

- Ruolo applicativo: `pipelinegen` (NOSUPERUSER, NOCREATEDB, NOCREATEROLE; owner dello schema per le migrazioni media).
- DSN: `PIPELINEGEN_MEDIA_POSTGRES_DSN` in `.env` (non committato) e `/etc/pipelinegen/retention.env`; nessuna password nei file di repo.
- `pg_hba.conf`: solo loopback/bridge Docker con scram-sha-256 (ticket 04).
- Accesso ai DB SQLite: solo utente `pierone`, file 0640; il servizio gira come `pierone`.

## Dipendenze applicazione ↔ tabelle

| Applicazione | Tabelle possedute/scritte | Tabelle lette | Migrator |
|---|---|---|---|
| PipelineGen media | `media_assets`, `asset_*`, `media_embeddings`, `media_asset_*`, `clip_folders`, `localized_render_reuse`, `clip_render_*`, `outbox_events`, `registry_events`, `media_embedding_families`, `processing_metrics` (solo autovacuum), `worker_heartbeats` | tutte le media | `migrations/postgres/` via `mediaops.RunMediaMigrations` (ledger `media_schema_migrations`) |
| RenderingGen queue | `render_jobs`, `render_attempts`, `render_events`, `render_telemetry`, `render_artifacts`, `processing_metrics`, `rendering_workers` | `render_*` | `RenderingGen/queue/migrations/` via `RenderingGen/queue/internal/migrate` (ledger `schema_migrations`) |
| PipelineGen jobs (SQLite) | `jobs`, `job_*`, `operations`, `outbox_events`, `preparation_*` | — | `migrations/sqlite_jobs/` |
| PipelineGen observability (SQLite) | `api_requests`, `resource_observations`, `run_*`, `job_attempts`, `replay_bundles` | — | `migrations/sqlite/` (baseline 268 + 301–313) |
| PipelineGen cache (SQLite) | `*_cache*`, `render_attempt_analytics` | — | `migrations/sqlite/` |

## Policy di retention

| Tabella/piano | Finestra | Meccanismo |
|---|---|---|
| `outbox_events` completed | 30 g | `mediaops.Sweep` ogni 6 h |
| `worker_heartbeats` | 7 g | `mediaops.Sweep` |
| `registry_events` | 30 g (ticket 05) | `mediaops.Sweep` |
| `render_events` | 30 g | RenderingGen queue retention |
| `processing_metrics`, `render_telemetry` | 14 g (ticket 05) | RenderingGen queue retention |
| SQLite jobs/observability/media | vedi `internal/platform/sqlite/retention_plans.go` | `pipelinegen-retention.timer` 03:32 UTC |

## Versioni e supporto

| Componente | Versione live | Ultima verifica | Supporto fino a |
|---|---|---|---|
| PostgreSQL | 18.6 | 2026-12-23 | 2030 (major 18) |
| pgvector | 0.8.6 | 2026-12-23 | seguire release |
| Ubuntu host | 22.04.5 | 2026-12-23 | 2027-04 |
| pgx | v5.10.0 | 2026-12-23 | — |
| sqlite3 (mattn) | v1.14.17 | 2026-12-23 | — |

Piano: minor upgrade PostgreSQL trimestrale; `ALTER EXTENSION vector UPDATE` a ogni bump immagine; upgrade host a 24.04 entro Q3 2026.

## Manutenzione schedulata

| Timer/job | Orario | Cosa fa |
|---|---|---|
| `pipelinegen-db-backup.timer` | 02:15 UTC | dump PG + snapshot SQLite (ticket 01) |
| `pipelinegen-retention.timer` | 03:32 UTC | retention SQLite + checkpoint |
| `objectstore-cleanup.timer` | 03:00 UTC | pulizia object store |
| `pipelinegen-gc.timer` | 04:30 UTC | GC file |
| `pipelinegen-scratch-gc.timer` | ogni 6 h | GC scratch |
| cron `drive_inventory` | 03:15 | inventario Drive |
| cron `retention_ops_jobs.sh` | 04:15 | retention ops/jobs |

## Modelli dati e stored procedure

- Schema canonico media: `migrations/postgres/001_media_schema.sql` (+ 002–029) e `migrations/postgres/README` se presente; nessuna stored procedure oltre ai trigger documentati (es. `media_assets_sync_ts`, trigger famiglia embedding da `002`).
- Schema SQLite: baseline `migrations/sqlite/000_baseline_268*.sql` + migrazioni 301–314; jobs `migrations/sqlite_jobs/001–011`.
- Schema render: `RenderingGen/queue/migrations/001–036`.
```

### 2. Documenti collegati

- `docs/operations/database-backup-restore.md` (procedura + RPO/RTO + restore drill) — creato dal ticket 01.
- `docs/operations/database-access-policy.md`: chi può accedere, ruoli, rotazione credenziali, dove sono i segreti (senza valori), procedura di revoca.
- `docs/operations/database-failover-runbook.md` + `database-failover-log.md` — ticket 10.
- `docs/operations/database-restore-log.md` — esiti dei restore drill.
- `docs/operations/database-tuning.md` — parametri e query di review (ticket 09).

### 3. Ownership esplicito

- **Owner tecnico primario:** `pierone` (unico operatore oggi).
- **Owner backup/secondario:** da nominare formalmente (anche una persona del team): deve poter eseguire restore e failover seguendo i runbook. Senza un secondo owner, i runbook non sono verificabili.
- **Regola di aggiornamento:** ogni modifica a schema, backup, retention, versione o accesso aggiorna `database-inventory.md` nello stesso commit/PR.

### 4. Controllo automatico di freschezza del documento

- Aggiungere a `docs/tickets/00-INDEX.md` (o al README operativo) il link a `database-inventory.md`.
- Aggiungere un check CI leggero (`scripts/check-database-inventory.sh`): verifica che il file contenga le sezioni obbligatorie (`## Istanze`, `## Backup`, `## Accessi`, `## Dipendenze`, `## Versioni`) e che la data di aggiornamento non sia più vecchia di 90 giorni. Fallire la pipeline se manca.
- Ogni audit periodico (trimestrale) parte da `database-inventory.md` e aggiorna la colonna "Ultimo controllo".

### 5. Allineare i riferimenti esistenti

- In `docs/operations/db-offline-vacuum-and-growth.md` aggiungere in testa un rimando a `database-inventory.md` e rimuovere i riferimenti a percorsi/istanze non più validi.
- In `ARCHITECTURE.md` §database aggiungere il link all'inventario.

---

## Verifica

```bash
ls -l refactored/docs/operations/database-inventory.md \
      refactored/docs/operations/database-backup-restore.md \
      refactored/docs/operations/database-access-policy.md \
      refactored/docs/operations/database-failover-runbook.md
bash refactored/scripts/check-database-inventory.sh
```

Criterio: inventario completo con responsabile, ultimo controllo, RPO/RTO, dipendenze e versioni; documenti collegati presenti; check CI attivo; secondo owner nominato.

## Rollback

Documento additivo: nessun impatto sul runtime. In caso di errori, correggere il markdown; nessun dato/DB viene toccato.

## Esito implementazione (2026-12-23)

docs/operations/database-inventory.md, database-access-policy.md, database-tuning.md, database-backup-restore.md, database-failover-runbook.md e log; script check-database-inventory.sh (verde); ringraziamento in db-offline-vacuum-and-growth.md.
