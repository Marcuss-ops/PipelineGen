\echo '--- totale Saviano ---'
select count(*) as total,
       count(*) filter (where drive_file_id <> '') as with_drive,
       count(*) filter (where index_state = 'INDEXED') as indexed
from media_assets where id like 'yt_p7ghlquL5Mw_%';

\echo '--- dettaglio ---'
select a.id, a.index_state,
       (case when a.drive_file_id <> '' then 'drive' else 'NO-DRIVE' end) as drive,
       (select count(*) from asset_text_tracks t where t.asset_id = a.id) as text_tracks,
       left(a.filename, 55) as filename
from media_assets a
where a.id like 'yt_p7ghlquL5Mw_%'
order by a.start_ms;
