-- Quarantine unreliable ASR transcript tracks (De Gennaro Contorno corpus).
--
-- Problem: Whisper persisted confident-but-wrong text as the CURRENT ORIGINAL
-- transcript ("Michela Greco, capocommissione." for Michele Greco, "toduccio il
-- caiglione", "Benardo Provenzano"). Those rows were then read as grounding
-- evidence by script generation, which restated them as facts.
--
-- Two precise rules, because the right blast radius differs:
--
--   1. Unreliable ORIGINAL -> quarantine the whole transcript family of that
--      asset (original + every translation derived from it). The asset has
--      exactly one current original in this corpus, and a translation cannot
--      be better than its source.
--        (a) confidence below the 0.65 floor the renderer already enforces, or
--        (b) one of the documented mis-transcriptions.
--
--   2. A single poisoned TRANSLATION whose source is plausible -> quarantine
--      only that row (e.g. "Pippo Callef" for "Pippo Calò"). Its Italian
--      source is a real transcription; the next render in that language
--      re-translates instead of inheriting the mangled name.
--
-- is_current=0 is the gate every reader already respects (FindReady,
-- operator inventory, clip writer, search text rebuilder all filter
-- is_current=1 AND status='READY'). Rows are NOT deleted: the audit trail is
-- preserved and the text stays available for investigation.
--
-- Idempotent: re-running only touches rows still marked is_current=1.
-- Rollback and evidence: README.md in this directory.
--
-- Apply with:
--   sudo docker exec -i pipelinegen-postgres-test \
--     psql -U pipelinegen -d pipelinegen_media -v ON_ERROR_STOP=1 \
--     < quarantine_unreliable_asr.sql

\set ON_ERROR_STOP on

BEGIN;

WITH bad_assets AS (
    SELECT asset_id
    FROM asset_text_tracks
    WHERE is_current = 1
      AND is_original = 1
      AND text_kind = 'transcript'
      AND source_type = 'whisper'
      AND (
            (confidence IS NOT NULL AND confidence < 0.65)
         OR lower(text_content) LIKE '%michela greco, capocommissione%'
         OR lower(text_content) LIKE '%toduccio%'
         OR lower(text_content) LIKE '%caiglione%'
         OR lower(text_content) LIKE '%remanenza%'
         OR lower(text_content) LIKE '%benardo%'
         OR lower(text_content) LIKE '%callef%'
         OR lower(text_content) LIKE '%duttonini%'
      )
),
quarantine AS (
    -- Rule 1: whole family of an unreliable asset.
    SELECT t.id
    FROM asset_text_tracks AS t
    WHERE t.is_current = 1
      AND t.text_kind = 'transcript'
      AND t.asset_id IN (SELECT asset_id FROM bad_assets)
    UNION
    -- Rule 2: any single current row carrying a documented mis-transcription.
    SELECT t.id
    FROM asset_text_tracks AS t
    WHERE t.is_current = 1
      AND t.text_kind = 'transcript'
      AND (
            lower(t.text_content) LIKE '%michela greco, capocommissione%'
         OR lower(t.text_content) LIKE '%toduccio%'
         OR lower(t.text_content) LIKE '%caiglione%'
         OR lower(t.text_content) LIKE '%remanenza%'
         OR lower(t.text_content) LIKE '%benardo%'
         OR lower(t.text_content) LIKE '%callef%'
         OR lower(t.text_content) LIKE '%duttonini%'
      )
)
UPDATE asset_text_tracks AS t
SET is_current = 0,
    updated_at = now()
WHERE t.is_current = 1
  AND t.id IN (SELECT id FROM quarantine);

COMMIT;
