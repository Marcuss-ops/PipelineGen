-- Backup before repairing the six misdetected Contorno transcript tracks.
-- Restore path: import these CSVs back into asset_text_tracks /
-- asset_text_track_segments if the repair has to be rolled back.
\copy (SELECT * FROM asset_text_tracks WHERE asset_id IN ('yt_pR91fQFxIy8_8_12_v1','yt_pR91fQFxIy8_32_36_v1','yt_Qjvt-waE_go_40_44_v1','yt_kInoApibnOw_32_36_v1','yt_kInoApibnOw_8_12_v1','yt_kInoApibnOw_16_20_v1') AND text_kind = 'transcript' ORDER BY asset_id, language_code) TO '/backup/asset_text_tracks_before.csv' WITH CSV HEADER
\copy (SELECT s.* FROM asset_text_track_segments s JOIN asset_text_tracks t ON t.id = s.track_id WHERE t.asset_id IN ('yt_pR91fQFxIy8_8_12_v1','yt_pR91fQFxIy8_32_36_v1','yt_Qjvt-waE_go_40_44_v1','yt_kInoApibnOw_32_36_v1','yt_kInoApibnOw_8_12_v1','yt_kInoApibnOw_16_20_v1') AND t.text_kind = 'transcript' ORDER BY s.track_id, s.sequence_no) TO '/backup/asset_text_track_segments_before.csv' WITH CSV HEADER
