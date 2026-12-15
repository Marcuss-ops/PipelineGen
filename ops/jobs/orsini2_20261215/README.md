# Alessandro Orsini — Il Fatto Quotidiano, altri 10 live, 2026-12-15 (batch 2)

Fonte: `https://www.youtube.com/@IlFattoQuotidiano/streams` (79 live con Orsini nel titolo).
Scelti i 10 live successivi più recenti dopo il batch 1 (`ops/jobs/orsini_20261215/`, 10 video, 85 clip), escluso il panel `NTDJPqtQfiI` (Festa del Fatto, 5h12m). Nessuno degli ID era già presente in payload/output/editorial in `ops/jobs/`.

Destinazione Drive: stessa cartella soggetto del batch 1, `Clips/Saggezza/Orsini` = `1ja3P7mrb-Q8ieOUy7BzQINY6rTJ5IthT` (sotto `Clips/Saggezza` `1zXTzVAzeveuzDJvwRL5lDQSDtlxmXiK4`; `validate-clips-destination.sh` segnala `DESTINATION_OUTSIDE_CANONICAL_ROOT`, stesso albero Saggezza già usato per Garlasco/Durso/altri soggetti).
Ogni video ha sottocartella `20261215-clips-<id> - <titolo>` creata dal job. Copyright: zoom 5%, mirror, old_tv_audio.
Formato: clip max 40s, hook max 15s, micro max 15s. JSON in `output/ilfatto-<id>.json`, payload in `payloads/ilfatto-<id>.json` (`POST /api/clips/process`), selezione in `editorial/ilfatto-<id>.json`, trascrizioni `transcripts/ilfatto/` (10/10 ok, italiano, 825-1134 cue), digest `digests/`.

| Video | Titolo (live) | Segmenti | Job finale | Stato | mp4 su Drive |
|---|---|---|---|---|---|
| 9anmRk2bPms | Putin's Nuclear Threat. Live with Alessandro Orsini | 8 (4,2,2) | job_1797343605242715537_d58b6802 | SUCCEEDED | 8 |
| SgxsnV4VVX0 | Putin wins elections by a landslide. Follow the live stream with Alessandro Orsini | 8 (4,2,2) | job_1797344082741353658_f4901101 | SUCCEEDED | 8 |
| LetO-hHwkZI | Houthi: l'Italia è in guerra contro l'Iran? La diretta con Alessandro Orsini | 8 (4,2,2) | job_1797343855997178601_e826d873 | SUCCEEDED | 8 |
| yzZ2NLBRdPY | The future of the war in Ukraine. Live with Alessandro Orsini | 8 (4,2,2) | job_1797344795906135928_a836dc53 | SUCCEEDED | 8 |
| lwKhJ7gxR-Q | Trump isn't stopping Putin: what's really going on? Live with Alessandro Orsini | 8 (4,2,2) | job_1797344570242879546_b5b41982 | SUCCEEDED | 8 |
| c2xW46HteIs | Heading Toward a Nuclear Attack in Ukraine? Live with Alessandro Orsini | 8 (4,2,2) | job_1797344319593809282_d372cdd0 | SUCCEEDED | 8 |
| ssBagcRPMOU | Kyiv under bombardment, Putin advances in Donbas. Live with Alessandro Orsini | 8 (4,2,2) | job_1797345530445577952_3caafa13 | SUCCEEDED | 8 |
| GkzHwd_AX8Y | How NATO deceived Russia. Live with Alessandro Orsini | 8 (4,2,2) | job_1797345050398142059_106ce49c | SUCCEEDED | 8 |
| xZT-syn17Og | Putin's fury over Kyiv. The live broadcast with Alessandro Orsini | 8 (4,2,2) | job_1797345779299240342_0f62b273 | SUCCEEDED | 8 |
| eR-MV115mTo | SAFE: Is Italy preparing for war? Live with Alessandro Orsini | 8 (4,2,2) | job_1797345279729534061_9d0b889e | SUCCEEDED | 8 |

Totale verificato su Drive (`drive-ls -folder 1ja3P7mrb-Q8ieOUy7BzQINY6rTJ5IthT -recursive -files-only`): batch 2 **80/80** mp4 (8 per sottocartella). La stessa ricognizione conferma il batch 1 ancora presente: 165 mp4 totali nella cartella Orsini (85 batch 1 + 80 batch 2).

## Note
- Durate validate dopo aggancio ai cue: 2 segmenti dichiarati 14-15s tagliati a 14s/15s dal builder; nessun segmento fuori limite finale.
- Job inviati uno alla volta con poll immediato; nessun CANCELLED in questo batch. ID finali in tabella e in `jobs.json`.
- Resta da processare: altri ~59 live Orsini sul canale (79 totali - 20 già fatti - panel escluso), con lo stesso metodo.
- Niente commit/push.
