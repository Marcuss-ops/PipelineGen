-- database: primary
-- Migration 312: explicit editorial episode identity on the script ledger.
--
-- A technical retry of the same episode must not be blocked by the
-- duplicate-text gate against its own earlier failed attempt. Until now the
-- gate inferred "same episode" from metadata_json.project only, which also
-- excluded a genuinely new episode of the same project. episode_id makes the
-- identity explicit: project + generation_item_id, stable across retries and
-- distinct across episodes. Legacy rows stay empty and remain visible to the
-- conservative gate until they are reconciled with proof.
ALTER TABLE scripts ADD COLUMN episode_id TEXT NOT NULL DEFAULT '';
CREATE INDEX IF NOT EXISTS idx_scripts_episode_id ON scripts(episode_id);
