-- database: jobs
-- Migration 012: mirror the primary render-budget checkpoint columns (SL-05).
ALTER TABLE job_checkpoints ADD COLUMN render_budget_digest TEXT NOT NULL DEFAULT '';
ALTER TABLE job_checkpoints ADD COLUMN render_budget_json TEXT NOT NULL DEFAULT '';
