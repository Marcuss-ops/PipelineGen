-- database: primary
-- Migration 313: explicit editorial revision on the script ledger.
--
-- episode_id identifies one episode across technical retries; episode_revision
-- identifies the approved editorial text. A retry keeps the same revision and
-- reuses validated text, while a deliberate rewrite bumps the revision and is
-- compared as new content by the duplicate-overlap gate. Legacy rows default
-- to revision 1.
ALTER TABLE scripts ADD COLUMN episode_revision TEXT NOT NULL DEFAULT '1';
CREATE INDEX IF NOT EXISTS idx_scripts_episode_id_revision ON scripts(episode_id, episode_revision);
