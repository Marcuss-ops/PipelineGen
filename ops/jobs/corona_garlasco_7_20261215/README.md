# Corona/Garlasco — 7 video richiesti, 2026-12-15

Destinazione Drive: `Clips/Saggezza/Garlasco` (`1N-Y9TuhrMZ8Iyzq1zD0wACLbudpglGOp`).
Ogni video ha una sottocartella `20261215-clips-<video_id> - <titolo>` creata dal job (`create_subfolder: true`).
Formato: clip principali max 40s, hook max 15s, micro 1–5 frasi (max 15s nel builder). Copyright: zoom 5%, mirror, old_tv_audio.
JSON editoriali richiesti: `output/corona-<id>.json` con `video_url`, `title`, `clips`, `hook_clips`, `micro_clips` (topic, vector_description densa, summary, start/end MM:SS agganciati ai cue).
Payload: `payloads/corona-<id>.json` per `POST /api/clips/process`. Selezione editoriale: `editorial/corona-<id>.json`. Trascrizioni: `transcripts/corona/`, digest: `digests/`.

| Video | Titolo | Segmenti attesi | Job finale | Stato | File mp4 su Drive (drive-ls ricorsivo) |
|---|---|---|---|---|---|
| bHZNiiCAA4c | Garlasco News: Corona incontra Andrea Sempio e noi i suoi file nascosti - Marco Poggi intercettato | 10 (6 clip, 2 hook, 2 micro) | job_1797335525373375921_e19115b1 | SUCCEEDED | 10 |
| -Kc53aJl3ds | Garlasco: Gli Audio inediti tra Fabrizio Corona e Paola Cappa, la manipolazione della stampa | 9 (5, 2, 2) | job_1797339995188258200_47eda1cc (v4) | SUCCEEDED | 9 |
| 4VgY1zHqU3M | Corona: «Ho le prove che non è stato Stasi» | 7 (3, 2, 2) | job_1797335520224000655_f274b901 | SUCCEEDED | 7 |
| CHn2h59EptE | FALSISSIMO EP 17 - SPECIALE GARLASCO PARTE 4 - È TUTTA UNA FICTION | 9 (5, 2, 2) | job_1797335530549060366_644643e1 | SUCCEEDED | 9 |
| WBS2YDn7mBw | FALSISSIMO EP 10 - TUTTA LA VERITÀ SU GARLASCO - PARTE 2 | 10 (6, 2, 2) | job_1797335546071867403_7a7ad35c | SUCCEEDED | 10 |
| qkp1IwW7vvQ | FALSISSIMO EP 16 - SPECIALE GARLASCO PARTE TRE | 12 (7, 3, 2) | job_1797335540936224893_45ef4e20 | SUCCEEDED | 12 |
| 1qv_6ahLno0 | (titolo non recuperato) | — | — | KO trascrizione | 0 |

Totale verificato su Drive: **57/57** segmenti attesi per i 6 video processati.

## KO / note
- `1qv_6ahLno0`: escluso. Trascrizione KO in due tentativi (`HTTP 502 ... yt-dlp failed` su `/api/clips/transcript`); senza testo non si possono scegliere timestamp affidabili. Da riprovare quando il servizio sottotitoli torna OK.
- Finestre già processate in batch vecchi (manifest 20261205) sono state evitate per `4VgY1zHqU3M`, `qkp1IwW7vvQ`, `CHn2h59EptE`; le finestre di questo batch sono nuove.
- Il server si è riavviato più volte il 2026-12-15 (build 12:25, processo 12:32) annullando job in coda (CANCELLED). Gli invii sono stati ripetuti uno alla volta con nuove chiavi di idempotenza finché SUCCEEDED; gli ID finali sono quelli in tabella e in `jobs.json`.
- Durate validate dopo aggancio ai cue: nessun segmento fuori limite (clip ≤40s, hook/micro ≤15s).
