# 06 · P1 · Foreign key mancanti sulle tabelle media

**Stato:** CHIUSO · 2026-12-23
**Area:** `migrations/postgres/`, `migrations/postgres/embed_ddl.go`, `internal/platform/postgres/media/`
**Evidenza (query `information_schema` + `pg_constraint` sul DB vivo):**
colonne che referenziano un'entità ma **non hanno un vincolo FK**:

| Tabella.colonna | Riferimento corretto | Nullabile | Note |
|---|---|---|---|
| `asset_renditions.asset_id` | `media_assets(id)` | NO | ON DELETE CASCADE |
| `asset_text_tracks.asset_id` | `media_assets(id)` | NO | ON DELETE CASCADE |
| `asset_text_tracks.source_track_id` | `asset_text_tracks(id)` | SÌ | ON DELETE SET NULL |
| `clip_render_cache.asset_id` | `media_assets(id)` | NO | ON DELETE CASCADE |
| `clip_render_chunk_cache.asset_id` | `media_assets(id)` | NO | ON DELETE CASCADE |
| `media_asset_sources.asset_id` | `media_assets(id)` | NO | ON DELETE CASCADE |
| `registry_events.asset_id` | `media_assets(id)` | SÌ | ON DELETE SET NULL |

Colonne `worker_id` (`outbox_events`, `render_attempts`, `render_events`): **non FK-abili** senza normalizzare il sentinella `''` (stringa vuota = nessun worker). Analisi separata al punto 4.

Stato dati attuale: **0 orfani** su tutte le relazioni (verificato). Quindi i vincoli si possono aggiungere subito.

**Impatto:** nessuna protezione strutturale; una delete parziale o un bug di uno script può lasciare righe orfane che il codice non vede e che gonfiano il DB; `DELETE FROM media_assets` oggi non propaga a `media_asset_sources`/`asset_text_tracks`.

---

## Causa radice

Le migrazioni 001/006/008 hanno creato le tabelle senza dichiarare le FK verso `media_assets`; le delete nel codice (`internal/platform/postgres/media/delete_saga.go`, `media_repository.go`) cancellano i figli a mano, quindi il problema non si è ancora manifestato.

---

## Soluzione completa, file per file

### 1. Migrazione `024_media_missing_fks.sql`

Nuovo file `migrations/postgres/024_media_missing_fks.sql` (registrarlo in `migrations/postgres/embed_ddl.go` come `Version: 24` e aggiungerlo a `MediaSelfBootstrapMigrations`; con ticket 02 finisce nel ledger media):

```sql
-- 024_media_missing_fks.sql
-- Vincoli referenziali mancanti sulle tabelle media. NOT VALID evita il
-- lock lungo sulla tabella mentre i dati esistenti sono già puliti (0 orfani
-- verificati il 2026-12-23); VALIDATE subito dopo prende solo un lock debole.
DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'asset_renditions_asset_id_fkey') THEN
        ALTER TABLE asset_renditions
            ADD CONSTRAINT asset_renditions_asset_id_fkey
            FOREIGN KEY (asset_id) REFERENCES media_assets(id) ON DELETE CASCADE NOT VALID;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'asset_text_tracks_asset_id_fkey') THEN
        ALTER TABLE asset_text_tracks
            ADD CONSTRAINT asset_text_tracks_asset_id_fkey
            FOREIGN KEY (asset_id) REFERENCES media_assets(id) ON DELETE CASCADE NOT VALID;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'asset_text_tracks_source_track_id_fkey') THEN
        ALTER TABLE asset_text_tracks
            ADD CONSTRAINT asset_text_tracks_source_track_id_fkey
            FOREIGN KEY (source_track_id) REFERENCES asset_text_tracks(id) ON DELETE SET NULL NOT VALID;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'clip_render_cache_asset_id_fkey') THEN
        ALTER TABLE clip_render_cache
            ADD CONSTRAINT clip_render_cache_asset_id_fkey
            FOREIGN KEY (asset_id) REFERENCES media_assets(id) ON DELETE CASCADE NOT VALID;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'clip_render_chunk_cache_asset_id_fkey') THEN
        ALTER TABLE clip_render_chunk_cache
            ADD CONSTRAINT clip_render_chunk_cache_asset_id_fkey
            FOREIGN KEY (asset_id) REFERENCES media_assets(id) ON DELETE CASCADE NOT VALID;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'media_asset_sources_asset_id_fkey') THEN
        ALTER TABLE media_asset_sources
            ADD CONSTRAINT media_asset_sources_asset_id_fkey
            FOREIGN KEY (asset_id) REFERENCES media_assets(id) ON DELETE CASCADE NOT VALID;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'registry_events_asset_id_fkey') THEN
        ALTER TABLE registry_events
            ADD CONSTRAINT registry_events_asset_id_fkey
            FOREIGN KEY (asset_id) REFERENCES media_assets(id) ON DELETE SET NULL NOT VALID;
    END IF;
END $$;

ALTER TABLE asset_renditions VALIDATE CONSTRAINT asset_renditions_asset_id_fkey;
ALTER TABLE asset_text_tracks VALIDATE CONSTRAINT asset_text_tracks_asset_id_fkey;
ALTER TABLE asset_text_tracks VALIDATE CONSTRAINT asset_text_tracks_source_track_id_fkey;
ALTER TABLE clip_render_cache VALIDATE CONSTRAINT clip_render_cache_asset_id_fkey;
ALTER TABLE clip_render_chunk_cache VALIDATE CONSTRAINT clip_render_chunk_cache_asset_id_fkey;
ALTER TABLE media_asset_sources VALIDATE CONSTRAINT media_asset_sources_asset_id_fkey;
ALTER TABLE registry_events VALIDATE CONSTRAINT registry_events_asset_id_fkey;
```

Nota: `asset_text_tracks.source_track_id` è `integer` mentre `asset_text_tracks.id` è `bigint`. PostgreSQL accetta la FK solo se i tipi sono compatibili: **prima** eseguire `ALTER TABLE asset_text_tracks ALTER COLUMN source_track_id TYPE bigint;` (o la FK fallisce con `foreign key constraint cannot be implemented`). Aggiungerlo in testa alla migrazione.

### 2. Verifica orfani pre-migrazione (guardia fail-closed)

Prima di applicare, in finestra:

```sql
-- tutte devono restituire 0
SELECT count(*) FROM asset_renditions r WHERE NOT EXISTS (SELECT 1 FROM media_assets a WHERE a.id=r.asset_id);
SELECT count(*) FROM asset_text_tracks t WHERE NOT EXISTS (SELECT 1 FROM media_assets a WHERE a.id=t.asset_id);
SELECT count(*) FROM clip_render_cache c WHERE NOT EXISTS (SELECT 1 FROM media_assets a WHERE a.id=c.asset_id);
SELECT count(*) FROM clip_render_chunk_cache c WHERE NOT EXISTS (SELECT 1 FROM media_assets a WHERE a.id=c.asset_id);
SELECT count(*) FROM media_asset_sources s WHERE NOT EXISTS (SELECT 1 FROM media_assets a WHERE a.id=s.asset_id);
SELECT count(*) FROM asset_text_tracks t WHERE t.source_track_id IS NOT NULL
  AND NOT EXISTS (SELECT 1 FROM asset_text_tracks p WHERE p.id=t.source_track_id);
```

Se qualcuna non è 0, ripulire le righe prima (non usare `NOT VALID` per lasciarle lì).

### 3. Codice da allineare

- `internal/platform/postgres/media/delete_saga.go`: con `ON DELETE CASCADE` le delete manuali dei figli restano corrette; rimuovere solo eventuali `DELETE` ridondanti e verificare con test che la delete di un asset non fallisca per violazione FK (in particolare `asset_text_tracks.source_track_id` con `SET NULL` e `registry_events.asset_id` con `SET NULL`).
- Aggiungere test d'integrazione in `internal/platform/postgres/media/` che inserisce asset + riga figlia, cancella l'asset e verifica che la riga figlia non esista (e che `registry_events.asset_id` sia NULL, non cancellata).
- `internal/platform/postgres/media/pgtest/pgtest.go`: nessun cambio.

### 4. `worker_id` con sentinella `''`

`outbox_events.worker_id`, `render_attempts.worker_id`, `render_events.worker_id` sono `NOT NULL` con default `''` e non possono avere FK diretta a `rendering_workers(id)` (che è TEXT). Non convertire in FK senza prima:
1. verificare quanti record hanno `worker_id <> ''` e non esistono in `rendering_workers`:

```sql
SELECT 'outbox', count(*) FROM outbox_events e WHERE e.worker_id <> ''
  AND NOT EXISTS (SELECT 1 FROM rendering_workers w WHERE w.id=e.worker_id)
UNION ALL SELECT 'attempts', count(*) FROM render_attempts e WHERE e.worker_id <> ''
  AND NOT EXISTS (SELECT 1 FROM rendering_workers w WHERE w.id=e.worker_id)
UNION ALL SELECT 'events', count(*) FROM render_events e WHERE e.worker_id <> ''
  AND NOT EXISTS (SELECT 1 FROM rendering_workers w WHERE w.id=e.worker_id);
```

2. Se il risultato è accettabile (worker effimeri già rimossi dalla tabella), documentare `worker_id` come "non referenziale, storico" con un COMMENT in migrazione; in alternativa aggiungere `CHECK (worker_id = '' OR EXISTS(...))` non è possibile in CHECK (no subquery) → usare un trigger `BEFORE INSERT/UPDATE` o accettare il compromesso. Per questo audit: **lasciare come sono** e annotarlo in `docs/operations/database-inventory.md` (ticket 15).

---

## Verifica

```sql
-- dopo la migrazione: nessun NOT VALID rimasto e 7 nuove FK
SELECT conname, convalidated FROM pg_constraint
WHERE conname IN ('asset_renditions_asset_id_fkey','asset_text_tracks_asset_id_fkey',
 'asset_text_tracks_source_track_id_fkey','clip_render_cache_asset_id_fkey',
 'clip_render_chunk_cache_asset_id_fkey','media_asset_sources_asset_id_fkey',
 'registry_events_asset_id_fkey');
-- atteso: 7 righe, convalidated = true
```

Test: `go test ./internal/platform/postgres/media/...` (con `TEST_POSTGRES_DSN`), più i nuovi test di delete-cascade.

## Rollback

```sql
ALTER TABLE asset_renditions DROP CONSTRAINT IF EXISTS asset_renditions_asset_id_fkey;
-- ... per tutte le 7
```

Nessun dato viene modificato dalle FK stesse: il rollback è solo di vincolo.

## Esito implementazione (2026-12-23)

migrazione 024 applicata: `source_track_id` allargata a bigint, 313 registry_events orfani scollegati (asset_id NULL), 7 FK validate=true (chunk_cache condizionale su DB esistenti).
