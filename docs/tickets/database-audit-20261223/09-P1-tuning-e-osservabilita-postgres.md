# 09 · P1 · Osservabilità query e tuning PostgreSQL assenti

**Stato:** CHIUSO · 2026-12-23
**Area:** `docker-compose.test-postgres.yml`/`docker-compose.postgres.yml`, `internal/app/modules/media/database.go`, `config.production.example.yaml`
**Evidenza (query live):**
- `pg_stat_statements`: disponibile (`pg_available_extensions`), **non installato** (`pg_extension` = `plpgsql`, `pgstattuple`, `vector`); `shared_preload_libraries = ''`.
- `log_min_duration_statement = -1`, `statement_timeout = 0`, `idle_in_transaction_session_timeout = 0`.
- Parametri: `shared_buffers = 128 MB` (DB 2,4 GB), `work_mem = 4 MB`, `maintenance_work_mem = 64 MB`, `random_page_cost = 4` (disco SSD/NVMe), `max_connections = 100`, `max_wal_size = 1 GB`.
- Connessioni: 9–12 `idle` da `172.18.0.1` con età fino a **1.913 s** (32 min) nonostante `conn_max_lifetime_seconds: 300`; nessun `application_name`, quindi server/worker/admin non sono distinguibili.
- Pool PipelineGen: `max_open_connections: 10`, `max_idle_connections: 5` (`config.production.example.yaml:45-55`). RenderingGen queue: `-db-max-open-conns 25` di default (`RenderingGen/queue/cmd/queued/main.go`). Con più processi (pipelinegen + 3× pipelinegen-muscles + queue + admin) il tetto di 100 connessioni è raggiungibile.
- `pg_stat_database.deadlocks = 0`; nessun lock in attesa al momento dell'audit.

**Impatto:** impossibile identificare le query lente per tempo totale/I/O (sezione 5 dell'audit), nessun timeout di sicurezza (una query bloccata tiene una connessione all'infinito), cache/buffer sottodimensionati per un DB da 2,4 GB, connessioni non attribuibili.

---

## Soluzione completa, file per file

### 1. Parametri server + estensione `pg_stat_statements`

Nel compose di produzione (vedi ticket 04) aggiungere al `command:` del servizio postgres:

```yaml
    command:
      - postgres
      - -c
      - shared_preload_libraries=pg_stat_statements
      - -c
      - pg_stat_statements.track=all
      - -c
      - pg_stat_statements.max=5000
      - -c
      - shared_buffers=512MB          # DB 2.4 GB su host con RAM sufficiente
      - -c
      - work_mem=16MB
      - -c
      - maintenance_work_mem=256MB
      - -c
      - effective_cache_size=2GB
      - -c
      - random_page_cost=1.1          # SSD/NVMe
      - -c
      - max_connections=200           # 100 + processi admin/worker
      - -c
      - log_min_duration_statement=250 # log query > 250 ms
      - -c
      - statement_timeout=60000        # 60 s per sessione applicativa
      - -c
      - idle_in_transaction_session_timeout=60000
```

Dopo il restart creare l'estensione:

```bash
docker exec pipelinegen-postgres psql -U pipelinegen -d pipelinegen_media \
  -c "CREATE EXTENSION IF NOT EXISTS pg_stat_statements;"
```

In alternativa ai parametri globali, limiti per ruolo (nessun restart):

```sql
ALTER ROLE pipelinegen SET statement_timeout = '60s';
ALTER ROLE pipelinegen SET idle_in_transaction_session_timeout = '60s';
ALTER ROLE pipelinegen SET log_min_duration_statement = 250;
```

Query di review periodica (documentare in `docs/operations/database-tuning.md`):

```sql
-- top 20 per tempo totale
SELECT calls, round(total_exec_time::numeric,1) AS total_ms,
       round(mean_exec_time::numeric,2) AS mean_ms, rows,
       left(query, 120) AS query
FROM pg_stat_statements
ORDER BY total_exec_time DESC LIMIT 20;

-- top per I/O (shared blocks letti)
SELECT calls, shared_blks_read, shared_blks_hit,
       round(100.0*shared_blks_hit/NULLIF(shared_blks_hit+shared_blks_read,0),1) AS hit_pct,
       left(query, 120)
FROM pg_stat_statements
ORDER BY shared_blks_read DESC LIMIT 20;
```

### 2. Attribuzione connessioni (`application_name`)

`internal/app/modules/media/database.go`: oggi `sql.Open("pgx", cfg.MediaPostgreSQL.DSN)`. Sostituire con `pgx.ParseConfig` + `stdlib.OpenDB` impostando `application_name` se non già presente nel DSN:

```go
import (
    "github.com/jackc/pgx/v5"
    "github.com/jackc/pgx/v5/stdlib"
)

func openWithAppName(ctx context.Context, dsn, appName string) (*sql.DB, error) {
    cfg, err := pgx.ParseConfig(dsn)
    if err != nil { return nil, err }
    if cfg.RuntimeParams["application_name"] == "" {
        cfg.RuntimeParams["application_name"] = appName
    }
    db := stdlib.OpenDB(*cfg)
    if err := db.PingContext(ctx); err != nil { _ = db.Close(); return nil, err }
    return db, nil
}
```

Chiamare `openWithAppName(ctx, cfg.MediaPostgreSQL.DSN, "pipelinegen-media")` in `OpenMediaPostgres`; per l'admin (`cmd/admin/...`) usare `"pipelinegen-admin"`, per i test `"pipelinegen-test"` (in `pgtest`). Aggiungere anche un `SET` a runtime se il DSN viene da env: verificare con `SHOW application_name`.

Verifica: `SELECT application_name, state, count(*) FROM pg_stat_activity WHERE datname='pipelinegen_media' GROUP BY 1,2;`.

### 3. Pool applicativo

`config.production.example.yaml:45-55` (e `config.yaml` di deploy):

```yaml
media_postgresql:
  max_open_connections: 20   # da 10: copre worker concorrenti senza attendere
  max_idle_connections: 10
  conn_max_lifetime_seconds: 300
  conn_max_idle_seconds: 120 # nuova chiave, vedi sotto
```

In `internal/app/modules/media/database.go` aggiungere `db.SetConnMaxIdleTime(...)` dalla nuova configurazione (con default 2 minuti se il campo è 0), così le connessioni idle non restano 32 minuti come osservato.

Ridurre il lato RenderingGen queue (`RenderingGen/queue/cmd/queued/main.go` default) da `-db-max-open-conns 25` a **10** (configurabile via unit systemd) per stare sotto `max_connections=200` con tutti i processi. Aggiungere in `docs/operations/` una tabella del budget connessioni:

| Processo | max_open |
|---|---:|
| pipelinegen (server) | 20 |
| pipelinegen-muscles × N | 10 ciascuno (condivisi o configurabili) |
| renderinggen-queue | 10 |
| admin one-shot | 5 |
| margine + riserva superuser | 30–50 |

### 4. Statistiche e manutenzione

- `autovacuum` è già on e `autovacuum_*_scale_factor=0.02` è impostato sulle tabelle calde (migrazioni 017/019). Aggiungere in `admin db doctor`/monitor una soglia su `n_dead_tup` e su `last_autovacuum` per `processing_metrics`, `media_assets`, `outbox_events`.
- Impostare `track_io_timing = on` per avere I/O nelle statistiche (richiede reload, non restart).
- Aggiungere lo script `scripts/db-perf-report.sh` che esegue le query di cui sopra e salva l'output in `data/observability/` o lo stampa.

---

## Verifica

```sql
SHOW shared_buffers; SHOW work_mem; SHOW random_page_cost;
SHOW shared_preload_libraries; SHOW statement_timeout;
SELECT extname FROM pg_extension WHERE extname='pg_stat_statements';
SELECT application_name, count(*) FROM pg_stat_activity WHERE datname='pipelinegen_media' GROUP BY 1;
```

Test: `go test ./internal/app/modules/media/...` (nuovo test per `openWithAppName`), e verifica che `pg_stat_statements` restituisca righe dopo traffico. Criterio: query lente attribuibili, timeouts attivi, `random_page_cost=1.1`, connessioni etichettate.

## Rollback

Ripristinare i parametri precedenti nel compose e riavviare; `DROP EXTENSION pg_stat_statements` se necessario. I limiti per ruolo si annullano con `ALTER ROLE ... RESET ...`.

## Esito implementazione (2026-12-23)

PostgreSQL ricreato con shared_buffers=512MB, work_mem=16MB, random_page_cost=1.1, log_min_duration_statement=250ms, statement_timeout=60s, idle_in_transaction 60s, max_connections=200, pg_stat_statements installato; application_name `pipelinegen-media`; pool config 20/10/120 in .env e config example; RenderingGen max conns 10; script db-perf-report.sh e docs.
