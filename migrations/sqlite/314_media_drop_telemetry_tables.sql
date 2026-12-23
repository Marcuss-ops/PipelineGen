-- database: primary
-- 314_media_drop_telemetry_tables.sql
--
-- Audit 2026-12-23 (ticket 03): resource_observations and api_requests belong
-- to the observability plane (migrations/sqlite/observability) and
-- render_attempt_analytics to the cache plane. The primary/media DB had kept
-- copies from the historical unscoped baseline and the misrouted writers grew
-- them to ~510 MB inside media.db.sqlite. The writers now target the right
-- planes; this migration removes the stale copies from the media DB.
--
-- Idempotent: every DROP uses IF EXISTS, and on a fresh database the baseline
-- creates these tables (the verifier's DROP rule treats them as expected
-- absent because this version outranks the declarations).
DROP TABLE IF EXISTS api_requests;
DROP TABLE IF EXISTS resource_observations;
DROP TABLE IF EXISTS render_attempt_analytics;
DROP TABLE IF EXISTS run_observability;
