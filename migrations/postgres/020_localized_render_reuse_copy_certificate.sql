-- 020_localized_render_reuse_copy_certificate.sql — copy-readiness certificate
-- on the localized render reuse cache.
--
-- A cache hit used to return only the bytes and their SHA-256. That is enough
-- to skip the GPU render, but not enough for the final-job handoff: without the
-- renderer's certification (profile, avcC, frame window, closed GOP) the
-- Producer must download and probe the exact artifact the cache exists to avoid
-- touching. Persisting the certificate makes a warm run reuse the clip at zero
-- bytes moved instead of re-preparing it.
--
-- The record stays a HINT: the renderer re-stats and re-hashes the bytes before
-- accepting a hit, and a row written before these columns keeps neutral values,
-- which the handoff reads as "uncertified" and falls back to its normal lane.
ALTER TABLE localized_render_reuse ADD COLUMN IF NOT EXISTS frame_count          BIGINT  NOT NULL DEFAULT 0;
ALTER TABLE localized_render_reuse ADD COLUMN IF NOT EXISTS duration_us          BIGINT  NOT NULL DEFAULT 0;
ALTER TABLE localized_render_reuse ADD COLUMN IF NOT EXISTS profile_id           TEXT    NOT NULL DEFAULT '';
ALTER TABLE localized_render_reuse ADD COLUMN IF NOT EXISTS copy_eligible        BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE localized_render_reuse ADD COLUMN IF NOT EXISTS first_frame_keyframe BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE localized_render_reuse ADD COLUMN IF NOT EXISTS closed_gop           BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE localized_render_reuse ADD COLUMN IF NOT EXISTS extradata_sha256     TEXT    NOT NULL DEFAULT '';
