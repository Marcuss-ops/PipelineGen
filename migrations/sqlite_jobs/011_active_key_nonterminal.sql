-- database: jobs
-- 011_active_key_nonterminal.sql
--
-- active_key is an idempotency fence for work that is still alive, not a
-- permanent name for a completed job. The original UNIQUE index covered every
-- non-empty key, so a terminal job kept its key forever and any replay with
-- the same content-addressed key failed with:
--
--   UNIQUE constraint failed: jobs.active_key
--
-- The live symptom (2026-12-10, job ...8f40a350) was a texttracks batch that
-- could not be enqueued because the identical batch had SUCCEEDED earlier;
-- the parent stayed at 95% waiting for a child that could never exist.
--
-- FindActiveByKey already ignores terminal rows. Make the index agree: only
-- non-terminal rows participate in the uniqueness fence, so a completed key
-- can be reused while two concurrent jobs can never share it.

DROP INDEX IF EXISTS idx_jobs_active_key;

CREATE UNIQUE INDEX IF NOT EXISTS idx_jobs_active_key
    ON jobs(active_key)
    WHERE active_key <> ''
      AND status NOT IN ('SUCCEEDED', 'PARTIALLY_SUCCEEDED', 'FAILED', 'CANCELLED');
