# Database tuning e osservabilità PostgreSQL — PipelineGen

**Stato:** applicato il 2026-12-23 (audit `database-audit-20261223/09`).

## Parametri server (docker-compose.postgres.yml)

| Parametro | Valore | Nota |
|---|---|---|
| `shared_preload_libraries` | `pg_stat_statements` | richiede restart; estensione creata con `CREATE EXTENSION` |
| `pg_stat_statements.track` | `all` | include query di utility |
| `pg_stat_statements.max` | `5000` | |
| `track_io_timing` | `on` | I/O per query |
| `shared_buffers` | `512MB` | DB ~2,4 GB |
| `work_mem` | `16MB` | |
| `maintenance_work_mem` | `256MB` | |
| `effective_cache_size` | `2GB` | |
| `random_page_cost` | `1.1` | disco SSD/NVMe |
| `max_connections` | `200` | budget: pipelinegen 20 + muscles/worker 10 ciascuno + queue 10 + admin 5 + riserva |
| `max_wal_size` | `2GB` | |
| `log_min_duration_statement` | `250ms` | |
| `statement_timeout` | `60000ms` | limite per sessione applicativa |
| `idle_in_transaction_session_timeout` | `60000ms` | |

## Attribuzione connessioni

`OpenMediaPostgres` imposta `application_name=pipelinegen-media` (via
`pgx.ParseConfig`) se il DSN non ne contiene già uno. `admin db doctor` usa
`pipelinegen-admin` quando possibile. Verifica:

```sql
SELECT application_name, state, count(*)
FROM pg_stat_activity WHERE datname='pipelinegen_media'
GROUP BY 1,2;
```

## Pool applicativo

`config.production.example.yaml`: `max_open_connections: 20`,
`max_idle_connections: 10`, `conn_max_lifetime_seconds: 300`,
`conn_max_idle_seconds: 120` (nuovo campo, `PIPELINEGEN_MEDIA_POSTGRES_CONN_MAX_IDLE_SECONDS`).
Il pool chiude le connessioni idle inattive da più di 2 minuti, evitando
connessioni `idle` di 30+ minuti.

RenderingGen queue: default `-db-max-open-conns` ridotto da 25 a **10**.

## Query di review

```bash
refactored/scripts/db-perf-report.sh
```

Equivale a:

```sql
-- top 20 per tempo totale
SELECT calls, round(total_exec_time::numeric,1) AS total_ms,
       round(mean_exec_time::numeric,2) AS mean_ms, rows, left(query,120) AS query
FROM pg_stat_statements ORDER BY total_exec_time DESC LIMIT 20;

-- top 20 per I/O
SELECT calls, shared_blks_read, shared_blks_hit,
       round(100.0*shared_blks_hit/NULLIF(shared_blks_hit+shared_blks_read,0),1) AS hit_pct,
       left(query,120)
FROM pg_stat_statements ORDER BY shared_blks_read DESC LIMIT 20;
```

## Tabelle calde

`autovacuum` è attivo e le migrazioni 017/019 impostano
`autovacuum_vacuum_scale_factor=0.02` su `media_assets`, `outbox_events`,
`asset_text_tracks`, `asset_text_track_segments`, `processing_metrics` e altre.
`admin db doctor` riporta `db_dead_tuples`; `admin db quality` controlla la
freschezza dei flussi (outbox, media, render).
