-- 025_media_timestamps_converge.sql
-- TIMESTAMPTZ convergence (audit 2026-12-23, ticket 07).
-- 1) For every (TEXT column, matching *_ts TIMESTAMPTZ mirror) pair that
--    exists, backfill missing mirrors and realign drifted values from the
--    TEXT source (still the write-through source until 026 contract).
-- 2) media_assets.created_at_ts / updated_at_ts become NOT NULL with now()
--    defaults.
-- 3) A trigger keeps the mirror coherent while both representations exist:
--    a changed TEXT sibling updates the mirror, an explicit *_ts write is
--    never clobbered when TEXT did not change.

DO $$
DECLARE
    t text;
    c text;
BEGIN
    FOREACH t IN ARRAY ARRAY[
        'asset_locations','asset_versions','clip_folders','media_assets','outbox_events'
    ] LOOP
        FOREACH c IN ARRAY ARRAY[
            'created_at','updated_at','discovered_at',
            'index_state_updated_at','enrich_state_updated_at'
        ] LOOP
            IF EXISTS (
                SELECT 1 FROM information_schema.columns
                WHERE table_schema='public' AND table_name=t AND column_name=c AND data_type='text'
            ) AND EXISTS (
                SELECT 1 FROM information_schema.columns
                WHERE table_schema='public' AND table_name=t AND column_name=c||'_ts' AND data_type='timestamp with time zone'
            ) THEN
                EXECUTE format(
                    'UPDATE %I SET %I = NULLIF(%I, '''')::timestamptz
                     WHERE %I IS NOT NULL AND %I <> ''''
                       AND (%I IS NULL OR %I IS DISTINCT FROM NULLIF(%I, '''')::timestamptz)',
                    t, c||'_ts', c, c, c, c||'_ts', c||'_ts', c);
            END IF;
        END LOOP;
    END LOOP;
END $$;

UPDATE media_assets
   SET created_at_ts = COALESCE(created_at_ts, NULLIF(created_at, '')::timestamptz, now())
 WHERE created_at_ts IS NULL;
UPDATE media_assets
   SET updated_at_ts = COALESCE(updated_at_ts, NULLIF(updated_at, '')::timestamptz, created_at_ts, now())
 WHERE updated_at_ts IS NULL;

ALTER TABLE media_assets
    ALTER COLUMN created_at_ts SET DEFAULT now(),
    ALTER COLUMN created_at_ts SET NOT NULL,
    ALTER COLUMN updated_at_ts SET DEFAULT now(),
    ALTER COLUMN updated_at_ts SET NOT NULL;

CREATE OR REPLACE FUNCTION media_assets_sync_ts() RETURNS trigger AS $$
BEGIN
    IF TG_OP = 'INSERT' THEN
        IF NEW.created_at_ts IS NULL THEN
            NEW.created_at_ts := COALESCE(NULLIF(NEW.created_at, '')::timestamptz, now());
        END IF;
        IF NEW.updated_at_ts IS NULL THEN
            NEW.updated_at_ts := COALESCE(NULLIF(NEW.updated_at, '')::timestamptz, NEW.created_at_ts, now());
        END IF;
    ELSE
        IF NEW.created_at IS DISTINCT FROM OLD.created_at AND NULLIF(NEW.created_at, '') IS NOT NULL THEN
            NEW.created_at_ts := NEW.created_at::timestamptz;
        ELSIF NEW.created_at_ts IS NULL THEN
            NEW.created_at_ts := COALESCE(NULLIF(NEW.created_at, '')::timestamptz, OLD.created_at_ts, now());
        END IF;
        IF NEW.updated_at IS DISTINCT FROM OLD.updated_at AND NULLIF(NEW.updated_at, '') IS NOT NULL THEN
            NEW.updated_at_ts := NEW.updated_at::timestamptz;
        ELSIF NEW.updated_at_ts IS NULL THEN
            NEW.updated_at_ts := COALESCE(NULLIF(NEW.updated_at, '')::timestamptz, OLD.updated_at_ts, now());
        END IF;
    END IF;
    RETURN NEW;
END $$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_media_assets_sync_ts ON media_assets;
CREATE TRIGGER trg_media_assets_sync_ts
    BEFORE INSERT OR UPDATE ON media_assets
    FOR EACH ROW EXECUTE FUNCTION media_assets_sync_ts();
