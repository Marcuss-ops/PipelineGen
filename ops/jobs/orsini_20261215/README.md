# Alessandro Orsini — Il Fatto Quotidiano, 10 live, 2026-12-15

Fonte: `https://www.youtube.com/@IlFattoQuotidiano/streams` (79 live con Orsini nel titolo; scelti i 10 più recenti, tutti nuovi rispetto ai job locali in `ops/jobs/`).
Cartella Drive creata prima dei job: `Clips/Saggezza/Orsini` = `1ja3P7mrb-Q8ieOUy7BzQINY6rTJ5IthT`, sotto `Clips/Saggezza` (`1zXTzVAzeveuzDJvwRL5lDQSDtlxmXiK4`). `validate-clips-destination.sh` risponde `DESTINATION_OUTSIDE_CANONICAL_ROOT`: è lo stesso albero Saggezza già usato per cartelle soggetto come Gerry Scotti, Garlasco, Malanga.
Ogni video ha sottocartella `20261215-clips-<id> - <titolo>` creata dal job. Copyright: zoom 5%, mirror, old_tv_audio.
Formato: clip max 40s, hook max 15s, micro max 15s. JSON in `output/ilfatto-<id>.json`, payload in `payloads/ilfatto-<id>.json` (`POST /api/clips/process`), selezione in `editorial/ilfatto-<id>.json`, trascrizioni `transcripts/ilfatto/` (10/10 ok, italiano), digest `digests/`.

| Video | Titolo (live) | Segmenti | Job finale | Stato | mp4 su Drive |
|---|---|---|---|---|---|
| giRXh0DuaGs | Putin is preparing for nuclear war | 8 (4,2,2) | job_1797338260565122244_9feabbc9 | SUCCEEDED | 8 |
| hhb8ZPIYHG4 | Putin's fury and Zelensky's winter | 8 (4,2,2) | job_1797338613083256271_a68e666b | SUCCEEDED | 8 |
| HMv2sddRTfE | Putin destroys Ukraine | 9 (5,2,2) | job_1797338813596100489_66ab5849 | SUCCEEDED | 9 |
| t8CgW4fnDLE | Ukraine, the war will get worse | 8 (4,2,2) | job_1797339740980459932_83e846cb | SUCCEEDED | 8 |
| 9FHlllwVmaE | The cognitive war against Italy | 9 (5,2,2) | job_1797338481194660246_97b42c7a | SUCCEEDED | 9 |
| QxrvWK5YIk8 | Zelensky desperate without Patriots | 8 (4,2,2) | job_1797339268511755297_86354f5a | SUCCEEDED | 8 |
| s9lb7aeJyK8 | Russia-Ukraine: When will the war end? | 8 (4,2,2) | job_1797339495234109499_47c54110 | SUCCEEDED | 8 |
| oq_etVGj0tw | Zelensky stares into the abyss | 9 (5,2,2) | job_1797339042921929670_7cda75d7 | SUCCEEDED | 9 |
| FipPwMFHJzo | A desperate Zelensky threatens Europe | 9 (5,2,2) | job_1797338587958900548_3cb44ce5 | SUCCEEDED | 9 |
| b-Y54OWpqbY | The diesel war: Trump threatens Ukraine | 9 (5,2,2) | job_1797338562848748777_d84a24e6 | SUCCEEDED | 9 |

Totale verificato su Drive (`drive-ls -folder 1ja3P7mrb-Q8ieOUy7BzQINY6rTJ5IthT -recursive -files-only`): **85/85** mp4, conteggi per sottocartella uguali agli attesi.

## Note
- I primi invii sono stati annullati (CANCELLED) per riavvii del server il 2026-12-15 (12:24–12:32). Reinviati uno alla volta con nuove chiavi di idempotenza finché SUCCEEDED; ID finali in tabella e in `jobs.json` (`ack-*.json` per gli invii intermedi).
- Durate validate dopo aggancio ai cue: nessun segmento fuori limite (clip ≤40s, hook/micro ≤15s).
- Altri live Orsini disponibili sul canale (79 trovati): si possono processare allo stesso modo creando altre sottocartelle in `Clips/Saggezza/Orsini`.
