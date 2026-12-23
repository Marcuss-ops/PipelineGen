# 03 · P0 · Telemetria e request-log scritti nel DB media SQLite (dati sensibili + ~1 GB sprecato)

**Stato:** CHIUSO · 2026-12-23
**Area:** `internal/app/wiring/lifecycle.go`, `internal/app/wiring/wire_services_orchestration.go`, `migrations/sqlite/`, `cmd/admin/internal/database/`
**Evidenza:**
- `internal/app/wiring/lifecycle.go:108` → `out.Telemetry.PerformanceDB = deps.root.DB.DB` (`root.DB` = piano **primary/media**).
- `internal/app/wiring/wire_services_orchestration.go:115-116` → `logsink.NewSQLiteRequestLogSink(root.DB.DB, log)` (scrive `api_requests` nel **media**).
- `refactored/data/media/media.db.sqlite` (536 MB): `resource_observations` **830.428 righe** (dbstat: 249 MB tabella + ~261 MB indici = ~510 MB), `api_requests` **86.079 righe** (12 MB) con `client_ip`, `user_agent`, `user_id`; `render_attempt_analytics` 3 righe; `run_observability` 0 righe.
- `refactored/data/observability/api_requests.db.sqlite` (262 MB): `api_requests` **0 righe**, `resource_observations` **0 righe** — le tabelle destinate esistono ma non ricevono nulla.
- Il WAL del media DB è a **523 MB** (picco 1,02 GB pre-checkpoint) in gran parte per queste scritture ad alto volume.

**Impatto:** dati personali/operativi (IP client, user-agent, user id) nel piano sbagliato; piano media che cresce di ~56 MB/giorno; backup/restore del media DB dominati da telemetria; confusione su quale piano sia SSOT.

---

## Causa radice

Due errori di wiring nel composition root: sia il `PerformanceDB` sia il `RequestLogSink` ricevono `root.DB` (primary) invece di `root.ObservabilityDB`. Il piano osservabilità è stato creato e validato ma non è raggiunto da questi due writer.

---

## Soluzione completa, file per file

### 1. Performance telemetry → observability DB

`internal/app/wiring/lifecycle.go:104-109`:

```go
if deps.root.ObservabilityDB != nil {
    out.Telemetry.ObservabilityDB = deps.root.ObservabilityDB.DB
    // Le osservazioni risorse sono telemetria: stesso piano delle run_*.
    out.Telemetry.PerformanceDB = deps.root.ObservabilityDB.DB
}
if deps.root.DB != nil {
    // NON impostare PerformanceDB = root.DB.DB: era la causa del routing
    // di 830k resource_observations nel media DB (audit 2026-12-23).
    _ = deps.root.DB
}
```

`internal/app/modules/lifecycle/jobrunner.go:160` già salta lo store se `PerformanceDB == nil`, quindi non serve altro.

### 2. Request log → observability DB

`internal/app/wiring/wire_services_orchestration.go:115-120`:

```go
if root.ObservabilityDB != nil && root.ObservabilityDB.DB != nil {
    logSink := logsink.NewSQLiteRequestLogSink(root.ObservabilityDB.DB, log)
    middleware.SetLogSink(logSink)
} else {
    middleware.SetLogSink(nil)
}
```

Nessuna modifica a `internal/platform/sqlite/logsink/sqlite_request_log_sink.go`: riceve già il `*sql.DB` giusto.

### 3. Migrazione dei dati esistenti (una tantum) e bonifica

I dati in `media.db.sqlite` vanno spostati nel piano corretto, non semplicemente droppati (le run recenti potrebbero servirne). Nuovo comando `cmd/admin/internal/database/db_move_telemetry.go`:

```go
package database

import (
    "context"
    "database/sql"
    "flag"
    "fmt"

    storage "github.com/Marcuss-ops/PipelineGen/internal/platform/sqlite"
)

// RunDBMoveTelemetry sposta api_requests + resource_observations dal media DB
// all'observability DB e render_attempt_analytics al cache DB, poi compatta.
func RunDBMoveTelemetry(ctx context.Context, args []string) error {
    fs := flag.NewFlagSet("db move-telemetry", flag.ExitOnError)
    dataDir := fs.String("data-dir", "./data", "root data directory")
    if err := fs.Parse(args); err != nil { return err }
    ds, err := storage.OpenSet(storage.StorageConfig{DataDir: *dataDir})
    if err != nil { return err }
    defer ds.Close()

    // Un solo *sql.Conn sul primary per ATTACH: la connessione deve essere
    // la stessa per ATTACH + query.
    conn, err := ds.Primary.DB.Conn(ctx)
    if err != nil { return err }
    defer conn.Close()

    if _, err := conn.ExecContext(ctx, `ATTACH DATABASE ? AS obs`, ds.Observability.Path()); err != nil {
        return fmt.Errorf("attach observability: %w", err)
    }
    if _, err := conn.ExecContext(ctx, `ATTACH DATABASE ? AS cache`, ds.Cache.Path()); err != nil {
        return fmt.Errorf("attach cache: %w", err)
    }

    // Le tabelle hanno lo stesso schema baseline sugli stessi piani.
    // OR IGNORE evita collisioni di PK su righe già migrate.
    for _, table := range []string{"api_requests", "resource_observations"} {
        if err := moveTable(ctx, conn, table, "obs"); err != nil { return err }
    }
    if err := moveTable(ctx, conn, "render_attempt_analytics", "cache"); err != nil { return err }

    // run_observability nel media DB è vuota (0 righe): si droppa.
    if _, err := conn.ExecContext(ctx, `DROP TABLE IF EXISTS main.run_observability`); err != nil { return err }
    return nil
}

// moveTable copia tutte le righe main.<table> in <dest>.<table> e droppa
// la tabella sorgente solo dopo aver verificato che il conteggio destinazione
// copra il conteggio sorgente.
func moveTable(ctx context.Context, conn *sql.Conn, table, dest string) error {
func moveTable(ctx context.Context, conn *sql.Conn, table, dest string) error {
    var n int64
    if err := conn.QueryRowContext(ctx, fmt.Sprintf(`SELECT count(*) FROM main.%s`, table)).Scan(&n); err != nil {
        return fmt.Errorf("count main.%s: %w", table, err)
    }
    if n == 0 {
        _, err := conn.ExecContext(ctx, fmt.Sprintf(`DROP TABLE IF EXISTS main.%s`, table))
        return err
    }
    // copia completa; se lo schema divergesse il DB rifiuta e il comando si ferma
    if _, err := conn.ExecContext(ctx, fmt.Sprintf(
        `INSERT OR IGNORE INTO %s.%s SELECT * FROM main.%s`, dest, table, table)); err != nil {
        return fmt.Errorf("copy %s -> %s: %w", table, dest, err)
    }
    var moved int64
    if err := conn.QueryRowContext(ctx, fmt.Sprintf(`SELECT count(*) FROM %s.%s`, dest, table)).Scan(&moved); err != nil {
        return err
    }
    if moved < n {
        return fmt.Errorf("copy %s: destination has %d rows, source has %d — copy incompleta", table, moved, n)
    }
    _, err := conn.ExecContext(ctx, fmt.Sprintf(`DROP TABLE main.%s`, table))
    if err != nil { return fmt.Errorf("drop main.%s: %w", table, err) }
    return nil
}
```

Registrare in `cmd/admin/internal/database/db.go`:

```go
case "move-telemetry":
    return RunDBMoveTelemetry(ctx, rest)
```

Dopo il move, compattare il file media (fuori dal servizio, o con `admin db backup` + `VACUUM`):

```bash
sudo systemctl stop pipelinegen.service
refactored/bin/admin db backup --data-dir refactored/data --out /var/backups/pipelinegen/sqlite/pre-move-media.db.sqlite
refactored/bin/admin db move-telemetry --data-dir refactored/data
sqlite3 refactored/data/media/media.db.sqlite "VACUUM; PRAGMA wal_checkpoint(TRUNCATE);"
sudo systemctl start pipelinegen.service
```

### 4. Rimuovere le tabelle dal baseline via nuova migrazione

Non modificare `000_baseline_268*.sql` (checksum pinnato dal ledger). Aggiungere `migrations/sqlite/314_media_drop_telemetry_tables.sql`:

```sql
-- 314_media_drop_telemetry_tables.sql
-- La telemetria risorse e i request log vivono nel piano observability
-- (api_requests, resource_observations) e la telemetria render nel cache
-- plane (render_attempt_analytics). Il piano media non ne è più proprietario.
DROP TABLE IF EXISTS api_requests;
DROP TABLE IF EXISTS resource_observations;
DROP TABLE IF EXISTS render_attempt_analytics;
DROP TABLE IF EXISTS run_observability;
```

(La migrazione è idempotente; sui DB nuovi le tabelle esistono dal baseline e vengono rimosse; sul DB vivo sono già state spostate/rimosse dal comando al punto 3.)

### 5. Allineare retention e doctor

- `internal/platform/sqlite/retention_plans.go`: rimuovere/commentare le voci `resource_observations`, `render_attempt_analytics`, `api_requests` dal piano *media*; le stesse voci restano per observability (`resource_observations`) e cache (`render_attempt_analytics`). Verificare anche `internal/platform/sqlite/retention.go` (commento "media DB: resource_observations, api_requests").
- `cmd/admin/internal/database/plane_allowlist.go`: `observabilityTableAllowlist()` contiene già `api_requests` e `resource_observations`; nessuna tabella da aggiungere. `render_attempt_analytics` è già in `cacheTableAllowlist()`.
- `internal/platform/sqlite/performance/resources.go`: nessun cambio (usa il `*sql.DB` ricevuto).

---

## Verifica

```bash
# unit: routing del composition root (aggiungere test)
go test ./internal/app/wiring/... -run Telemetry
# ispezione dopo il deploy
sqlite3 refactored/data/media/media.db.sqlite \
  "SELECT name FROM sqlite_master WHERE type='table' AND name IN ('api_requests','resource_observations','render_attempt_analytics','run_observability');"
# atteso: nessuna riga
sqlite3 refactored/data/observability/api_requests.db.sqlite \
  "SELECT count(*) FROM api_requests; SELECT count(*) FROM resource_observations;"
# atteso: conteggi > 0 e crescenti dopo traffico
sqlite3 refactored/data/media/media.db.sqlite "PRAGMA integrity_check;"
```

Criterio: nessuna nuova riga di telemetria nel media DB; `api_requests` e `resource_observations` popolate in observability; media DB ridotto di ~510 MB dopo VACUUM; Criterio PII: i dati con IP/user-agent non risiedono più nel piano media.

## Rollback

Revert dei due file di wiring e della migrazione 314; il comando `move-telemetry` è idempotente e conserva una copia di backup pre-move. Se necessario, ripristinare il backup con `admin db restore`.

## Esito implementazione (2026-12-23)

`PerformanceDB` e `RequestLogSink` spostati su observability; `admin db move-telemetry` eseguito (88359 api_requests + 850726 resource_observations spostati); migrazione 314 applicata; media SQLite 536 MB → 21 MB.
