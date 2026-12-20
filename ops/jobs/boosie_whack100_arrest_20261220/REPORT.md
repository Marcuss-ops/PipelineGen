# Job boosie_whack100_arrest_20261220 — consegna clip Wack 100 (arresto + beef Boosie)

Data: 2026-12-20 · Destinazione Drive: `Clips/Rap/Whack 100` = `12Xm2djLK3Tw5ZDuRJ2FEHPHXqQI5qMTn` (dentro Rap A canonico, validato)

## Selezione fonti (solo canali intervista/podcast)
- **whack100_beef** (11 video): djvlad ×4 (Wack100 su beef Boosie/Vlad, BG, gun case), No Jumper Clips ×5 (Adam & Wack su snitching Boosie), Its Up There Podcast ×1 (deal Boosie-VladTV), ALL URBAN CENTRAL ×1 (Boosie reagisce alle minacce di Wack 100)
- **whack100_arrest** (3 video): ALL URBAN CENTRAL (Aaron the Plumber risponde all'arresto), THE VILL, Twinny Twin (arresto DeKalb County, felony terroristic threats, cauzione 110k)

## Pipeline
1. Discovery: `ops/tools/youtube_search_videos.py` (query "whack 100 arrested" + "boosie whack 100 beef", `--exclude-known`)
2. Trascrizioni: `clips_fetch_transcripts.py` → **14/14 OK** (originale en, nessuna traduzione)
3. Editoriale: `gen_editorials.py` (boost: wack/boosie/snitch/paperwork/interrogation/arrest/dekalb/aaron plumber…) → `editorial/{group}-{vid}.json` con **clips ≤14s + hooks ≤12s + micro ≤10s**
4. Payload: `clips_payload_builder.py` → **195 segmenti** (133 interview, 36 hook, 26 micro), `max_clip=14`, **copyright ON su tutto** (zoom 5%, mirror, old_tv_audio)
5. Submit: `POST /api/clips/process`, idempotency `clips-wack100-20261220-*` → 14 job HTTP 200
6. Wait + verify: **ok=true, 14/14 job, 195 segmenti, 0 issues** (`verify-result.json`)

## Incidenti gestiti
- `whack100_beef--XlJY3L6Gsc` (Wack100 Reacts to Boosie "Like That"): 1° job FAILED per partial-success su micro 306–318s che sforava la durata video (316s). Fix: range corretto a 05:06–05:14, append residuo r2 (OK) e risottrazione completa r3 per identità verificabile (SUCCEEDED 12/12). I job falliti sono in `jobs-history.json`.
- Override copertura registrato per `Orvix5I42q8` (122s, nessuna finestra micro possibile): `output/*.coverage-override.json`.

## Note operative
- **copyright_receipt**: la pipeline di estrazione NON emette la ricevuta copyright nei metadati (verde ottenuto con `--allow-missing-copyright-receipt`, stesso comportamento dei batch Garlasco 19/12 e precedenti). La policy zoom/mirror/old_tv_audio è nelle payload; la prova trasformata non è registrata a catalogo.
- Cartelle output per video: `output/{group}-{vid}.json` (doc canonico con clips/hooks/micro_clips).
