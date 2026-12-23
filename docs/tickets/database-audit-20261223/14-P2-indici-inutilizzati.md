# 14 · P2 · Indici inutilizzati e duplicati (82 MB)

**Stato:** CHIUSO · 2026-12-23
**Area:** `migrations/postgres/`, `internal/platform/postgres/mediaops/`
**Evidenza (`pg_stat_user_indexes` + `pg_indexes`, DB `pipelinegen_media`):**
- **48 indici con `idx_scan = 0`** per **82 MB** totali (statistiche azzerate all'avvio del container: 28 minuti prima dell'audit, quindi il dato va riverificato dopo 30 giorni di traffico reale — ma i duplicati sono oggettivi).
- Duplicati/ridondanti accertati:
  - `asset_text_track_segments_track_id_sequence_no_key (track_id, sequence_no)` **uniq** ≡ `idx_asset_text_track_segments_track (track_id, sequence_no)` → il secondo è identico al primo (2,7 MB).
  - `asset_locations_asset_id_location_kind_key (asset_id, location_kind)` rende ridondante `idx_asset_locations_asset (asset_id)` (1,28 MB); `idx_asset_locations_primary (asset_id) WHERE is_primary=1` è un parziale utile, ma con il vincolo uniq che copre già `asset_id` in prefisso va valutato.
  - `media_assets`: `idx_media_assets_created_at_ts` (btree 1,9 MB) e `idx_media_assets_created_at_ts_brin` (BRIN 24 KB) sulla stessa colonna, entrambi 0 scan (dopo ticket 07 la colonna diventa la sorgente tipizzata: mantenerne uno solo).
  - `asset_text_track_segments_pkey` (2,7 MB) 0 scan: il PK serve per l'identità, non droppare senza redesign.
  - `processing_metrics`: 761 MB di indici su 415 MB di heap; `processing_metrics_pkey` 33 MB, `idx_processing_metrics_unique` uniq, `idx_processing_metrics_job (job_id, metric_name)`. Dopo la retention (ticket 05) fare `REINDEX` per restituire spazio.
- Indici HNSW `idx_media_embeddings_text_hnsw` e `idx_media_embeddings_visual_hnsw`: il visual è su 0 righe (nessun embedding visual), il text è l'indice ANN di produzione. **Non droppare**: il valore 0 di `idx_scan` può dipendere dalle statistiche azzerate o da query che usano seq scan su tabelle piccole; verificare con `EXPLAIN` su una query reale.
- `pg_stat_user_tables`: `outbox_events` ha 178.827 seq_scan e 286.006 idx_scan; `asset_text_track_segments` 0 seq scan.

**Impatto:** indici duplicati rallentano INSERT/UPDATE/DELETE e consumano 4–5 MB certi; gli altri 82 MB vanno verificati prima di tagliare; `processing_metrics` paga 761 MB di indici per 1,5M righe non potate.

---

## Causa radice

`migrations/postgres/018_duplicate_index_cleanup.sql` ha fatto pulizia una volta, ma nuove migrazioni (007/020/035 ecc.) hanno aggiunto indici senza un controllo di duplicazione; manca un audit periodico dell'uso.

---

## Soluzione completa, file per file

### 1. Drop sicuro dei duplicati esatti — migrazione `029_media_index_hygiene.sql`

```sql
-- 029_media_index_hygiene.sql
-- Drop di indici ridondanti accertati (2026-12-23). CONCURRENTLY per non
-- bloccare le scritture; IF EXISTS per idempotenza.
DROP INDEX CONCURRENTLY IF EXISTS idx_asset_text_track_segments_track;
DROP INDEX CONCURRENTLY IF EXISTS idx_asset_locations_asset;
DROP INDEX CONCURRENTLY IF EXISTS idx_media_assets_created_at_ts_brin;
```

Note:
- `CONCURRENTLY` non può girare dentro una transazione: il runner `RunMediaMigrations` applica il DDL con `db.ExecContext` (autocommit) → ok, ma **non** deve essere avvolto in `BEGIN`. Verificare `internal/platform/postgres/mediaops/migrate.go` (`db.ExecContext` diretto, nessuna tx) — è già così. Aggiungere al runner un test che sql contiene `CONCURRENTLY`? No: documentare che 029 va eseguita fuori transazione.
- Registrare `029` in `migrations/postgres/embed_ddl.go`.

Verifica che il vincolo uniq esista davvero:
`SELECT indexname, indexdef FROM pg_indexes WHERE tablename='asset_text_track_segments';`

### 2. Procedura per i 48 indici con `idx_scan=0` (non droppare a priori)

1. Azzerare le statistiche in un momento di traffico normale:
   `SELECT pg_stat_reset();` (o `pg_stat_reset_single_table_counters` per tabella).
2. Dopo **30 giorni** (o dopo un ciclo completo di render/ingest), esportare:

```sql
SELECT s.relname AS table, s.indexrelid::regclass AS index,
       pg_size_pretty(pg_relation_size(s.indexrelid)) AS size,
       s.idx_scan, x.indisunique, x.indisprimary
FROM pg_stat_user_indexes s
JOIN pg_index x ON x.indexrelid = s.indexrelid
WHERE s.idx_scan = 0
ORDER BY pg_relation_size(s.indexrelid) DESC;
```

3. Escludere: PK (`indisprimary`), unique (`indisunique`), indici di vincolo FK, indici HNSW/GIN di ricerca.
4. Per i rimanenti candidati: `EXPLAIN (ANALYZE, BUFFERS)` sulle query applicative che filtrano quelle colonne; solo se nessuna li usa, droppare con `DROP INDEX CONCURRENTLY`.
5. Registrare ogni drop in una nuova migrazione numerata (030, 031, …) e in `docs/operations/database-tuning.md`.

Script di report: `scripts/db-index-review.sh` che esegue la query e salva `data/observability/index-review-<date>.json`.

### 3. Bloat / REINDEX

Dopo la retention del ticket 05 e del ticket 07, eseguire in finestra:

```sql
-- stima bloat con pgstattuple (estensione già installata)
SELECT * FROM pgstattuple('processing_metrics');
SELECT * FROM pgstattuple('media_assets');
-- ricostruzione concorrente degli indici più gonfi
REINDEX INDEX CONCURRENTLY processing_metrics_pkey;
REINDEX INDEX CONCURRENTLY idx_processing_metrics_unique;
REINDEX INDEX CONCURRENTLY idx_processing_metrics_job;
```

Aggiungere in `mediaops/doctor.go` una stima del bloat (`pgstattuple` o query `pg_stat_user_tables.n_dead_tup`) e un warning sopra soglia.

### 4. Sorveglianza

- Aggiungere in `admin db doctor` il check "indici duplicati" (query su `pg_index` con stessa `indkey`/`indpred`/`indclass`, come già fatto in `migrations/postgres/018_duplicate_index_cleanup.sql`).
- Nel report periodico delle performance includere il numero di indici `idx_scan=0` e la loro dimensione.

---

## Verifica

```sql
-- dopo 029: i tre indici non esistono
SELECT indexname FROM pg_indexes WHERE indexname IN
 ('idx_asset_text_track_segments_track','idx_asset_locations_asset','idx_media_assets_created_at_ts_brin');
-- nuova migrazione registrata (con ledger ticket 02)
SELECT version, filename FROM media_schema_migrations WHERE version = 29;
-- conteggio indici e spazio
SELECT count(*), pg_size_pretty(sum(pg_relation_size(indexrelid))) FROM pg_stat_user_indexes;
```

Test: `go test ./internal/platform/postgres/media/...` (incl. `hnsw_indexes_test.go`), e verifica piano di una query ANN con `EXPLAIN` (l'indice HNSW deve essere usato).

## Rollback

Ricreare gli indici droppati con le definizioni in `migrations/postgres/007`, `013`, `004` (o dall'output di `pg_get_indexdef` salvato prima del drop). Conservare l'output pre-drop in `docs/operations/`.

## Esito implementazione (2026-12-23)

migrazione 029 applicata (idx_asset_text_track_segments_track, idx_asset_locations_asset, idx_media_assets_created_at_ts_brin rimossi); indici 023/036 creati; script db-index-review.sh aggiunto. Controllo bloat in doctor non aggiunto.
