# Allerta disco live — 2026-12-18 (triage, sola lettura)

Stato osservato: `/` 92% (280 G usati / 26 G liberi su 319 G), inode 10%.
Nessuna azione distruttiva eseguita: questa nota identifica solo i consumatori.

## Consumatori misurati (file con mtime >= 2026-12-18 00:00)

| Area | Scritto/aggiornato oggi | Dettaglio |
| --- | --- | --- |
| `/var/cache/pipelinegen/ytdlp-mirror` | 25,7 GB, 326 file (163 MP4 presenti; directory 24 GB) | download mirror yt-dlp della wave cantanti 20261218 |
| `/home/pierone/.cache/go-build` | 16,0 GB, ~165 k file | cache di compilazione Go (ricostruibile) |
| `/home/pierone/src/.../VeloxEditing/.git` | 11,4 GB, 856 file | pack `pack-77ba4238....pack` da 10,59 GB creato alle 14:50; `git count-objects -vH`: 1 pack, 10,58 GiB |
| `refactored/data` | 8,0 GB, 5 452 file | `data/media` 15 GB, `data/cas` 8,4 GB, `data/jobs` 2,3 GB (jobs.db.sqlite 2,21 GB), `data/final-job-fragments` 2,3 GB (valori totali, non delta) |
| `/home/pierone/.codex` | 1,2 GB, 164 file | `thread_history_1.sqlite` 0,91 GB |
| `/var/log` | 0,7 GB | log di servizi |

Il consumo aggregato spiega l'ordine dei ~40 GB segnalati: la parte dominante è
mirror yt-dlp + cache Go + repack git, non i WAL.

## WAL e file aperti

- `data/jobs/jobs.db.sqlite-wal` 25 MB, `data/observability/api_requests.db.sqlite-wal` 5,5 MB,
  `data/media/media.db.sqlite-wal` 49 MB, `data/cache/cache.db.sqlite-wal` 5,4 MB: nella norma.
- `lsof +L1`: nessun DB o asset di produzione cancellato e ancora aperto; solo memfd
  di pipewire e due binari `renderinggen` sostituiti dal deploy (testo/immagine del processo).

## Azioni consigliate (non eseguite)

1. Non avviare nuovi batch finché non è decisa la retention del mirror yt-dlp
   (`/var/cache/pipelinegen/ytdlp-mirror`): 24 GB, gli asset ancora referenziati
   dai job cantanti vanno verificati nel catalogo prima di ogni rimozione (#136/#142).
2. `go clean -cache` recupera ~16 GB di cache Go ricostruibile; rallenta la prima
   ricompilazione successiva. Richiede conferma esplicita perché agisce fuori dal progetto.
3. Il pack git da 10,6 GB è nel repository padre, non in `refactored/`: va trattato
   con `git gc/prune` solo dopo aver verificato reflog e backup.
4. I WAL non richiedono checkpoint a caldo; il checkpoint TRUNCATE resta una
   operazione da drain concordato (#136).

Comandi usati: `df -h /`, `du -xhd1`, `find ... -newermt '2026-12-18 00:00' -printf '%s %p'`,
`git count-objects -vH`, `lsof +L1`. Nessun file è stato rimosso.
