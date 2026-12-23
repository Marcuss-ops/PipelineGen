-- 028_media_checks_and_json.sql
-- Domain CHECK constraints and JSON validity (audit 2026-12-23, ticket 11).
-- Value sets are taken from the application constants in internal/kernel/asset
-- (lifecycle_state, index_state, asset_state, asset_kind, rights_status,
-- review_status) and internal/kernel/asset/detail (text_kind, status).
-- NOT VALID + VALIDATE avoids a long exclusive lock on the existing rows.

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname='media_assets_lifecycle_state_check') THEN
        ALTER TABLE media_assets ADD CONSTRAINT media_assets_lifecycle_state_check
            CHECK (lifecycle_state IN (
                'PREPARING','PUBLISHED','STAGING','PROCESSING','ACTIVE',
                'DELETE_PENDING','DELETE_REQUESTED','DRIVE_DELETE_PENDING',
                'DRIVE_DELETED','INDEX_DELETE_PENDING','INDEX_DELETED',
                'DELETED','ERROR','ARCHIVED'
            )) NOT VALID;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname='media_assets_index_state_check') THEN
        ALTER TABLE media_assets ADD CONSTRAINT media_assets_index_state_check
            CHECK (index_state IN (
                'NOT_INDEXABLE','DISCOVERED','EMBEDDING','EMBEDDED','INDEXING',
                'INDEXED','EMBEDDING_FAILED','INDEXING_FAILED',
                'INDEXING_SKIPPED_NO_INDEXER','DELETE_PENDING','DELETED','PENDING'
            )) NOT VALID;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname='media_assets_asset_state_check') THEN
        ALTER TABLE media_assets ADD CONSTRAINT media_assets_asset_state_check
            CHECK (asset_state IN (
                'DISCOVERED','DOWNLOADED','ENRICHED','FAILED_PERMANENT',
                'FAILED_RETRYABLE','HASHED','INDEXED','INDEX_PENDING',
                'NORMALIZED','READY','READY_MULTILINGUAL','TRANSCRIBED',
                'TRANSLATED','UPLOADED'
            )) NOT VALID;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname='media_assets_asset_kind_check') THEN
        ALTER TABLE media_assets ADD CONSTRAINT media_assets_asset_kind_check
            CHECK (asset_kind IN (
                '', 'ai_image','audio','bgm','clip','clip_audio','document',
                'final_audio','generated_video','graphic','image','metadata',
                'rendered_video','sfx','stock_image','stock_video','video',
                'voiceover','web_image'
            )) NOT VALID;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname='media_assets_rights_status_check') THEN
        ALTER TABLE media_assets ADD CONSTRAINT media_assets_rights_status_check
            CHECK (rights_status IN (
                '', 'review_required','unknown','unknown_allowed','verified',
                'denied','expired','blocked','creative_commons','licensed',
                'owned','permission_granted'
            )) NOT VALID;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname='media_assets_review_status_check') THEN
        ALTER TABLE media_assets ADD CONSTRAINT media_assets_review_status_check
            CHECK (review_status IN ('none','pending','approved','rejected')) NOT VALID;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname='asset_text_tracks_status_check') THEN
        ALTER TABLE asset_text_tracks ADD CONSTRAINT asset_text_tracks_status_check
            CHECK (status IN ('READY','PENDING','FAILED')) NOT VALID;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname='asset_text_tracks_text_kind_check') THEN
        ALTER TABLE asset_text_tracks ADD CONSTRAINT asset_text_tracks_text_kind_check
            CHECK (text_kind IN (
                'transcript','title','summary','description','keywords',
                'search_text','visual_summary'
            )) NOT VALID;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname='outbox_events_status_check') THEN
        ALTER TABLE outbox_events ADD CONSTRAINT outbox_events_status_check
            CHECK (status IN ('pending','processing','completed','dead_letter')) NOT VALID;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname='media_assets_tags_json_check') THEN
        ALTER TABLE media_assets ADD CONSTRAINT media_assets_tags_json_check
            CHECK (tags IS NULL OR tags = '' OR pg_input_is_valid(tags, 'jsonb')) NOT VALID;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname='media_assets_metadata_json_check') THEN
        ALTER TABLE media_assets ADD CONSTRAINT media_assets_metadata_json_check
            CHECK (metadata_json IS NULL OR metadata_json = '' OR pg_input_is_valid(metadata_json, 'jsonb')) NOT VALID;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname='clip_folders_metadata_json_check') THEN
        ALTER TABLE clip_folders ADD CONSTRAINT clip_folders_metadata_json_check
            CHECK (metadata IS NULL OR metadata = '' OR pg_input_is_valid(metadata, 'jsonb')) NOT VALID;
    END IF;
END $$;

ALTER TABLE media_assets VALIDATE CONSTRAINT media_assets_lifecycle_state_check;
ALTER TABLE media_assets VALIDATE CONSTRAINT media_assets_index_state_check;
ALTER TABLE media_assets VALIDATE CONSTRAINT media_assets_asset_state_check;
ALTER TABLE media_assets VALIDATE CONSTRAINT media_assets_asset_kind_check;
ALTER TABLE media_assets VALIDATE CONSTRAINT media_assets_rights_status_check;
ALTER TABLE media_assets VALIDATE CONSTRAINT media_assets_review_status_check;
ALTER TABLE asset_text_tracks VALIDATE CONSTRAINT asset_text_tracks_status_check;
ALTER TABLE asset_text_tracks VALIDATE CONSTRAINT asset_text_tracks_text_kind_check;
ALTER TABLE outbox_events VALIDATE CONSTRAINT outbox_events_status_check;
ALTER TABLE media_assets VALIDATE CONSTRAINT media_assets_tags_json_check;
ALTER TABLE media_assets VALIDATE CONSTRAINT media_assets_metadata_json_check;
ALTER TABLE clip_folders VALIDATE CONSTRAINT clip_folders_metadata_json_check;
