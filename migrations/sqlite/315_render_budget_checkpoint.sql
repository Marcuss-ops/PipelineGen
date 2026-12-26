-- database: primary
-- Migration 315: persist the render budget on a work unit (SL-05).
--
-- A render budget keyed by a stable digest of input + subtitles must survive a
-- process restart. Legacy rows keep empty values and remain resumable under
-- the historical fingerprint-only rule.
ALTER TABLE job_checkpoints ADD COLUMN render_budget_digest TEXT NOT NULL DEFAULT '';
ALTER TABLE job_checkpoints ADD COLUMN render_budget_json TEXT NOT NULL DEFAULT '';
