select a.id, a.index_state, a.lifecycle_state,
       left(a.name, 55) as name,
       (case when a.drive_file_id <> '' then 'drive' else '-' end) as drive,
       (case when a.local_path <> '' then 'local' else '-' end) as localp,
       (select count(*) from asset_text_tracks t where t.asset_id = a.id) as text_tracks,
       a.folder_path
from media_assets a
where a.id like 'yt_p7ghlquL5Mw_%'
order by a.start_ms;
