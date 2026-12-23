-- 030_media_boolean_columns.sql
-- Convert the four SMALLINT 0/1 flags to native BOOLEAN (audit 2026-12-23,
-- ticket 11). Partial indexes and old 0/1 CHECK constraints are dropped and
-- recreated with boolean predicates.
DROP INDEX IF EXISTS idx_asset_locations_primary;
DROP INDEX IF EXISTS idx_asset_text_tracks_current;

ALTER TABLE asset_locations DROP CONSTRAINT IF EXISTS asset_locations_is_primary_check;
ALTER TABLE asset_text_tracks DROP CONSTRAINT IF EXISTS asset_text_tracks_is_current_check;
ALTER TABLE asset_text_tracks DROP CONSTRAINT IF EXISTS asset_text_tracks_is_original_check;
ALTER TABLE media_asset_sources DROP CONSTRAINT IF EXISTS media_asset_sources_is_primary_check;

ALTER TABLE asset_locations ALTER COLUMN is_primary DROP DEFAULT;
ALTER TABLE asset_locations ALTER COLUMN is_primary TYPE BOOLEAN USING (is_primary <> 0);
ALTER TABLE asset_locations ALTER COLUMN is_primary SET DEFAULT false;

ALTER TABLE asset_text_tracks ALTER COLUMN is_original DROP DEFAULT;
ALTER TABLE asset_text_tracks ALTER COLUMN is_original TYPE BOOLEAN USING (is_original <> 0);
ALTER TABLE asset_text_tracks ALTER COLUMN is_original SET DEFAULT false;

ALTER TABLE asset_text_tracks ALTER COLUMN is_current DROP DEFAULT;
ALTER TABLE asset_text_tracks ALTER COLUMN is_current TYPE BOOLEAN USING (is_current <> 0);
ALTER TABLE asset_text_tracks ALTER COLUMN is_current SET DEFAULT true;

ALTER TABLE media_asset_sources ALTER COLUMN is_primary DROP DEFAULT;
ALTER TABLE media_asset_sources ALTER COLUMN is_primary TYPE BOOLEAN USING (is_primary <> 0);
ALTER TABLE media_asset_sources ALTER COLUMN is_primary SET DEFAULT false;

CREATE INDEX IF NOT EXISTS idx_asset_locations_primary
    ON asset_locations (asset_id) WHERE is_primary;
CREATE UNIQUE INDEX IF NOT EXISTS idx_asset_text_tracks_current
    ON asset_text_tracks (asset_id, language_code, text_kind) WHERE is_current;
