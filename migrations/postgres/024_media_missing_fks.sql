-- 024_media_missing_fks.sql
-- Missing referential constraints on the media tables (audit 2026-12-23,
-- ticket 06). NOT VALID keeps the lock short; VALIDATE immediately after.
-- Pre-conditions verified on the live database: 0 orphan rows on every child
-- except registry_events, whose 313 historical events for assets that no
-- longer exist are detached (asset_id = NULL) instead of deleted, matching
-- the ON DELETE SET NULL semantics of the new constraint.
-- asset_text_tracks.source_track_id is integer while asset_text_tracks.id is
-- bigint: widen it before adding the self-referencing FK.

DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_schema='public' AND table_name='asset_text_tracks'
          AND column_name='source_track_id' AND data_type <> 'bigint'
    ) THEN
        ALTER TABLE asset_text_tracks ALTER COLUMN source_track_id TYPE bigint;
    END IF;
END $$;

UPDATE registry_events e
   SET asset_id = NULL
 WHERE e.asset_id IS NOT NULL
   AND e.asset_id <> ''
   AND NOT EXISTS (SELECT 1 FROM media_assets a WHERE a.id = e.asset_id);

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
    -- clip_render_chunk_cache is a legacy table created out-of-band on the
    -- deployed DB; no migration creates it for fresh databases.
    IF to_regclass('public.clip_render_chunk_cache') IS NOT NULL
       AND NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'clip_render_chunk_cache_asset_id_fkey') THEN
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
DO $$
BEGIN
    IF to_regclass('public.clip_render_chunk_cache') IS NOT NULL THEN
        ALTER TABLE clip_render_chunk_cache VALIDATE CONSTRAINT clip_render_chunk_cache_asset_id_fkey;
    END IF;
END $$;
ALTER TABLE media_asset_sources VALIDATE CONSTRAINT media_asset_sources_asset_id_fkey;
ALTER TABLE registry_events VALIDATE CONSTRAINT registry_events_asset_id_fkey;

-- worker_id columns (outbox_events, render_attempts, render_events) are
-- intentionally NOT foreign keys: '' is the sentinel for "no worker", and
-- workers are ephemeral rows removed from rendering_workers.
COMMENT ON COLUMN outbox_events.worker_id IS 'non-referential worker id; empty string = unassigned (audit 2026-12-23)';
