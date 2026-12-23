-- 029_media_index_hygiene.sql
-- Confirmed duplicate/redundant indexes on the media DB (audit 2026-12-23,
-- ticket 14). The unique sibling covers the same key:
--   * asset_text_track_segments_track_id_sequence_no_key (track_id, sequence_no)
--     subsumes idx_asset_text_track_segments_track (same two columns).
--   * asset_locations_asset_id_location_kind_key (asset_id, location_kind)
--     subsumes idx_asset_locations_asset (asset_id prefix).
--   * idx_media_assets_created_at_ts_brin duplicates the btree
--     idx_media_assets_created_at_ts on the same column.
-- Plain DROP INDEX (the migration runner sends the file as one statement
-- batch; CONCURRENTLY is not allowed inside a transaction block and the
-- indexes are a few MB, so the brief lock is acceptable).
DROP INDEX IF EXISTS idx_asset_text_track_segments_track;
DROP INDEX IF EXISTS idx_asset_locations_asset;
DROP INDEX IF EXISTS idx_media_assets_created_at_ts_brin;
