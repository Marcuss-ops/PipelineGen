with ids(vid, pos) as (
  values ('7nBGxdp_mJU',1),('p7ghlquL5Mw',2),('-B-la8C38wQ',3),('NdB8KgQKaFs',4),
         ('pLsA_6A4-Qc',5),('8Ihn75nfdKs',6),('dW8uI3LhrMg',7),('ub_tFfgLZ7Y',8),
         ('7Zlo_inISoc',9),('3L6fqRn2WrA',10)
)
select i.vid,
       count(a.id) as clips,
       count(a.id) filter (where a.drive_file_id <> '') as with_drive,
       string_agg(distinct a.folder_path, ' ; ') as folder_paths
from ids i
left join media_assets a on a.id like 'yt_' || i.vid || '_%'
group by i.vid, i.pos
order by i.pos;
