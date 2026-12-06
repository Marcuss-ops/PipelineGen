# Donald Trump Jr — stock sintetico (2026-12-06)

Batch pilota "una persona alla volta" per `Stock/Presidents/Trump/Donald Trump Jr`
(`1LyU0KMiu-0Rc3h6HoGAbW93jt7sr94f1`): 20 foto trovate online, trasformate in
20 clip MP4 da 5 s con zoom lento e profilo tecnico canonico stock, senza passare
dalla pipeline di ingest.

## Risultato

| Voce | Valore |
|---|---|
| Foto | 20 (Wikimedia Commons, CC BY-SA 2.0 / 4.0) |
| Clip | 20 MP4, 5,000 s ciascuna (120 frame @ 24 fps) |
| Risoluzione | 1920×1080, yuv420p, SAR 1:1 |
| Codec video | H.264 High 4.0, `libx264`, preset `veryfast`, CRF 23, refs 1 |
| GOP | 48, `keyint_min` 48, `scenecut=0`, `open-gop=0`, `bf=0`, closed GOP |
| Color | bt709 / tv, timescale 90000 |
| Audio | AAC LC 48 kHz stereo (silenzio) |
| Container | MP4 con `faststart` |
| Drive | 20/20 caricati e verificati (`drive-ls`: 20 file, 0 cartelle) |
| Dimensione | ~24 MB totali (0,6–3,6 MB per clip) |

Verifica tecnica: `verification.json` — 20/20 conformi su codec, profile/level,
geometria, fps, frame count, durata, `bf=0`, timescale, tag colore, audio, GOP
(3 keyframe: 0/48/96), faststart e presenza di movimento (PSNR finito tra primo
e ultimo frame).

## Effetto

Push-in lento e continuo, ease-in-out, da 1,00× a 1,05× in 5 s, centrato
sull'immagine. Le foto vengono prima portate a 7680×4320 con cover-crop Lanczos
(4× supersampling) e solo alla fine scalate a 1920×1080: così l'arrotondamento
intero di `zoompan` non produce più tremolio (1 px di sorgente = 0,25 px di
output). Per invertire (zoom-out) basta cambiare `z` in `render_clips.sh`; per
un movimento più marcato alzare `zoom` (0,05 = 5%).

## File

| File | Contenuto |
|---|---|
| `collect_images.py` | ricerca Commons, deduplica per evento, download, `sources.json` |
| `images/01.jpg` … `20.jpg` | still 2560 px lato lungo |
| `render_clips.sh` | render canonico 5 s @ 24 fps |
| `clips/donald_trump_jr_01.mp4` … `_20.mp4` | clip finali |
| `verify_clips.py` / `verification.json` | gate tecnico sul profilo stock |
| `upload_to_drive.sh` / `upload.log` | upload Drive idempotente per nome |
| `uploaded_files.tsv` | nome → file ID → link Drive |
| `drive_listing.txt` | verifica finale `drive-ls` |
| `sources.json` / `ATTRIBUTION.md` | fonte, autore, licenza, sha256 |
| `contact_sheet.jpg` | foglio contatti delle 20 foto |
| `zoom_check.jpg`, `portraits_check.jpg` | controllo visivo zoom e crop ritratti |

## Rerun

```bash
cd refactored/ops/jobs/presidents_family_20261206/trump_jr_stock_20261206
python3 collect_images.py     # riscarica le 20 foto e riscrive sources.json
./render_clips.sh             # ricrea le 20 clip
python3 verify_clips.py       # gate: exit != 0 se una clip è fuori profilo
./upload_to_drive.sh          # carica su Stock/Presidents/Trump/Donald Trump Jr
```

Note operative:

- `bin/admin` va eseguito con cwd `refactored/`, altrimenti non trova
  `credentials.json` (fail-closed).
- Il glitter `drive-ls` con profondità > 1 va evitato su cartelle grandi: qui
  basta `--files-only` sulla foglia.
- Le immagini sono di eventi diversi (2016–2025); la selezione scarta titoli
  senza "Trump Jr" e deduplica per evento, così non finiscono scatti di altre
  persone o 4 varianti dello stesso palco.

## Prossimi soggetti

Stessa struttura per Ivanka, Eric, Tiffany, Barron, Melania, ecc. Cambiare
`QUERIES`, prefisso dei nomi clip e `FOLDER_ID` in `upload_to_drive.sh`.
