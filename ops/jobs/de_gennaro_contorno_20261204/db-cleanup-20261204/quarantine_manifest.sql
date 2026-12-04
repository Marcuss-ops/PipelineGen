-- Manifest: every row the quarantine touches, with the reason it was flagged.
-- Run BEFORE quarantine_unreliable_asr.sql, when the rows are still current.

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
    SELECT
        t.id,
        t.asset_id,
        t.language_code,
        t.is_original,
        round(coalesce(t.confidence, -1)::numeric, 4) AS confidence,
        CASE
            WHEN t.is_original = 0
             AND t.asset_id NOT IN (SELECT asset_id FROM bad_assets)
                THEN 'poisoned_translation_only'
            WHEN t.is_original = 0 THEN 'translation_of_unreliable_source'
            WHEN t.confidence IS NOT NULL AND t.confidence < 0.65 THEN 'low_confidence'
            ELSE 'known_mis_transcription'
        END AS quarantine_reason,
        left(replace(t.text_content, chr(10), ' '), 160) AS text_preview
    FROM asset_text_tracks AS t
    JOIN quarantine q ON q.id = t.id
    ORDER BY t.asset_id, t.id
) TO STDOUT WITH (FORMAT csv, HEADER true);
