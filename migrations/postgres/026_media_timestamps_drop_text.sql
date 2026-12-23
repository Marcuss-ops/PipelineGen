-- 026_media_timestamps_drop_text.sql
-- TIMESTAMPTZ CONTRACT phase (audit 2026-12-23, ticket 07).
--
-- 004/006/007/008 expanded the legacy TEXT timestamps to *_ts TIMESTAMPTZ
-- mirrors; 025 backfilled and converged them. This migration retires the
-- dual representation:
--   1. final NULL-mirror backfill for the expanded pairs;
--   2. drop the media_assets sync trigger/function;
--   3. drop every legacy TEXT sibling of an existing *_ts mirror;
--   4. convert the remaining TEXT timestamp columns in place to TIMESTAMPTZ;
--   5. restore defaults/constraints and rebuild the outbox scheduling indexes
--      on the typed columns.
--
-- media_assets.start_time / end_time are YouTube window display strings, not
-- timestamps, and are intentionally left TEXT.
--
-- Idempotent: every drop/alter is guarded so re-applying on a converged
-- database is a no-op.

-- ── 1. Final null-mirror backfill before the TEXT siblings disappear ─────
-- Guarded dynamically so re-applying the migration after the TEXT columns are
-- gone is a true no-op.
DO $$
DECLARE
    spec record;
BEGIN
    FOR spec IN
        SELECT * FROM (VALUES
            ('media_assets', 'created_at'),
            ('media_assets', 'updated_at'),
            ('media_assets', 'discovered_at'),
            ('media_assets', 'index_state_updated_at'),
            ('media_assets', 'enrich_state_updated_at'),
            ('asset_locations', 'created_at'),
            ('asset_locations', 'updated_at'),
            ('outbox_events', 'created_at'),
            ('outbox_events', 'updated_at'),
            ('outbox_events', 'next_attempt_at'),
            ('outbox_events', 'lease_expiry'),
            ('outbox_events', 'completed_at'),
            ('asset_processing', 'started_at'),
            ('asset_processing', 'completed_at'),
            ('asset_versions', 'created_at'),
            ('clip_folders', 'created_at'),
            ('clip_folders', 'updated_at')
        ) AS s(tbl, col)
    LOOP
        IF EXISTS (SELECT 1 FROM information_schema.columns
                   WHERE table_schema='public' AND table_name=spec.tbl
                     AND column_name=spec.col AND data_type='text')
           AND EXISTS (SELECT 1 FROM information_schema.columns
                       WHERE table_schema='public' AND table_name=spec.tbl
                         AND column_name=spec.col||'_ts' AND data_type='timestamp with time zone') THEN
            EXECUTE format(
                'UPDATE %I SET %I = NULLIF(%I, '''')::timestamptz
                 WHERE %I IS NULL AND %I IS NOT NULL AND %I <> ''''',
                spec.tbl, spec.col||'_ts', spec.col,
                spec.col||'_ts', spec.col, spec.col);
        END IF;
    END LOOP;
END $$;

-- ── 2. Retire the temporary sync trigger before dropping its columns ─────
DROP TRIGGER IF EXISTS trg_media_assets_sync_ts ON media_assets;
DROP FUNCTION IF EXISTS media_assets_sync_ts();

-- ── 3. Drop legacy TEXT siblings that already have a *_ts mirror ─────────
ALTER TABLE media_assets
    DROP COLUMN IF EXISTS created_at,
    DROP COLUMN IF EXISTS updated_at,
    DROP COLUMN IF EXISTS discovered_at,
    DROP COLUMN IF EXISTS index_state_updated_at,
    DROP COLUMN IF EXISTS enrich_state_updated_at;

ALTER TABLE asset_locations
    DROP COLUMN IF EXISTS created_at,
    DROP COLUMN IF EXISTS updated_at;

ALTER TABLE outbox_events
    DROP COLUMN IF EXISTS created_at,
    DROP COLUMN IF EXISTS updated_at,
    DROP COLUMN IF EXISTS next_attempt_at,
    DROP COLUMN IF EXISTS lease_expiry,
    DROP COLUMN IF EXISTS completed_at;

ALTER TABLE asset_processing
    DROP COLUMN IF EXISTS started_at,
    DROP COLUMN IF EXISTS completed_at;

ALTER TABLE asset_versions
    DROP COLUMN IF EXISTS created_at;

ALTER TABLE clip_folders
    DROP COLUMN IF EXISTS created_at,
    DROP COLUMN IF EXISTS updated_at;

-- ── 4. Tighten the surviving *_ts columns ────────────────────────────────
UPDATE asset_locations SET created_at_ts = COALESCE(created_at_ts, now()) WHERE created_at_ts IS NULL;
UPDATE asset_locations SET updated_at_ts = COALESCE(updated_at_ts, now()) WHERE updated_at_ts IS NULL;
ALTER TABLE asset_locations
    ALTER COLUMN created_at_ts SET DEFAULT now(),
    ALTER COLUMN created_at_ts SET NOT NULL,
    ALTER COLUMN updated_at_ts SET DEFAULT now(),
    ALTER COLUMN updated_at_ts SET NOT NULL;

UPDATE outbox_events SET created_at_ts = COALESCE(created_at_ts, now()) WHERE created_at_ts IS NULL;
UPDATE outbox_events SET updated_at_ts = COALESCE(updated_at_ts, now()) WHERE updated_at_ts IS NULL;
ALTER TABLE outbox_events
    ALTER COLUMN created_at_ts SET DEFAULT now(),
    ALTER COLUMN created_at_ts SET NOT NULL,
    ALTER COLUMN updated_at_ts SET DEFAULT now(),
    ALTER COLUMN updated_at_ts SET NOT NULL;

UPDATE asset_versions SET created_at_ts = COALESCE(created_at_ts, now()) WHERE created_at_ts IS NULL;
ALTER TABLE asset_versions
    ALTER COLUMN created_at_ts SET DEFAULT now(),
    ALTER COLUMN created_at_ts SET NOT NULL;

UPDATE clip_folders SET created_at_ts = COALESCE(created_at_ts, now()) WHERE created_at_ts IS NULL;
UPDATE clip_folders SET updated_at_ts = COALESCE(updated_at_ts, now()) WHERE updated_at_ts IS NULL;
ALTER TABLE clip_folders
    ALTER COLUMN created_at_ts SET DEFAULT now(),
    ALTER COLUMN created_at_ts SET NOT NULL,
    ALTER COLUMN updated_at_ts SET DEFAULT now(),
    ALTER COLUMN updated_at_ts SET NOT NULL;

-- ── 5. Convert in-place the timestamp columns that had no mirror ─────────
-- Optional media_assets stamps: empty string meant "unset" -> NULL.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM information_schema.columns
               WHERE table_schema='public' AND table_name='media_assets'
                 AND column_name='deleted_at' AND data_type='text') THEN
        ALTER TABLE media_assets ALTER COLUMN deleted_at DROP DEFAULT;
        ALTER TABLE media_assets ALTER COLUMN deleted_at DROP NOT NULL;
        ALTER TABLE media_assets ALTER COLUMN deleted_at TYPE TIMESTAMPTZ USING NULLIF(deleted_at, '')::timestamptz;
    END IF;
END $$;

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM information_schema.columns
               WHERE table_schema='public' AND table_name='media_assets'
                 AND column_name='expires_at' AND data_type='text') THEN
        ALTER TABLE media_assets ALTER COLUMN expires_at DROP DEFAULT;
        ALTER TABLE media_assets ALTER COLUMN expires_at DROP NOT NULL;
        ALTER TABLE media_assets ALTER COLUMN expires_at TYPE TIMESTAMPTZ USING NULLIF(expires_at, '')::timestamptz;
    END IF;
END $$;

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM information_schema.columns
               WHERE table_schema='public' AND table_name='media_assets'
                 AND column_name='last_used_at' AND data_type='text') THEN
        ALTER TABLE media_assets ALTER COLUMN last_used_at DROP DEFAULT;
        ALTER TABLE media_assets ALTER COLUMN last_used_at DROP NOT NULL;
        ALTER TABLE media_assets ALTER COLUMN last_used_at TYPE TIMESTAMPTZ USING NULLIF(last_used_at, '')::timestamptz;
    END IF;
END $$;

-- Mandatory "created/updated" stamps: empty legacy string collapses to now().
DO $$
DECLARE
    spec record;
BEGIN
    FOR spec IN
        SELECT * FROM (VALUES
            ('media_asset_sources', 'discovered_at'),
            ('registry_events', 'created_at'),
            ('asset_text_tracks', 'created_at'),
            ('asset_text_tracks', 'updated_at'),
            ('asset_renditions', 'created_at'),
            ('asset_renditions', 'updated_at'),
            ('asset_processing', 'created_at'),
            ('asset_processing', 'updated_at'),
            ('clip_render_cache', 'created_at'),
            ('localized_render_reuse', 'created_at'),
            ('media_embedding_families', 'created_at'),
            ('media_embeddings', 'created_at')
        ) AS s(tbl, col)
    LOOP
        IF EXISTS (SELECT 1 FROM information_schema.columns
                   WHERE table_schema='public' AND table_name=spec.tbl
                     AND column_name=spec.col AND data_type='text') THEN
            EXECUTE format('ALTER TABLE %I ALTER COLUMN %I DROP DEFAULT', spec.tbl, spec.col);
            EXECUTE format('ALTER TABLE %I ALTER COLUMN %I DROP NOT NULL', spec.tbl, spec.col);
            EXECUTE format(
                'ALTER TABLE %I ALTER COLUMN %I TYPE TIMESTAMPTZ USING COALESCE(NULLIF(%I, '''')::timestamptz, now())',
                spec.tbl, spec.col, spec.col);
            EXECUTE format('ALTER TABLE %I ALTER COLUMN %I SET DEFAULT now()', spec.tbl, spec.col);
            EXECUTE format('ALTER TABLE %I ALTER COLUMN %I SET NOT NULL', spec.tbl, spec.col);
        END IF;
    END LOOP;
END $$;

-- Optional analyzed_at: empty legacy string becomes NULL.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM information_schema.columns
               WHERE table_schema='public' AND table_name='media_asset_features'
                 AND column_name='analyzed_at' AND data_type='text') THEN
        ALTER TABLE media_asset_features ALTER COLUMN analyzed_at DROP DEFAULT;
        ALTER TABLE media_asset_features ALTER COLUMN analyzed_at DROP NOT NULL;
        ALTER TABLE media_asset_features ALTER COLUMN analyzed_at TYPE TIMESTAMPTZ USING NULLIF(analyzed_at, '')::timestamptz;
    END IF;
END $$;

-- clip_render_chunk_cache is a legacy out-of-band table: convert when present.
DO $$
BEGIN
    IF to_regclass('public.clip_render_chunk_cache') IS NOT NULL
       AND EXISTS (SELECT 1 FROM information_schema.columns
                   WHERE table_schema='public' AND table_name='clip_render_chunk_cache'
                     AND column_name='created_at' AND data_type='text') THEN
        ALTER TABLE clip_render_chunk_cache ALTER COLUMN created_at DROP DEFAULT;
        ALTER TABLE clip_render_chunk_cache ALTER COLUMN created_at DROP NOT NULL;
        ALTER TABLE clip_render_chunk_cache ALTER COLUMN created_at TYPE TIMESTAMPTZ USING COALESCE(NULLIF(created_at, '')::timestamptz, now());
        ALTER TABLE clip_render_chunk_cache ALTER COLUMN created_at SET DEFAULT now();
        ALTER TABLE clip_render_chunk_cache ALTER COLUMN created_at SET NOT NULL;
    END IF;
END $$;

-- ── 6. Outbox scheduling indexes now point at the typed column ───────────
DROP INDEX IF EXISTS idx_outbox_events_status_next_attempt;
DROP INDEX IF EXISTS idx_outbox_events_status_priority;
CREATE INDEX IF NOT EXISTS idx_outbox_events_status_next_attempt
    ON outbox_events (status, next_attempt_at_ts ASC NULLS FIRST, id ASC);
CREATE INDEX IF NOT EXISTS idx_outbox_events_status_priority
    ON outbox_events (status, priority DESC, next_attempt_at_ts ASC NULLS FIRST, id ASC);
