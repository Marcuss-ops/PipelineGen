-- Post-cleanup verification. Requirements:
--   current_low_confidence_originals = 0
--   current_known_mis_transcriptions = 0
--   total_text_tracks unchanged (nothing deleted)
-- Every quarantined asset must have zero current transcripts: it must be
-- re-acquired deliberately, never silently reused.

\set ON_ERROR_STOP on

-- 1. No current original below the 0.65 reliability floor.
SELECT count(*) AS current_low_confidence_originals
FROM asset_text_tracks
WHERE is_current = 1 AND is_original = 1 AND text_kind = 'transcript'
  AND confidence IS NOT NULL AND confidence < 0.65;

-- 2. No current row, original or translation, carries a documented
-- mis-transcription.
SELECT count(*) AS current_known_mis_transcriptions
FROM asset_text_tracks
WHERE is_current = 1 AND text_kind = 'transcript'
  AND (
        lower(text_content) LIKE '%michela greco, capocommissione%'
     OR lower(text_content) LIKE '%toduccio%'
     OR lower(text_content) LIKE '%caiglione%'
     OR lower(text_content) LIKE '%remanenza%'
     OR lower(text_content) LIKE '%benardo%'
     OR lower(text_content) LIKE '%callef%'
     OR lower(text_content) LIKE '%duttonini%'
  );

-- 3. Audit trail preserved: the total row count is unchanged by a quarantine
-- (rows are flagged, never deleted). Expected: 10024 at the 2026-12-04 run.
SELECT count(*) AS total_text_tracks
FROM asset_text_tracks;

-- 4. Every asset whose original this cleanup quarantined has no current
-- transcript left. The list is the exact 26-asset scope from
-- backup/affected_rows_manifest.csv (round 1); assets from earlier same-day
-- backfills are deliberately excluded, because they were re-acquired with a
-- valid forced-language track and must keep it.
SELECT count(*) AS unreliable_assets_with_current_transcript
FROM asset_text_tracks
WHERE is_current = 1
  AND text_kind = 'transcript'
  AND asset_id IN (
        'yt_h3DQGJ1AfR0_1244_1248_v1',
        'yt_h3DQGJ1AfR0_1248_1252_v1',
        'yt_h3DQGJ1AfR0_1252_1256_v1',
        'yt_h3DQGJ1AfR0_1840_1844_v1',
        'yt_h3DQGJ1AfR0_1848_1852_v1',
        'yt_h3DQGJ1AfR0_1852_1856_v1',
        'yt_h3DQGJ1AfR0_2420_2424_v1',
        'yt_h3DQGJ1AfR0_608_612_v1',
        'yt_h3DQGJ1AfR0_652_656_v1',
        'yt_jdr5-Qx479g_189_204_v1',
        'yt_kInoApibnOw_0_4_v1',
        'yt_kInoApibnOw_20_24_v1',
        'yt_kInoApibnOw_24_28_v1',
        'yt_kInoApibnOw_28_32_v1',
        'yt_kInoApibnOw_40_44_v1',
        'yt_kInoApibnOw_4_8_v1',
        'yt_kInoApibnOw_52_56_v1',
        'yt_pR91fQFxIy8_12_16_v1',
        'yt_pR91fQFxIy8_36_40_v1',
        'yt_Qjvt-waE_go_0_4_v1',
        'yt_Qjvt-waE_go_12_16_v1',
        'yt_Qjvt-waE_go_20_24_v1',
        'yt_Qjvt-waE_go_24_28_v1',
        'yt_Qjvt-waE_go_32_36_v1',
        'yt_Qjvt-waE_go_4_8_v1',
        'yt_Qjvt-waE_go_8_12_v1'
  );

-- 5. Audit view: every transcript row quarantined on 2026-12-04, including the
-- earlier backfill of this same day (not only this script's 209 rows).
SELECT count(*) AS quarantined_transcript_rows_today
FROM asset_text_tracks
WHERE is_current = 0
  AND text_kind = 'transcript'
  AND updated_at >= '2026-12-04 00:00:00';
