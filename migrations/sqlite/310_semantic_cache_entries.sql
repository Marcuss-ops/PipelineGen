-- database: cache
-- Migration 310: persistent semantic cache for the two pure scene_analysis
-- backends (VisualNER extraction and phrase selection).
--
-- The cache is rebuildable index state: a missing row, an expired row or a
-- corrupt payload is always a miss, never a failed run. It lives in the cache
-- plane, next to the other derived caches, and is keyed by the same SHA-256
-- the in-process cache uses (schema version + kind + inputs).
--
-- stored_at is the cache entry's observation time, not the row's write time:
-- a reader applies the TTL from it and may keep a row that was written later
-- but describes an older lookup. Retention deletes by stored_at.

CREATE TABLE IF NOT EXISTS semantic_cache_entries (
    cache_key TEXT PRIMARY KEY,
    kind TEXT NOT NULL CHECK (kind IN ('ner', 'phrases')),
    payload BLOB NOT NULL,
    schema_version TEXT NOT NULL,
    stored_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_semantic_cache_stored_at
    ON semantic_cache_entries(stored_at);
