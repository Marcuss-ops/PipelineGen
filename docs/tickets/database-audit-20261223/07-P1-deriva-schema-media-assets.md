# 07 · P1 · Deriva schema `media_assets`: timestamp doppi e colonne embedding legacy

**Stato:** CHIUSO · 2026-12-23
**Area:** `migrations/postgres/`, `internal/platform/postgres/media/{committer,writer,mutations,media_repository,aux_ports}.go`, `cmd/admin/internal/backfill/`
**Evidenza (query live 2026-12-23):**
- `media_assets` ha **95 colonne**. Doppia rappresentazione dei timestamp: `created_at TEXT` + `created_at_ts TIMESTAMPTZ` (idem `updated_at`, `index_state_updated_at`, `enrich_state_updated_at`, `discovered_at`).
  - `created_at` valorizzato ma `created_at_ts` NULL: **762 righe** su 56.049.
  - `created_at` e `created_at_ts` discordanti: **142 righe**.
- 35 colonne temporali sono ancora `TEXT` in 16 tabelle (`asset_locations`, `asset_processing`, `asset_renditions`, `asset_text_tracks`, `asset_versions`, `clip_folders`, `clip_render_cache`, `clip_render_chunk_cache`, `localized_render_reuse`, `media_asset_features`, `media_asset_sources`, `media_assets`, `media_embedding_families`, `media_embeddings`, `outbox_events`, `registry_events`).
- **Colonne embedding legacy duplicate** in `media_assets`:
  - `embedding_json` valorizzato su **55.648** righe
  - `transcript_embedding` **55.578**
  - `visual_embedding` **55.573**
  - `audio_embedding` **56.052**
  - La tabella SSOT `media_embeddings` ha **54.517** righe (solo `text`, modello `intfloat/multilingual-e5-base`, PK `(asset_id, embedding_type, model_id)`).
  - L'heap di `media_assets` è 144 MB: gran parte sono queste colonne di testo/JSON.

**Impatto:** due fonti di verità per gli stessi fatti (timestamp ed embedding), query che leggono la colonna sbagliata, 762+142 righe con metadati temporali incoerenti (ordinamenti/retention errati), ~100 MB di duplicazione, e il rischio che un drop futuro perda embedding mai backfillati.

---

## Causa radice

Le migrazioni 004 (timestamptz expand) hanno aggiunto le colonne `_ts` in modalità "expand" senza mai eseguire la fase "contract" (drop dei TEXT). Il backfill ha lasciato 762 righe senza `_ts` e 142 con valore divergente. Le colonne embedding legacy sono ancora il target di scrittura di `committer.go`/`writer.go`/`mutations.go` e non sono state droppate dopo l'introduzione di `media_embeddings`.

---

## Soluzione completa, file per file

### Parte A — timestamp: convergenza e contract

#### 1. Validazione preventiva dei valori TEXT

Prima di qualunque cast:

```sql
-- righe con created_at non parsabile (atteso 0; se >0 correggerle a mano)
SELECT id, created_at FROM media_assets
WHERE created_at IS NOT NULL AND created_at <> ''
  AND created_at !~ '^\d{4}-\d{2}-\d{2}[T ]\d{2}:\d{2}:\d{2}';
```

Idem per `updated_at`, `discovered_at`, `index_state_updated_at`, `enrich_state_updated_at` e per le altre 14 tabelle (generalizzare con una query su `information_schema.columns`).

#### 2. Migrazione `025_media_timestamps_converge.sql`

```sql
-- 025_media_timestamps_converge.sql — fase CONTRACT dei timestamp media.
-- 1) backfill dei *_ts mancanti dal TEXT; 2) riallineamento dei mismatch;
-- 3) NOT NULL + default now() su hot columns; 4) trigger di sincronizzazione
-- durante la transizione (rimosso in 026 insieme alle colonne TEXT).
DO $$
DECLARE
    t text;
    cols text[] := ARRAY[
        'created_at','updated_at','discovered_at',
        'index_state_updated_at','enrich_state_updated_at'
    ];
    c text;
BEGIN
    FOREACH t IN ARRAY ARRAY[
        'media_assets','asset_locations','asset_processing','asset_renditions',
        'asset_text_tracks','asset_versions','clip_folders','clip_render_cache',
        'clip_render_chunk_cache','localized_render_reuse','media_asset_features',
        'media_asset_sources'
    ] LOOP
        FOREACH c IN ARRAY cols LOOP
            -- solo se esistono sia la colonna TEXT sia la gemella _ts
            IF EXISTS (SELECT 1 FROM information_schema.columns
                       WHERE table_name=t AND column_name=c) THEN
                EXECUTE format(
                    'UPDATE %I SET %I = NULLIF(%I, '''')::timestamptz
                     WHERE %I IS NULL AND %I IS NOT NULL AND %I <> ''''',
                    t, c||'_ts', c, c||'_ts', c, c);
                EXECUTE format(
                    'UPDATE %I SET %I = NULLIF(%I, '''')::timestamptz
                     WHERE %I IS NOT NULL AND %I IS NOT NULL AND %I <> '''' AND %I <> %I::timestamptz',
                    t, c||'_ts', c, c||'_ts', c, c, c||'_ts', c);
            END IF;
        END LOOP;
    END LOOP;
END $$;
```

Seguono:

```sql
-- media_assets.created_at_ts/updated_at_ts sono la sorgente tipizzata: NOT NULL
UPDATE media_assets SET created_at_ts = now() WHERE created_at_ts IS NULL;
UPDATE media_assets SET updated_at_ts = COALESCE(updated_at_ts, created_at_ts, now()) WHERE updated_at_ts IS NULL;
ALTER TABLE media_assets
    ALTER COLUMN created_at_ts SET DEFAULT now(),
    ALTER COLUMN created_at_ts SET NOT NULL,
    ALTER COLUMN updated_at_ts SET DEFAULT now(),
    ALTER COLUMN updated_at_ts SET NOT NULL;

-- Trigger anti-drift: qualunque INSERT/UPDATE che scriva il TEXT legacy
-- riallinea automaticamente la colonna _ts (finché il TEXT esiste).
CREATE OR REPLACE FUNCTION media_assets_sync_ts() RETURNS trigger AS $$
BEGIN
    NEW.created_at_ts := COALESCE(NULLIF(NEW.created_at, '')::timestamptz, NEW.created_at_ts, now());
    NEW.updated_at_ts := COALESCE(NULLIF(NEW.updated_at, '')::timestamptz, NEW.updated_at_ts, now());
    RETURN NEW;
END $$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_media_assets_sync_ts ON media_assets;
CREATE TRIGGER trg_media_assets_sync_ts
    BEFORE INSERT OR UPDATE ON media_assets
    FOR EACH ROW EXECUTE FUNCTION media_assets_sync_ts();
```

Registrare `025` in `migrations/postgres/embed_ddl.go` (`MediaSelfBootstrapMigrations` + `go:embed`); con ticket 02 entra nel ledger.

#### 3. Codice: leggere/scrivere solo `_ts`

File da aggiornare (sostituire le colonne TEXT con le gemelle `_ts` nelle query e nei parametri, passando `time.Time` invece di stringhe RFC3339):

- `internal/platform/postgres/media/committer.go:245-290`: l'upsert scrive `created_at/updated_at` TEXT e `created_at_ts/updated_at_ts`; mantenere solo `_ts` e i parametri `time.Now().UTC()`.
- `internal/platform/postgres/media/writer.go:419`: `INSERT ... created_at_ts, updated_at_ts` (rimuovere i TEXT).
- `internal/platform/postgres/media/media_repository.go:581` e `:209` (letture): usare `created_at_ts`/`updated_at_ts`; ordinamenti e filtri su `_ts`.
- `internal/platform/postgres/media/mutations.go:72-87`: le `UPDATE ... updated_at = $2, updated_at_ts = NULLIF($2,'')::timestamptz` passano a `updated_at_ts = $2` con `$2 time.Time`.
- `internal/platform/postgres/media/aux_ports.go:77`, `mutations.go:370,410`: stesse modifiche per `asset_locations`.
- `internal/platform/postgres/media/outbox.go:141-148`: già scrive entrambe; dopo la fase contract (026) scriverà solo `_ts`.
- Aggiungere in `internal/platform/postgres/media/` una costante/helper unico `func mediaTimestamp(t time.Time) time.Time { return t.UTC() }` per evitare nuovi usi di `Format(time.RFC3339)` sulle colonne `_ts`.

#### 4. Migrazione `026_media_timestamps_drop_text.sql` (dopo il deploy del codice)

```sql
-- 026 — phase CONTRACT: rimuove le colonne TEXT legacy ormai non lette.
DROP TRIGGER IF EXISTS trg_media_assets_sync_ts ON media_assets;
ALTER TABLE media_assets
    DROP COLUMN created_at,
    DROP COLUMN updated_at,
    DROP COLUMN discovered_at,
    DROP COLUMN index_state_updated_at,
    DROP COLUMN enrich_state_updated_at;
-- ripetere per le altre tabelle dopo aver verificato i lettori con grep
```

Prima del drop: `grep -rn "created_at\b" internal/platform/postgres/media` e verificare che nessuna query usi più le colonne TEXT; i test live (`TEST_POSTGRES_DSN`) sono il gate.

### Parte B — colonne embedding legacy: backfill e drop

#### 1. Verifica copertura di `media_embeddings`

```sql
-- asset con embedding legacy ma senza riga in media_embeddings
SELECT count(*) FROM media_assets a
WHERE COALESCE(a.embedding_json,'') NOT IN ('','[]')
  AND NOT EXISTS (SELECT 1 FROM media_embeddings e
                  WHERE e.asset_id=a.id AND e.embedding_type='text');
-- atteso ~1131 (55.648 legacy - 54.517 media_embeddings)
```

#### 2. Backfill canonico prima del drop

Il backfill esiste già e scrive nel percorso ufficiale (`media_embeddings` via outbox/indexing):

```bash
cd refactored
source scripts/lib/dotenv.sh && load_dotenv_missing .env
./bin/admin backfill-asset-embeddings                 # dry-run: conta i mancanti
./bin/admin backfill-asset-embeddings --apply --progress=100 --checkpoint=/tmp/bf-emb.json
# ripetere --resume finché il dry-run non riporta 0 mancanti
```

Il backfill usa `internal/platform/postgres/media/backfill/embedding_backfill_readers.go` che ancora legge `m.embedding_json`, `m.transcript_embedding`, `m.visual_embedding`, `m.audio_embedding` (righe 96-98, 163-165). Va aggiornato **prima** del drop per leggere `media_embeddings` (o per escludere gli asset già coperti):

```go
// embedding_backfill_readers.go: sostituire embeddingPresenceExpr("m.transcript_embedding")
// con un EXISTS su media_embeddings per (asset_id, embedding_type):
//   EXISTS (SELECT 1 FROM media_embeddings e WHERE e.asset_id = m.id AND e.embedding_type = 'text' AND e.model_id = $model)
```

#### 3. Codice: smettere di scrivere le colonne legacy

- `internal/platform/postgres/media/writer.go:145-147`: rimuovere `addString("embedding_json", ...)`, `addString("visual_embedding", ...)`, `addString("transcript_embedding", ...)`.
- `internal/platform/postgres/media/mutations.go:72-87`: `UpdateMediaAssetEmbeddingJSON` / `TranscriptEmbedding` / `VisualEmbedding` / `AudioEmbedding` devono scrivere in `media_embeddings` (via `UpsertEmbedding`/committer) e non fare `UPDATE media_assets SET embedding_json ...`. Se qualche chiamante usa ancora queste funzioni, migrarlo; poi eliminarle.
- `internal/platform/sqlite/assets/imagesregistry/clips_repository.go:20,32-33` legge le colonne legacy dalla copia SQLite: verificare il percorso post-cutover (la SSOT è PG; se è codice legacy da ritirare, aggiungerlo alla lista di dead code in un ticket separato).

#### 4. Migrazione `027_media_drop_legacy_embedding_columns.sql`

Solo dopo che il dry-run del backfill dà 0 e che le scritture legacy sono rimosse:

```sql
ALTER TABLE media_assets
    DROP COLUMN embedding_json,
    DROP COLUMN transcript_embedding,
    DROP COLUMN visual_embedding,
    DROP COLUMN audio_embedding;
```

Effetto atteso: heap di `media_assets` ridotto di ~80-100 MB (verificare con `pg_total_relation_size` prima/dopo e `VACUUM (ANALYZE) media_assets`).

---

## Verifica

```sql
-- A
SELECT count(*) FROM media_assets WHERE created_at_ts IS NULL;              -- 0
SELECT count(*) FROM media_assets
 WHERE created_at IS NOT NULL AND created_at<>'' AND created_at_ts <> created_at::timestamptz; -- 0
-- B
SELECT count(*) FROM media_assets a
WHERE NOT EXISTS (SELECT 1 FROM media_embeddings e WHERE e.asset_id=a.id AND e.embedding_type='text'); -- atteso 0 (o solo asset senza testo)
SELECT column_name FROM information_schema.columns
 WHERE table_name='media_assets' AND column_name IN ('embedding_json','transcript_embedding','visual_embedding','audio_embedding'); -- 0 righe dopo 027
```

Test: `go test ./internal/platform/postgres/media/...` con `TEST_POSTGRES_DSN`, più un test che inserisce un asset, aggiorna solo il TEXT legacy (finché 026 non è applicata) e verifica che `_ts` sia coerente.

## Rollback

- 025/026: mantenere una copia delle colonne TEXT prima del drop (`CREATE TABLE media_assets_ts_backup AS SELECT id, created_at, updated_at, ... FROM media_assets`) per 30 giorni; ripristinabili con `UPDATE`.
- 027: ripristinare da backup del ticket 01 se emergesse una lettura non prevista; in alternativa `ALTER TABLE media_assets ADD COLUMN ...` e rilanciare il backfill inverso (non consigliato: la SSOT è `media_embeddings`).

## Esito implementazione (2026-12-23)

025 applicata (backfill `_ts`, NOT NULL, default, trigger sync → 0 NULL e 0 mismatch) e 027 applicata (colonne embedding legacy rimosse, `PersistEmbeddingJSON` ora scrive `media_embeddings`).

**Follow-up 026 completato — fase CONTRACT (2026-12-23):**
- Nuova migrazione `migrations/postgres/026_media_timestamps_drop_text.sql`, registrata in `embed_ddl.go` (versione 26) e applicata live: ledger `media_schema_migrations` = 26.
- Rimosse 17 colonne TEXT con mirror `_ts`: `media_assets` (`created_at`, `updated_at`, `discovered_at`, `index_state_updated_at`, `enrich_state_updated_at`), `asset_locations` (created/updated), `outbox_events` (created/updated/next_attempt/lease_expiry/completed), `asset_processing` (started/completed), `asset_versions.created_at`, `clip_folders` (created/updated).
- Convertite in place a TIMESTAMPTZ altre 17 colonne: `media_assets.deleted_at/expires_at/last_used_at`, `asset_processing.created_at/updated_at`, `asset_text_tracks.created_at/updated_at`, `asset_renditions.created_at/updated_at`, `registry_events.created_at`, `media_asset_sources.discovered_at`, `clip_render_cache.created_at`, `clip_render_chunk_cache.created_at`, `localized_render_reuse.created_at`, `media_asset_features.analyzed_at`, `media_embedding_families.created_at`, `media_embeddings.created_at`.
- `media_assets.start_time` / `end_time` restano TEXT: sono stringhe della finestra YouTube, non timestamp.
- Rimosso il trigger/funzione temporanei `trg_media_assets_sync_ts` / `media_assets_sync_ts`; rimosso il gate archcheck `percheck_pg_dual_write_contract` e gli helper `TimestampExpr`/`TSCastExpr` (sunset previsto da 004).
- Refactor completo di lettori/scrittori: `internal/platform/postgres/media` (committer, writer, mutations, outbox, lease, repository, searcher, enrich_state_store, registry, text tracks, vector surfaces, image reader, lister, backfill, search/operator inventory), `internal/platform/postgres/{cliprender,localizationreuse,mediaops}`, `internal/capabilities/assets/finalizer`, `cmd/admin` (verify-clip-folders, replay outbox, reconcile drive identities, import manifest) e fixture di test.
- `admin db verify-clip-folders` confronta il timestamp PG normalizzato con il testo SQLite; il backfill SQLite→PostgreSQL normalizza i TIMESTAMPTZ legacy (`''` → NULL / RFC3339 → UTC) e il bootstrap `clip_folders` è no-op quando la tabella ha già lo schema contratto.
- Live: restano solo `media_assets.start_time/end_time` come colonne TEXT `*_time`; 0 NULL su `created_at_ts`/`updated_at_ts`; conteggi invariati (`media_assets` 56.571, `media_embeddings` 55.056, `asset_text_tracks` 19.375, `clip_folders` 1.613, `outbox_events` 60.986, `registry_events` 38.461); 39/39 CHECK+FK validate; `admin db quality` exit 0; `verify-clip-folders` 1613=1613 zero drift; `admin db doctor` exit 0; suite `media`, `media/backfill`, `cliprender`, `mediaops`, `migrations/postgres` verdi; 026 riapplicata sul DB di test è idempotente. Backup pre-migrazione: `/var/backups/pipelinegen/postgres/pipelinegen_media-20261223T135313Z.dump`.
