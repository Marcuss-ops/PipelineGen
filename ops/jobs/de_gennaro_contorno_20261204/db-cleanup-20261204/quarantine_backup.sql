-- Backup query: exports EVERY row the quarantine UPDATE will touch, before it
-- runs. Output is CSV to stdout; the caller writes it next to this file as
-- backup/asset_text_tracks_affected_before[_roundN].csv.
--
-- The selection mirrors quarantine_unreliable_asr.sql exactly:
--   rule 1 (unreliable original -> whole family) UNION rule 2 (single row).

\set ON_ERROR_STOP on

COPY (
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
        SELECT t.id
        FROM asset_text_tracks AS t
        WHERE t.is_current = 1
          AND t.text_kind = 'transcript'
          AND t.asset_id IN (SELECT asset_id FROM bad_assets)
        UNION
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
    SELECT t.*
    FROM asset_text_tracks AS t
    JOIN quarantine q ON q.id = t.id
    ORDER BY t.id
) TO STDOUT WITH (FORMAT csv, HEADER true);
