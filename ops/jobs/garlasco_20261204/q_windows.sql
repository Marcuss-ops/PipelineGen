select source_video_id as video, start_ms, duration_ms,
       start_ms / 1000 as start_s,
       (start_ms + duration_ms) / 1000 as end_s,
       index_state,
       (case when drive_file_id <> '' then 'drive' else 'NO-DRIVE' end) as drive
from media_assets
where source_video_id in ('7Zlo_inISoc', '3L6fqRn2WrA')
order by source_video_id, start_ms;
