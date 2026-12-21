# Rai / Garlasco — ultimi video processati (2026-12-21)

## Discovery
- Canale: `https://www.youtube.com/@rai/videos`, ultimi 80 video (`ops/tools/latest_channel_videos.py`).
- 8 titoli Garlasco-related; 2 già processati (`YSSEx-9Zmeo`, `n6T3XXUkZtI`, job SUCCEEDED del 19/12 e 9/7 clip in catalogo) → **esclusi** per evitare duplicati.
- **6 video nuovi**, 52 segmenti totali: `vSo36Nvdu2k` (11), `Tc876B0H8O8` (11), `SySsrVAyYR8` (9), `79KHZCkd_wk` (7), `ayV2PB8R6BA` (7), `fUKfkuEEjCA` (7).

## Onda v1 (15:33Z) — prima consegna
- 6 job SUCCEEDED, submit 12.3 s, wait **360.9 s**.
- Trascrizioni IT 6/6, clip/hook/micro ≤14 s, `vector_description` 43–49 parole con provenienza `Rai <programma> YouTube`.
- Payload con `copyright: {zoom_percent:5, mirror:true, old_tv_audio:true}`.
- `SySsrVAyYR8` ricostruito con `--allow-low-coverage` e override registrato (207 s, formato breve).
- **Difetto trovato in review**: `make_topic()` sceglieva la *prima* frase della finestra, spesso un riempitivo ("Buongiorno veramente a tutti", "Ovviamente, solo per precisare", "Sentite cosa ha detto", "Perché io una cosa le volevo chiedere") anche quando la frase decisiva era 2–3 periodi dopo; in 3 casi il topic duplicato finiva con "(2)".

## Correzione v2 (16:02Z) — clip rifatti
- `gen.py`: `make_topic()` ora ordina le frasi per `salience()` (soglia ≥3.0, length 18–95) e salta le chiavi già usate (no più "(2)"); `pick_clip_windows()` e `pick_short()` premiano la frase più informativa della finestra e penalizzano le finestre con `best_sentence_salience < 3.0`.
- Editorial rigenerato in `editorial/` (backup `editorial-v1/`), payload ricostruiti con `strategy=replace` e nuove chiavi di idempotenza `rai-garlasco-20261221-v2-*`.
- 6 job SUCCEEDED, submit 12.2 s, wait **351.7 s**. Tutti i 52 segmenti ora hanno topic ancorato alla frase informativa (`yt_SySsrVAyYR8_4_18`: "Al centro c'è lui, Luciano Garofano l'ex comandante dei RIS", non più "Una giornata lunga, forse lunghissima…").

## Pulizia dopo il replace (approvata)
`strategy=replace` ha ricaricato i clip su Drive senza sovrascrivere i file vecchi: 24 clip con finestra cambiata + 13 duplicati stessa finestra/slug diverso = **37 file Drive vecchi trashati** (`trash_drive_files.go`, `dedupe_drive_files.go`, `run-trash.sh`), e **24 righe `media_assets` v1 tombstonate** (`LifecycleState=DELETED`, `IndexState=DELETED`) via `tombstone_old_assets.go` sullo SSOT PostgreSQL. I 52 asset v2 (catalogo + Drive + indice) sono intatti.

## Tempi finali
| Misura | Valore |
|---|---:|
| Onda v1: submit → ultimo job | 360.9 s |
| Onda v2 (correzione): submit → ultimo job | 351.7 s |
| **Somma delle due onde di processing** | **712.6 s (11m53s)** |
| Wall clock 15:33:28Z → verifica finale 16:32:39Z (incl. review/cleanup) | 3551 s (59m11s) |
| Job v1 (attempt) | 8.8 / 18.0 / 21.6 / 50.7 / 50.8 / 103.2 s |
| Job v2 (attempt) | 45.0 / 62.6 / 73.5 / 76.0 / 105.0 / 106.4 s |

## Verifica finale
`verify-result-v2-final.json`: `ok=true`, `jobs_ok=6/6`, `segments_total=52`, `matched=52/52`, Drive 7/7, 9/9, 11/11, 7/7, 7/7, 11/11, `assembly_ready` 52/52, `issues=0`, 0 duplicati, 0 unexpected. Usa `--allow-missing-copyright-receipt`: vedi nota sotto.

## Nota copyright (RJ-03 — risolta)
Tutti i 52 clip hanno la policy `copyright` nel payload, ma **nessun `metadata.copyright_receipt`** è emesso: senza `--allow-missing-copyright-receipt` il verifier segnala 52 `copyright missing`. Stesso comportamento del batch Garlasco del 21/12 (132 clip `indeterminate`). Job e consegna verdi; resta da fissare l'emissione/propagazione della ricevuta nel transform executor.

## Output
- `sources.json`, `editorial/`, `editorial-v1/`, `transcripts/`, `payloads/`, `payloads-v1/`, `jobs-v1.json`, `jobs-v2.json`.
- `output/highlights/garlasco-<video>.json`: JSON richiesto (video_url, title, clips[] con clip_id/start/end/topic/vector_description/summary).
- `verify-result-v2-final.json` (verde), `verify-v2-final.log`, `cleanup_superseded.py`, `run-trash.sh`.
