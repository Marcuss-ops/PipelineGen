# 11 · P1 · Qualità dati e validazione lato database

**Stato:** CHIUSO · 2026-12-23
**Area:** `migrations/postgres/`, `cmd/admin/internal/database/`, `internal/platform/postgres/mediaops/`
**Evidenza (2026-12-23):**
- Completezza `media_assets` (56.049 righe): `content_sha256` mancante **11.311 (20,2%)**; `duration_ms` null/0 **24.058 (42,9%)**; `local_path` vuoto **26.536 (47,3%)**; `created_at_ts` NULL **762**; `lifecycle_state` vuoto **0**.
- Nessun CHECK sulle colonne di stato/enumerazione: `media_assets.lifecycle_state`, `index_state`, `rights_status`, `review_status`, `asset_state`, `asset_kind`, `origin`; `asset_text_tracks.status`, `text_kind`; `outbox_events.status`; `render_jobs.state`. Oggi solo il codice Go/Rust le governa.
- Booleani modellati come `smallint` + `CHECK (col = ANY (ARRAY[0,1]))` (`is_primary`, `is_original`, `is_current`) invece di `boolean`.
- JSON in colonne `text` senza validazione (`media_assets.tags`, `metadata_json`, `clip_folders.metadata`, `outbox_events.payload_json`).
- Nessun controllo automatico di freschezza: `outbox_events` pending/processing, `render_jobs` fermi, `registry_events`/`processing_metrics` ultimo timestamp. (Stato attuale sano: pending più vecchio 0,0 h, ultimo evento 10:28 UTC.)
- Orfani: 0 (vedi ticket 06).

**Impatto:** un bug o uno script può scrivere stati non previsti, JSON non valido, timestamp incoerenti; le metriche di completezza non sono misurate nel tempo; un flusso fermo non genera allarme.

---

## Soluzione completa, file per file

### 1. Scoprire i domini validi PRIMA di aggiungere i CHECK

Non inventare valori: enumerare dal DB e dal codice.

```sql
SELECT 'lifecycle_state', lifecycle_state, count(*) FROM media_assets GROUP BY 2
UNION ALL SELECT 'index_state', index_state, count(*) FROM media_assets GROUP BY 2
UNION ALL SELECT 'rights_status', rights_status, count(*) FROM media_assets GROUP BY 2
UNION ALL SELECT 'review_status', review_status, count(*) FROM media_assets GROUP BY 2
UNION ALL SELECT 'asset_state', asset_state, count(*) FROM media_assets GROUP BY 2
UNION ALL SELECT 'status', status, count(*) FROM asset_text_tracks GROUP BY 2
UNION ALL SELECT 'outbox_status', status, count(*) FROM outbox_events GROUP BY 2
ORDER BY 1, 3 DESC;
```

Confrontare con i tipi Go (`internal/kernel/asset/...`, `internal/platform/postgres/media/...`) e fissare l'insieme canonico. Esempio per `outbox_events.status` (osservati: `pending`, `processing`, `completed`, `dead_letter`).

### 2. Migrazione `028_media_checks_and_json.sql`

```sql
-- 028_media_checks_and_json.sql
-- Vincoli di dominio. NOT VALID + VALIDATE per non tenere lock lunghi.
DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname='outbox_events_status_check') THEN
        ALTER TABLE outbox_events
            ADD CONSTRAINT outbox_events_status_check
            CHECK (status IN ('pending','processing','completed','dead_letter')) NOT VALID;
    END IF;

    -- lifecycle_state / index_state: usare l'insieme esatto emerso al punto 1
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname='media_assets_lifecycle_state_check') THEN
        ALTER TABLE media_assets
            ADD CONSTRAINT media_assets_lifecycle_state_check
            CHECK (lifecycle_state IN ('<valore1>','<valore2>' /* ... */)) NOT VALID;
    END IF;

    -- JSON di tags: vuoto o oggetto/array JSON valido (PG 16+)
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname='media_assets_tags_json_check') THEN
        ALTER TABLE media_assets
            ADD CONSTRAINT media_assets_tags_json_check
            CHECK (tags IS NULL OR tags = '' OR pg_input_is_valid(tags, 'jsonb')) NOT VALID;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname='media_assets_metadata_json_check') THEN
        ALTER TABLE media_assets
            ADD CONSTRAINT media_assets_metadata_json_check
            CHECK (metadata_json IS NULL OR metadata_json = '' OR pg_input_is_valid(metadata_json, 'jsonb')) NOT VALID;
    END IF;
END $$;

ALTER TABLE outbox_events VALIDATE CONSTRAINT outbox_events_status_check;
-- ... VALIDATE per ogni constraint aggiunta; se una fallisce, correggere i dati
-- (query di esempio: SELECT id, status FROM outbox_events WHERE status NOT IN (...))
```

Registrare `028` in `migrations/postgres/embed_ddl.go`. Per i valori di dominio, aggiungere anche `migrations/postgres/028` dei commenti `COMMENT ON COLUMN ... IS '...'` con l'elenco.

### 3. Booleani: conversione da `smallint` a `boolean`

Le colonne `is_primary`, `is_original`, `is_current` hanno già `CHECK (0,1)`. Conversione:

```sql
ALTER TABLE asset_locations
    ALTER COLUMN is_primary DROP DEFAULT,
    ALTER COLUMN is_primary TYPE boolean USING (is_primary <> 0),
    ALTER COLUMN is_primary SET DEFAULT false;
ALTER TABLE media_asset_sources
    ALTER COLUMN is_primary TYPE boolean USING (is_primary <> 0),
    ALTER COLUMN is_primary SET DEFAULT false;
ALTER TABLE asset_text_tracks
    ALTER COLUMN is_original TYPE boolean USING (is_original <> 0),
    ALTER COLUMN is_current  TYPE boolean USING (is_current <> 0);
```

Codice da aggiornare (scan/parametri `bool` invece di `int`):
- `internal/platform/postgres/media/aux_ports.go`
- `internal/platform/postgres/media/mutations.go`
- `internal/platform/postgres/media/committer.go`
- `internal/platform/postgres/media/text_track_repository.go`
- `internal/platform/postgres/media/media_repository.go`
- `internal/platform/postgres/media/writer.go` (se tocca i booleani)
- `migrations/postgres/005_media_booleans.sql` (skeleton) aggiornarlo o sostituirlo con la migrazione reale.
Aggiungere un test che inserisce/legge un asset con `is_primary=true/false`.

### 4. Report qualità e freschezza automatici

Nuovo `cmd/admin/internal/database/db_quality.go` (sottocomando `admin db quality`):

```go
package database

// qualityChecks è la lista canonica di query di qualità/freschezza.
// Ogni check restituisce un conteggio; i threshold sono nel codice, non in input.
var qualityChecks = []struct {
    Name      string
    SQL       string
    Threshold int64 // fallisce se il valore supera la soglia
}{
    {"media_assets:missing_created_at_ts", `SELECT count(*) FROM media_assets WHERE created_at_ts IS NULL`, 0},
    {"media_assets:missing_content_sha256_pct", `SELECT round(100.0*count(*) FILTER (WHERE content_sha256 IS NULL OR content_sha256='')/NULLIF(count(*),0)) FROM media_assets`, 30},
    {"media_assets:missing_duration_pct", `SELECT round(100.0*count(*) FILTER (WHERE duration_ms IS NULL OR duration_ms=0)/NULLIF(count(*),0)) FROM media_assets`, 60},
    {"media_assets:duplicate_youtube_identity", `SELECT count(*) FROM (SELECT source_provider, source_video_id, start_ms, end_ms FROM media_assets WHERE source_provider='youtube' GROUP BY 1,2,3,4 HAVING count(*)>1) d`, 0},
    {"outbox:pending_older_than_1h", `SELECT count(*) FROM outbox_events WHERE status IN ('pending','processing') AND created_at_ts < now()-interval '1 hour'`, 0},
    {"outbox:dead_letter_backlog", `SELECT count(*) FROM outbox_events WHERE status='dead_letter'`, 5000},
    {"media:stale_since_1h", `SELECT CASE WHEN max(updated_at_ts) < now()-interval '1 hour' THEN 1 ELSE 0 END FROM media_assets`, 0},
    {"render:stale_since_1h", `SELECT CASE WHEN max(created_at) < now()-interval '1 hour' THEN 1 ELSE 0 END FROM render_jobs`, 0},
}
```

Comando: apre PostgreSQL via `PIPELINEGEN_MEDIA_POSTGRES_DSN`, esegue le query, stampa JSON `{check, value, threshold, ok}` ed esce non-zero se `ok=false`. Aggiungerlo:
- come `ExecStart` di un timer giornaliero (o dentro `pipelinegen-db-backup` / `pipelinegen-retention`), con notifica se fallisce;
- come check in `/health` (solo per metriche di freschezza, senza query pesanti: usare `pg_stat`/`max()` indicizzati).

### 5. Metriche storiche

Salvare il report di `admin db quality` in `data/observability/quality/<YYYYMMDD>.json` (o nel dizionario metriche) per misurare il trend della completezza e delle righe NULL.

---

## Verifica

```bash
# esegue i check
refactored/bin/admin db quality
# verifica i CHECK presenti e validati
docker exec pipelinegen-postgres psql -U pipelinegen -d pipelinegen_media -Atc \
 "SELECT conname, convalidated FROM pg_constraint WHERE contype='c' AND conname LIKE 'media_assets_%_check' OR conname='outbox_events_status_check';"
# test live
go test ./internal/platform/postgres/media/...
```

Criterio: 0 violazioni sui dati esistenti, vincoli `convalidated=true`, `admin db quality` verde (o soglie motivate), freschezza monitorata.

## Rollback

`ALTER TABLE ... DROP CONSTRAINT <name>` per i CHECK; la conversione booleana si inverte con `USING (col::int)`. Tenere un backup pre-migrazione (ticket 01).

## Esito implementazione (2026-12-23)

migrazione 028 applicata: 14 CHECK validate=true (lifecycle/index/asset_state/kind/rights/review/text_kind/status/outbox + JSON tags/metadata/clip_folders); `admin db quality` verde e invocato dal backup giornaliero. Conversione smallint→boolean completata con migrazione 030 (+ 031 per includere gli status outbox superseded/dead nel CHECK) (asset_locations.is_primary, asset_text_tracks.is_current/is_original, media_asset_sources.is_primary), indici parziali ricreati con predicati booleani, writer/reader/test aggiornati e verificati (suite media mirata + backfill verdi).
