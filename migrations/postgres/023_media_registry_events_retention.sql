-- 023_media_registry_events_retention.sql
-- registry_events is append-only history and had neither a retention path nor
-- a time index. The media retention sweep (mediaops.Sweep) now prunes rows
-- older than 30 days in batches using this index (audit 2026-12-23, ticket 05).
CREATE INDEX IF NOT EXISTS idx_registry_events_created_at
    ON registry_events (created_at);
