# Sauce Walka — Feds EXPOSE Sauce Walka PIMped His BabyMomma (4C6p1AY95yg)

**Data:** 2026-12-10
**Video:** https://www.youtube.com/watch?v=4C6p1AY95yg
**Canale:** End Of Sentence (durata 1544 s)
**Destinazione:** `1s5dNl6a5PvmtoKcWxtYqeorneTFGzJ6l` — `Clips/Rap/Sauca Walka`
(cartella esistente, piatta: nessuna sottocartella per video)

## Esito

- Job: `job_1796894130984439807_fae7384a` — **SUCCEEDED**
- Segmenti: **28/28 processati**, 0 saltati, 0 falliti
  - 16 momenti (`celebrity_interview`)
  - 6 hook (`hook`, max 15 s)
  - 6 micro (`micro_clip`, max 20 s)
- Delivery: **28 file caricati su Drive, 28 indicizzati**, 0 pending/failed
- Ricerca media `source_id=4C6p1AY95yg`: **28 hit**
- Nessuna collisione di nome: 28 ID e 28 filename univoci.
- Spot-check durate: 50 s, 95 s, 13 s, 17 s (esatti rispetto al payload).

## Avvisi editoriali

Cinque momenti superano il target di 60 s e sono stati **mantenuti come
forniti** (nessun taglio silenzioso):

| clip_id | finestra | durata |
|---|---|---|
| 4 | 05:00–06:02 | 62 s |
| 5 | 06:16–07:51 | 95 s |
| 8 | 11:52–12:55 | 63 s |
| 11 | 15:16–16:18 | 62 s |
| 12 | 16:45–17:53 | 68 s |

Se servono tutti ≤60 s, vanno spezzati o accorciati e ritagliati in un secondo
passaggio.

## Problema risolto durante il job

Il primo tentativo (`job_1796891718773243139_183da285`) è fallito con
`Requested format is not available` su tutti i 28 segmenti:

- il downloader forzava `--extractor-args youtube:player_client=android_creator`
  (fallback `web_embedded`, `mweb`); per questo video **nessun client forzato**
  espone formati scaricabili, mentre la selezione automatica di yt-dlp trova
  `299+140`;
- il taglio di sezione HLS andava inoltre in SIGSEGV con ffmpeg 4.4.2
  (`exit -11`), mentre il build 8.1.4 completa il taglio.

Fix applicato:

- `youtube_player_client_primary: "default"` in `config.yaml` → il builder
  omette l'override `player_client` e lascia scegliere a yt-dlp;
- `YTDLP_FFMPEG_PATH` nel drop-in systemd punta a
  `bin/ffmpeg-nvenc/ffmpeg` (8.1.4);
- test `TestCommandBuilder_PrimaryPlayerClientAuto` in
  `internal/platform/ytdlp/cmd_builder_test.go`.

## File del job

- `source.json` — JSON editoriale normalizzato (28 segmenti)
- `build_payload.py` — validazione e costruzione del payload
- `payloads/4C6p1AY95yg.json` — payload inviato a `POST /api/clips/process`
- `segments/4C6p1AY95yg.json` — soli segmenti API
- `output/4C6p1AY95yg.result.json` — risultato del job
- `job_final_raw.json` — risposta completa di `/api/jobs/{id}/full`
- `job_id.txt` — job id terminale
