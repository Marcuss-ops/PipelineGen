# Job chicago_drill_20261220 — clip Chicago Drill (Rap Cartel compilation)

Data: 2026-12-20 · Destinazione Drive: `Clips/Rap/Chicago Drill` = `1HdFn0qghebKVLmnhY9rTwo_RIwLexNod` (creata dentro Rap A)

## Fonti (15 video forniti dall'utente — estratti ufficiali dietro la compilation Rap Cartel)
- **FBG Duck / LaSheena Weekly (VladTV)**: `M3vZqnQxj14` (Part 9, hit confermato), `mW3rhzpjJzw` (Part 1, 2 sopravvissute sparatorie)
- **Tay Savage (VladTV)**: `_AgeQY4lN9c` (full 1h17m), `qSIsDUbD1dc` (Part 1, 1 mese per una sparatoria), `3Um69_DEaac` (clip 33s)
- **Rico Recklezz (No Jumper)**: `ydz-LhEGMJI` (full 2h53m), `lwg82pJbvw0` (clip warn Lil Jeff)
- **DJU TV**: `D7RSWws77_Y` (Lil Scoom89), `GeOKbVX2fEE` (800 TJ)
- **THF Bayzoo (No Jumper)**: `VW1ENt8HNtE` (full 3h08m)
- **BloodHound Q50 (VladTV)**: `TN8FUl2pXXI` (full 1h27m), `vd0tMc9bihk` (RIP tribute)
- **TK Kirkland (VladTV)**: `kiarrGdZPZ0`
- **Clip Vlad**: `cYtySy5vY6g`, `1FbBN3BxjbM`

## Pipeline
1. Durate via yt-dlp (15/15)
2. Trascrizioni → **15/15 OK**
3. Editoriale `gen_editorials.py` (boost: duck/lasheena/tay savage/recklezz/lil jeff/q50/von/bayzoo/scoom/oblock/hit/murder/warned…)
4. Payload → **179 segmenti consegnati** (13/13 job), copyright ON
5. Submit `clips-chicagodrill-20261220-*` (r1 11 job + r2 5 + r3 2); verify (`--inventory-scope batch_subset`) → **ok: true, 13/13, 179 segmenti, 0 issues**

## Incidenti gestiti
- **Fail-closed del builder su batch interi**: 9 file con COVERAGE_INSUFFICIENT (short <60s senza 4 finestre possibili; longform con max_gap >20–25m) → costruiti singolarmente con `--allow-low-coverage` + override registrato nel log.
- **Overflow EOF su short** (35–59s): `lwg82pJbvw0` (00:32–00:37 → micro rimosso, 2 finestre), `GeOKbVX2fEE` (00:54–01:00 → 00:54–00:58), `cYtySy5vY6g` (00:28–00:38 → 00:28–00:34), `M3vZqnQxj14` (08:37–08:46 → 08:30–08:40). Il builder può "snapppare" la finestra oltre la fine del video: servono margini ≥5s dall'EOF.
- 2 video (M3vZqnQxj14, mW3rhzpjJzw) mai submittati al primo giro per il fail-closed di batch → r2.
- Asset "inaspettati" nei folder di TN8/VW1: finestre di fallback lunghe (35s) emesse dal retry interno della pipeline → verify verde con `--inventory-scope batch_subset`.
