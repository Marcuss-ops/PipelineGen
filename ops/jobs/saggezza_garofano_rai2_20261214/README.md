# Saggezza Garofano Rai2 — video Rai recenti dicembre 2026

Tagli scelti solo dalle trascrizioni API (`/api/clips/transcript`, lingua it), non visti a vista.
Limite Rai: max 15s per ogni segmento (clip, hook, micro). End entro fine reale video (lezione ffprobe del batch precedente).
Drive: Garofano `1VWuLse3zHSKTwaRgWzjTzmwemuezBay0`. Linguaggio prudente: secondo il racconto / avrebbe; nessuna colpevolezza come fatto.
Criterio "recenti": video Rai di dicembre 2026 su Garofano/Garlasco (metadati yt-dlp reali). Esclusi i 4 Rai gia fatti (35JYkgN-ubY, ZLELrjz1DBI, M521rd7e5OA, vIDUVoKggjU) e i lunghi di ottobre (ZS29-m69XXk, irn5QkrtqFw, 4LYk8VbFG9g).

## Job (jobs.json) — tutti SUCCEEDED 100%
- garofano-Hy_ZyslOgFk job_1797268579948463817_32c2fadc — 10/10 Drive (5 clip + 3 hook + 2 micro) — Tulissi/Udine, manipolazione atti Trieste 2021, Bonamelli/Palamara, riaprire i casi
- garofano-p6Cd-FIr9A0 job_1797268579986458810_8f413fc3 — 8/8 Drive (4+2+2) — Portofino 2001, Cogne, Yara/Bossetti furgone, Via Poma/Busco, corona Garlasco
- garofano-rBpcMB5jTD8 job_1797268580007869234_0ce8ed6c — 9/9 Drive (5+2+2) — Pizzamiglio, due no PM Muscio, firma Garofano su lavoro Marino/Mattei
- garofano-mIJE0jrQivU job_1797268580047391750_4c49f445 — 10/10 Drive (6+2+2) — intervista Testi: amicizia fraterna, laboratorio nipote, perizia/inversione a U
- garofano-dbiVM2ZKv-U job_1797268580075886301_a3a7eeeb — 7/7 Drive (3+2+2) — Bocellari in aula 14/05/2014, vaglio Corte su incompatibilita
- garofano-Jggdmg5NFgc job_1797268580117752382_f1a19aac — 8/8 Drive (4+2+2) — Accademia/convegni, Giardina, Orbassano 13/12/2014, silenzio Testi/Bellerio

## Verifica Drive
drive-ls --recursive Garofano: 227 mp4 totali (175 precedenti + 52 nuovi). Nuove subfolder complete: Hy 10, p6Cd 8, rBpc 9, mIJE 10, dbiVM2 7, Jggd 8 = 52/52.
payloadlint ok su 6 envelope. Nessun FAILED in questo batch. Nessun commit/push.

Copyright check 2026-12-14: payloads verified with copyright {zoom_percent:5, mirror:true, old_tv_audio:true} on all jobs of this batch. Sample frame check (Hy_ZyslOgFk 111-124 vs source, offsets 2s and 5s): clip is much closer to mirrored source (mean abs diff ~30-33) than to normal source (~61-65), so mirror treatment is present in the produced files. No reprocessing done, to avoid duplicates.
