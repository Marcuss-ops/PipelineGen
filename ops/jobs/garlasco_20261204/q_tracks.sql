select a.id,
       (select string_agg(t.language_code || ':' || t.status, ',' order by t.language_code)
          from asset_text_tracks t where t.asset_id = a.id) as tracks
from media_assets a
where a.id like 'yt_p7ghlquL5Mw_%'
order by a.start_ms;
