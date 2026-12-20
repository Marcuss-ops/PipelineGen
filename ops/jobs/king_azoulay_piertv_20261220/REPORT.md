# Job king_azoulay_piertv_20261220 — nuovi clip King Azoulay (PierTv)

Data: 2026-12-20 · Destinazione: `Clip/PierTv/King Azoulay` = `1RQRsDSOjyn1s1z5g8hTFBy1FOsgCOP38` (subfolder piatta, `create_subfolder: false`, stesso tipo del job 2026-12-13)

## Contesto
Nuovo ciclo storico: King Azoulay (Ben Azoulay) è stato **sconfitto per KO da Natan Marcon** (Misfits Boxing) dopo lo sputo in faccia alla conferenza stampa. Selezionati 6 video nuovi (nessuno dei 3 già processati il 13/12).

## Fonti (solo canali intervista/commentario)
| Video | Canale | Durata | Segmenti |
|---|---|---|---|
| `Eey2rIj_OcA` — RUSHED To HOSPITAL After Getting DESTROYED | Jon Bravo Films | 10:23 | 13 (5 clip / 4 hook / 4 micro) |
| `0iV86_sHiX4` — ATTACKED ME & NOW It's TIME for REVENGE | Jon Bravo Films | 14:46 | 12 (4/4/4) |
| `qHb2Oeo_g6A` — BRUTALLY DESTROYED at His Own Press Conference | daddywelz | 13:51 | 13 (5/4/4) |
| `YbnvhkBfnGE` — Got Absolutely HUMILIATED | JD Delay | 13:48 | 13 (5/4/4) |
| `pVyHaNQSPPQ` — NATAN MARCON ON FIGHTING KING AZOULAY (intervista) | Fred Talks Fighting | 06:01 | 10 (4/3/3) |
| `gsiA5RTUfDc` — KING AZOULAY ON FIGHTING NATAN MARCON (intervista) | Fred Talks Fighting | 10:47 | 12 (4/4/4) |

Nota: `SVwtZKIZJ1c` (WADE'S WORLD) scartato in discovery-check: è un re-cut tradotto dello stesso video Jon Bravo `0iV86_sHiX4`.

## Pipeline
1. Discovery `youtube_search_videos.py` (query "king azoulay", sort date, `--exclude-known`) → 30 candidati
2. Trascrizioni `clips_fetch_transcripts.py` → 6/6 OK (originale en; l'editoriale è in italiano con `texts.language_code: "it"` come da tipo)
3. Editoriale manuale da transcript → `build_payloads.py` (stesso wire shape di `king_azoulay_20261213`, categorie `news_clip` / `news_hook` / `news_micro`, clip 46–240s entro il cap di produzione 600s)
4. Submit `POST /api/clips/process`, idempotency `ka-piertv-20261220-<vid>` → 6× HTTP 200
5. Wait (`clips_wait.py --resume` dopo il primo timeout di poll) → **6/6 SUCCEEDED, Drive 73/73, indice 73/73**
6. Verify `clips_verify.py` → **ok: true, 6/6 job, 73 segmenti, 0 issues** (exit 0)

## Job
Vedi `jobs.json` (job_id per video). Nessun fallimento: zero retry degradati.

## Note
- Il tipo PierTv **non** prevede il blocco copyright (zoom/mirror/old_tv_audio): payload identici al 13/12.
- I payload originali restano come `process_<vid>.json`; in `payloads/<vid>.json` le copie con la convenzione richiesta dal verify.
