# Garlasco — nuovi video YouTube 2026-12-19

Batch clip sui video Garlasco del 18/12/2026 (e alcuni del 16/12 non ancora in
catalogo), incluso il servizio Storie italiane con l'avvocato **Bocellari**
(`GPdIulkvPTo`, richiesto esplicitamente).

Destinazione: `Clips/Saggezza/Garlasco` (`1N-Y9TuhrMZ8Iyzq1zD0wACLbudpglGOp`),
sottocartelle per video `20261219-clips-<video_id>`.
**Policy copyright (yes):** `copyright: {"zoom_percent": 5, "mirror": true, "old_tv_audio": true}`
in tutti i payload. **Clip corte:** `max_clip: 14` -> tutti i 117 segmenti
(clip, hook, micro) hanno durata <= 14 s.

## Esito

- Video processati: **14**. Segmenti unici caricati e indicizzati: **117**.
- Job inviati: **14**. Tutti `SUCCEEDED` in 1264.8 s.
- Trascrizioni: **14/14 in italiano originale** (11 `auto_caption it`, 3 `whisper_asr`); `audit_transcripts`: 0 tradotte.
- Validazione payload: `0 violazioni`; copertura editoriale OK su 13 video, override motivato su `GPdIulkvPTo` (durata 19:36, copre 2 bucket da 10 min).
- Drive: 14 cartelle `20261219-clips-<vid>` sotto `Clips/Saggezza/Garlasco`.
- Verifica canonica (`verify-result.json`): `TOTAL jobs 14/14 segments=117 issues=0` (117 `copyright_indeterminate` di consegna, ricevuta non ancora materializzata).
- `folderhierarchy-backfill.json`: backfill archi cartelle applicato (`applied=1718`, subtree Garlasco 22 folder), necessario perche' `media_folder_edges` mancava nel DB media.

## Video processati

| Video ID | Upload | Canale | Titolo | Durata | Segmenti | Job | Stato | Cartella Drive |
|---|---:|---|---|---:|---:|---|---|---|
| `GPdIulkvPTo` | 20261218 | Rai | Garlasco, le parole dell'avvocato Bocellari  - Storie italiane 18/12/2026 | 1176s | 12 | `job_1797668478881611852_bb8b0eff` | SUCCEEDED | `1kwdn0kPfOBDaGVKDKujfiB_jQ_N0TBnL` |
| `xtW4k4GvJW0` | 20261218 | Rai | Garlasco, ancora incongruenze sull'ora del delitto - Storie italiane 18/12/2026 | 594s | 11 | `job_1797668497077267290_3f4d9384` | SUCCEEDED | `1rLKzm2RyBoTkUF2OZnI6HojEStsivRxZ` |
| `f7eiAYfVgtI` | 20261218 | Rai | Garlasco, il generale Garofano sotto accusa - Storie italiane 18/12/2026 | 568s | 11 | `job_1797668486969935723_d0669f42` | SUCCEEDED | `1by7yESPN2sbOjTez_73OU7K9j5ZxuP3l` |
| `Ebq8OM03UQs` | 20261218 | Rai | Garlasco, Garofano in Procura: "Ho sempre lavorato onestamente" - Ore 14 del 18/12/2026 | 204s | 9 | `job_1797668476865086276_363aed9f` | SUCCEEDED | `1ETkFPy7Qn26yI_oVpnHKwacUUaBkIJKm` |
| `YSSEx-9Zmeo` | 20261218 | Rai | Garlasco, colpi di scena e nuovi indagati - Patù, la passione delle idee 16/12/2026 | 291s | 9 | `job_1797668482910193427_c11cd100` | SUCCEEDED | `1mwuPulwin6lg6mZEPUw-uLeQuMLt1Ngl` |
| `n6T3XXUkZtI` | 20261218 | Rai | Delitto di Garlasco, le parole di Luciano Garofano - Patù, la passione delle idee 16/12/2026 | 96s | 7 | `job_1797668493023889097_56766389` | SUCCEEDED | `1GCbHg3pEmeRu4ZQYJWyxKIBJg0oFDm6w` |
| `eiiI0Mfadvw` | 20261218 | TG La7 | Garlasco, Soldani, ex legale di Sempio, distrugge il cellulare prima della perquisizione | 145s | 7 | `job_1797668484953062288_855ae556` | SUCCEEDED | `12uCItk008EIcS5dxWbuYu9d7rA5767Vx` |
| `5mTDifNHBqM` | 20261218 | La7 Attualità | Garlasco, le ultime notizie con Carmelo Schininà: "Si può escludere il DNA di Stasi" | 219s | 9 | `job_1797668474852956843_7131f21d` | SUCCEEDED | `1K9U5QKp7bKJV9IPxwtYtvAD8eMARI32o` |
| `kbjhBdsNkKE` | 20261218 | Tg1 | Garlasco, intercettato ex avvocato di Sempio: "Ho rotto e buttato il cellulare" | 69s | 7 | `job_1797668491003986051_1c7c0e8b` | SUCCEEDED | `1ANxwRgqukWNNizVW-By6UYBqFF6HxMjR` |
| `yGmiQweCXls` | 20261215 | Tg1 | Indagati per falsa perizia su Garlasco: esaminò il DNA sulle unghie di Chiara | 68s | 7 | `job_1797668499098568751_080f25e5` | SUCCEEDED | `1x4rcjy7TXJi0eH01naxooUyh7w3IUsyH` |
| `2zR6T7tA0_k` | 20261218 | La7 Attualità | Garlasco, il perito di Stasi, Ugo Ricci: "Risultati dell'ultima perizia categorici" | 146s | 7 | `job_1797668472833090623_aeafcb06` | SUCCEEDED | `19n1WU4ONwcLB5iO4tiXbB2DQH1RhNy1H` |
| `jYlmNTO3dl4` | 20261215 | Fanpage.it | Garofano: "A Garlasco c'erano 4 gatti e Stasi era il fidanzato" | 73s | 7 | `job_1797668488986265300_2861717a` | SUCCEEDED | `1ipt0usZg1rL59PbgJ5RRJ5rA0G_XHeEa` |
| `JQcQsGYAkWI` | 20261215 | The Social Post | "Sì, ho visto tutto". Garlasco, 19 anni dopo c'è un testimone: ha deciso di parlare | 137s | 7 | `job_1797668480896819718_573e41c2` | SUCCEEDED | `1uODOVwJ2fy0ohXa0QkpqXhF42IFHl-2G` |
| `pD6XHFkgaCQ` | 20261218 | Milano Pavia NEWS, l'informazione di MilanoPaviaTV | Delitto di Garlasco, alcune intercettazioni inguaiano gli ex legali di Andrea Sempio | 104s | 7 | `job_1797668495053181202_39462a1f` | SUCCEEDED | `1s9HUAVpqYZYiGy1gdScyQBXQo_yD8c_a` |

Totale: **117 segmenti**.

## File del batch

- `sources.json`, `make_sources.py` — metadati dei 14 video
- `transcripts/garlasco/<vid>.json`, `transcripts-index.json`
- `editorial/garlasco-<vid>.json`, `gen.py`
- `payloads/garlasco-<vid>.json`, `output/garlasco-<vid>.json`, `build_payloads.py`
- `jobs.json`, `submit.py`, `ack-<vid>.json`, `wait_all.py`, `wait-result.json`
- `verify-result.json`, `folderhierarchy-backfill.json`

## Comandi di verifica eseguiti

```bash
cd refactored
python3 ops/tools/audit_transcripts.py --job-dir ops/jobs/garlasco_youtube_new_20261219
python3 ops/jobs/garlasco_youtube_new_20261219/build_payloads.py --job-dir ops/jobs/garlasco_youtube_new_20261219 --validate-job
./scripts/with-velox-auth python3 ops/tools/clips_verify.py \
  --job-dir ops/jobs/garlasco_youtube_new_20261219 --drive \
  --allow-missing-copyright-receipt \
  --output-json ops/jobs/garlasco_youtube_new_20261219/verify-result.json
./scripts/with-velox-auth ./scripts/velox clips inspect-folder \
  1N-Y9TuhrMZ8Iyzq1zD0wACLbudpglGOp --recursive --json
```
