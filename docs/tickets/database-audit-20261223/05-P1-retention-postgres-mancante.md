# 05 · P1 · Tabelle PostgreSQL senza retention (processing_metrics 1,18 GB)

**Stato:** CHIUSO · 2026-12-23
**Area:** `internal/platform/postgres/mediaops/retention.go`, `internal/platform/postgres/media/outbox_worker.go`, `migrations/postgres/`, `RenderingGen/queue/`
**Evidenza (query live 2026-12-23):**

| Tabella | Righe | Heap+indici | Ultima scrittura | Retention oggi |
|---|---:|---:|---|---|
| `processing_metrics` | 1.546.940 | **1.176 MB** (415 heap + 761 idx) | 2026-12-23 08:51 | **nessuna** |
| `render_telemetry` | 13.217 | **115 MB** | 2026-12-23 08:51 | **nessuna** |
| `registry_events` | 62.148 | 35 MB | 2026-12-23 10:28 | **nessuna** (`n_tup_del = 0`) |
| `outbox_events` | 57.772 | 101 MB | 2026-12-23 10:28 | solo `completed` > 30 g (`mediaops/retention.go`) |
| `render_events` | 53.931 | 24 MB | 2026-12-23 08:51 | 30 g (RenderingGen `cmd/queued/retention.go`, già attiva) |
| `worker_heartbeats` | 19.247 | 2,1 MB | 2026-12-23 | 7 g (`mediaops/retention.go`) |

`processing_metrics` da sola è il **49%** del database (2.394 MB). Le tabelle sono di due proprietari: `render_*` e `processing_metrics` sono scritte da RenderingGen queue (`RenderingGen/queue/internal/repository/postgres/artifacts.go:164`, `artifact_read.go:190`), `registry_events`/`outbox_events` dal piano media PipelineGen.

**Impatto:** crescita monotona (~1,18 GB per 26 giorni di metriche), backup/restore più lenti, autovacuum e cache sotto pressione; `render_telemetry` cresce a ~4 MB/giorno.

---

## Causa radice

`mediaops.Sweep` (invocato ogni 6 h da `PostgresIndexWorker.pruneRetention`, `outbox_worker.go:675`) pota solo `outbox_events` e `worker_heartbeats`. Non esiste alcuna retention per `processing_metrics`, `render_telemetry`, `registry_events`; RenderingGen pota solo `render_events`.

---

## Soluzione completa, file per file

### 1. Indici di retention (RenderingGen, owner delle tabelle render)

Nuovo file `RenderingGen/queue/migrations/036_processing_metrics_retention.sql`:

```sql
-- 036_processing_metrics_retention.sql
-- processing_metrics (~1.5M righe, 1.2 GB) e render_telemetry non avevano
-- né retention né indice sul tempo: il prune per created_at faceva seq scan.
CREATE INDEX IF NOT EXISTS idx_processing_metrics_created_at
    ON processing_metrics (created_at);
CREATE INDEX IF NOT EXISTS idx_render_telemetry_created_at
    ON render_telemetry (created_at);
```

### 2. Prune in RenderingGen (`retention.go` + `main.go`)

Estendere `RenderingGen/queue/cmd/queued/retention.go` con un prune generico (nomi tabella hardcoded, mai input utente):

```go
// pruneByID cancella in batch una tabella con PK id BIGINT (processing_metrics).
func pruneByID(ctx context.Context, db *sql.DB, table string, cutoff time.Time, batch int) (int64, error) {
    var total int64
    for {
        if err := ctx.Err(); err != nil { return total, err }
        res, err := db.ExecContext(ctx, fmt.Sprintf(`
            DELETE FROM %s
            WHERE id IN (
                SELECT id FROM %s WHERE created_at < $1
                ORDER BY created_at LIMIT $2
            )`, table, table), cutoff, batch)
        if err != nil { return total, err }
        n, err := res.RowsAffected()
        if err != nil { return total, err }
        total += n
        if n < int64(batch) { return total, nil }
    }
}

// pruneRenderTelemetry usa ctid: la tabella ha PK composta (job_id, attempt_id).
func pruneRenderTelemetry(ctx context.Context, db *sql.DB, cutoff time.Time, batch int) (int64, error) {
    var total int64
    for {
        if err := ctx.Err(); err != nil { return total, err }
        res, err := db.ExecContext(ctx, `
            DELETE FROM render_telemetry
            WHERE ctid IN (
                SELECT ctid FROM render_telemetry
                WHERE created_at < $1 LIMIT $2
            )`, cutoff, batch)
        if err != nil { return total, err }
        n, err := res.RowsAffected()
        if err != nil { return total, err }
        total += n
        if n < int64(batch) { return total, nil }
    }
}
```

Aggiungere i due flag in `RenderingGen/queue/cmd/queued/main.go` (vicino a `renderEventsRetention`, riga 79) e una goroutine unica di retention:

```go
processingMetricsRetention := flag.Duration("processing-metrics-retention", 14*24*time.Hour, "delete processing_metrics rows older than this window; 0 disables")
renderTelemetryRetention := flag.Duration("render-telemetry-retention", 14*24*time.Hour, "delete render_telemetry rows older than this window; 0 disables")
```

```go
if postgresDSN != "" {
    go runRenderRetention(ctx, repoDB, *renderEventsRetention,
        *processingMetricsRetention, *renderTelemetryRetention, log.Printf)
}
```

dove `runRenderRetention` chiama `pruneRenderEvents`, `pruneByID(..., "processing_metrics", ...)`,
`pruneRenderTelemetry(...)` ogni `renderEventsRetentionSweep` (6 h). Aggiungere test come `retention_test.go` per i nuovi prune (cutoff futuro = 0 righe; cutoff passato cancella).

### 3. Prune `registry_events` nel piano media

Nuovo file `migrations/postgres/023_media_registry_events_retention.sql`:

```sql
-- 023 — registry_events è append-only e non aveva retention né indice tempo.
CREATE INDEX IF NOT EXISTS idx_registry_events_created_at
    ON registry_events (created_at);
```

Registrarlo in `migrations/postgres/embed_ddl.go` (nuova costante `//go:embed 023_...` + voce `{Version: 23, Filename: ..., DDL: ...}` in `MediaSelfBootstrapMigrations`). Con ticket 02 il ledger media lo registra.

In `internal/platform/postgres/mediaops/retention.go`:

```go
// RegistryEventsRetentionWindow: registry_events è storia, non stato.
const RegistryEventsRetentionWindow = 30 * 24 * time.Hour

func PruneRegistryEventsBefore(ctx context.Context, db *sql.DB, cutoff time.Time, batch int) (int64, error) {
    if batch <= 0 { batch = RetentionBatch }
    var total int64
    for {
        if err := ctx.Err(); err != nil { return total, err }
        res, err := db.ExecContext(ctx, `
            DELETE FROM registry_events
            WHERE seq IN (
                SELECT seq FROM registry_events
                WHERE created_at < $1
                ORDER BY created_at LIMIT $2
            )`, cutoff.UTC().Format(time.RFC3339), batch)
        if err != nil { return total, fmt.Errorf("media retention: prune registry_events: %w", err) }
        n, err := res.RowsAffected()
        if err != nil { return total, err }
        total += n
        if n < int64(batch) { return total, nil }
    }
}
```

Aggiungere `RegistryEventsDeleted` a `SweepResult` e la chiamata in `Sweep` dopo il prune heartbeat (stesso pattern: errore loggato, non blocca gli altri sweep), con `registryCutoff := now.Add(-RegistryEventsRetentionWindow)`.

### 4. (Opzionale) retention outbox dead-letter

I 2.817 dead-letter restano per revisione (scelta documentata). Aggiungere però un report/metrica `CountDeadLetter()` e una soglia di allerta in `docs/operations/` se > 5.000 righe; non cancellarli automaticamente.

---

## Verifica

```bash
# indici presenti
docker exec pipelinegen-postgres-test psql -U pipelinegen -d pipelinegen_media -Atc \
 "SELECT indexname FROM pg_indexes WHERE indexname IN ('idx_processing_metrics_created_at','idx_render_telemetry_created_at','idx_registry_events_created_at');"
# dry check: quanti record sarebbero potati con cutoff 14g/30g
docker exec pipelinegen-postgres-test psql -U pipelinegen -d pipelinegen_media -Atc \
 "SELECT count(*) FROM processing_metrics WHERE created_at < now()-interval '14 days';"
# dopo un ciclo di retention (o invocando il test live):
cd RenderingGen/queue && TEST_DATABASE_URL="<dsn>" go test ./cmd/queued -run Retention
cd /home/pierone/src/go-master/projects/Pyt/VeloxEditing/refactored && go test ./internal/platform/postgres/mediaops/...
```

Criterio: dopo 24 h dal deploy `processing_metrics` e `render_telemetry` non crescono più oltre la finestra; `pg_total_relation_size('processing_metrics')` scende dopo l'autovacuum (o `VACUUM (ANALYZE) processing_metrics` in finestra).

## Rollback

Rimuovere le goroutine/flag e gli indici (`DROP INDEX`). Le righe già cancellate sono storia oltre la finestra: nessun impatto funzionale. Non disabilitare `render_events` retention.

## Esito implementazione (2026-12-23)

migrazione 023 + 036 e retention RenderingGen/mediaops implementate; al riavvio la retention ha eliminato 809.678 righe processing_metrics e 7.347 render_telemetry oltre 14 giorni.
