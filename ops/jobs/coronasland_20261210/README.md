# Coronasland — nuove clip (2026-12-10)

Due episodi, due cartelle episodio sotto gruppi soggetto diversi.

## 1. PARTE UNO — Fabrizio Corona

- **Titolo:** CORONASLAND – L'INFORMAZIONE VA RACCONTATA NELLA SUA VERITÀ – PARTE UNO
- **URL:** https://www.youtube.com/watch?v=cWFPXuq0JiA
- **Input editoriale:** `cWFPXuq0JiA.json` (18 clip + 8 hook + 8 micro)
- **Payload:** `payload.cWFPXuq0JiA.json` (34 segmenti)
- **Cartella:** `Clips/Saggezza/Fabrizio Corona/cWFPXuq0JiA - Coronasland - La verità - Parte 1`
- **Folder ID:** `17i9zepKekzzRWUZQWl_3VPaEfzSFqkTw`
- **Job:** `job_1796888731019785638_9115fbe0` — `SUCCEEDED`, `requested=34 processed=34 skipped=0 failed=0`, 07:45:31Z → 07:58:06Z.
- Drive 34/34 mp4; catalogo `ready=34`, `not_ready=0`, `unmeasured=0`.

## 2. PARTE DUE — Belen e i Rodriguez

- **Titolo:** CORONASLAND - BELEN E I RODRIGUEZ - PARTE DUE
- **URL:** https://www.youtube.com/watch?v=gyfor2bs5Ro
- **Input editoriale:** `gyfor2bs5Ro.json` (18 clip + 8 hook + 8 micro)
- **Payload:** `payload.gyfor2bs5Ro.json` (34 segmenti)
- **Cartella:** `Clips/Saggezza/Fabrizio Corona e Belén Rodríguez/gyfor2bs5Ro - Coronasland - Belen e i Rodriguez - Parte 2`
- **Folder ID:** `1C2OmiH3uCe_imjOgzwAnO3fupOJeoQj-`
- **Job:** `job_1796889932674656052_d6dd1d9b` — `SUCCEEDED`
- **Idempotency-Key:** `coronasland-gyfor2bs5Ro-20261210-v1`

Verifica:

- Drive: 34 file, 34 `.mp4`, 0 sottocartelle (`GET /api/drive/files?folder_id=…`).
- Catalogo: 34/34 asset `INDEXED`, `video_codec=h264`, `video_level=4.0`,
  durata pari alla finestra richiesta (es. `yt_gyfor2bs5Ro_39_72_v1` = 33 s),
  `tags` = `coronasland|fabrizio corona|saggezza|gyfor2bs5Ro`.
- Il job ha richiesto più attempt: i retry trovano l'evento di indice già
  terminale e loggano `ErrOutboxTerminalConflict` (BLOCKER #4), ma la riga
  `media_assets` è committata e l'asset resta `INDEXED`.
- Il DTO `GET /api/media/clips/youtube/clips/:id` non espone `folder_path`,
  quindi la destinazione è stata verificata dai file Drive, non dalla riga.

Il piano editoriale è stato ricostruito dal transcript del video
(`gyfor2bs5Ro.it.json3`, auto-subtitles it) con timecode verificati a livello di
parola: 18 clip 31–81s, 8 hook 5–13s, 8 micro 5–16s. Il JSON originale incollato
in chat non era stato salvato su disco, quindi la fonte è il transcript.

La pubblicazione è flat nella cartella episodio (`destination.create_subfolder=false`).
Il gruppo `Fabrizio Corona e Belén Rodríguez` esisteva già (`1nskub2XjcAYhzM-SameUvVAt-LyGAW8r`).

## Destinazione Drive (comune)

Le subdir soggetto vivono sotto `Clips/Saggezza` (`1zXTzVAzeveuzDJvwRL5lDQSDtlxmXiK4`).
La cartella `Fabrizio Corona` non esisteva ed è stata creata per PARTE UNO.

## File

| File | Ruolo |
|---|---|
| `cWFPXuq0JiA.json` / `gyfor2bs5Ro.json` | Analisi editoriale sorgente |
| `gyfor2bs5Ro.it.json3` | Auto-subtitles json3 usati per i timecode di PARTE DUE |
| `gyfor2bs5Ro.transcript.txt` | Transcript leggibile (blocchi ~12s) |
| `build_payload.py` | Genera il payload `clips/process` dai tre gruppi (`--video`, `--folder-id`) |
| `payload.<videoID>.json` | Payload inviati |
| `submission.<videoID>.json` | ACK con `job_id` |
