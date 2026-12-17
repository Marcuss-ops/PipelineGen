-- 022_media_folder_edges.sql — stable Drive folder hierarchy for recursive
-- catalog search (ticket 04, 2026-12-17).
--
-- clip_folders.folder_path is a readable label written by each ingest and
-- historically only contained the leaf name, so recursive folder lookups
-- rooted at an ancestor returned zero. This table stores the Drive
-- ID->parent-ID edge discovered from the job destination and from the
-- repeatable /api/drive/resolve-by-id backfill. It is idempotent.
CREATE TABLE IF NOT EXISTS media_folder_edges (
    folder_id      TEXT PRIMARY KEY,
    parent_id      TEXT NOT NULL DEFAULT '',
    name           TEXT NOT NULL DEFAULT '',
    path           TEXT NOT NULL DEFAULT '',
    trashed        BOOLEAN NOT NULL DEFAULT FALSE,
    updated_at_ts  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_media_folder_edges_parent
    ON media_folder_edges (parent_id);
