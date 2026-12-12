# Andrew Tate / Bri Stern — job chiuso 2026-12-12

## Esito
- Job: `job_1797073794924038611_5a938f0d` — **SUCCEEDED** (progress 100) alle 12:14:25Z.
- Consegna: Drive 29/29 caricati, indice 29/29 INDEXED, 0 pending, 0 failed.
- Video: https://www.youtube.com/watch?v=biUbxGn8FEA (2854s, Liz Plank).
- Cartella Drive: `AndrewTate` = `1ER4nVLS2Pp23bgLFpKSt6LHT44uFj1i7` (29 MP4, nessun duplicato).

## Contenuto
- 17 clip (28–59s) + 12 hook (11–15s) = 29 segmenti, 942s totali.
- Descrizioni lunghe (241–666 caratteri) nel campo `description`, più `summary`, `topics`, `tags`, `mentioned_people`.

## File
- `01-payload.json` — payload inviato a `/api/clips/process`.
- `02-ack.json` — ack del submit.
- `03-job-result.json` — snapshot finale completo del job.
- `04-editorial.json` — output editoriale (clip, hook, vector_description).
- `05-coffeezilla-folder.json` — sottocartella creata.
- `06-coffeezilla-sources.json` — 2 video Coffeezilla verificati + 7 fonti secondarie.
- `07-brag-sources.json` — 12 fonti delle vanterie.
- `08-retry-ack.json` — ack del retry.
- `09-pre-sync-snapshot.json` — stato catalogo prima della riparazione.
- `check-clips.sh` — ricontrolla le 29 righe (drive id + index state).

## Problema trovato e riparato
Il job falliva due volte con `delivery_timeout: drive_pending=3`.
Causa: 3 righe avevano la posizione Drive in `asset_locations` (location_kind=drive)
ma la colonna `media_assets.drive_file_id` era vuota (drift di proiezione).

Righe corrette con i dati canonici già presenti in `asset_locations`:

| asset | drive_file_id |
|---|---|
| `yt_biUbxGn8FEA_2307_2322_v1` | `1pjRjpwRuqxzBnC2TQGHxQ7SzaQ4Wsre2` |
| `yt_biUbxGn8FEA_2371_2403_v1` | `1CZBMOApfEK3TIt-om_rJj-Jjotb1J0qH` |
| `yt_biUbxGn8FEA_2666_2701_v1` | `1PdmxGwkGnOGUhKUYEE9VshwKSsM__e4W` |

Dopo la correzione la barriera di consegna è passata e il job è terminato SUCCEEDED.

## Ricerca
`POST /api/media/search` con ANN su "sventrata come un pesce minacce di morte"
restituisce le clip del video (es. `yt_biUbxGn8FEA_1490_1530_v1`). Indice ok.

## Coffeezilla
- Sottocartella pronta: "PierTv-AndrewTate - Coffeezilla" = `1huqrRnu2MTF2mO6eQlZX1pwKeGwHeIsS`.
- Sorgenti principali:
  - `BijOF8I2t_4` — "I joined Andrew Tate's cult…" (791s).
  - `e4UJE8XbrUs` — "Exposing Andrew Tate's Crypto Grift" (963s).
