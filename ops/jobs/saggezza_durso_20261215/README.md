# Barbara D'Urso — Saggezza, 12 video, 2026-12-15

Destinazione Drive: `Clips/Saggezza/Barbara D_Urso` (`1w7gEoQs7rFtbw39WVY4gNmfSAGovjFbY`).
Ogni video ha sottocartella `20261215-clips-<video_id>` creata dal job (`create_subfolder: true`).
Formato: clip principali max 40s, hook max 15s, micro 1-5 frasi (max 15s). Copyright: zoom 5%, mirror, old_tv_audio.
JSON editoriali: `output/durso-<id>.json` (`video_url`, `title`, `clips`, `hook_clips`, `micro_clips`). Payload: `payloads/durso-<id>.json` per `POST /api/clips/process`. Selezione: `editorial/durso-<id>.json`. Trascrizioni: `transcripts/durso/` (12/12 ok, italiano). Digest: `digests/durso-<id>.txt`.

I primi 8 video erano già pronti (editorial/payload/output) e sono stati inviati in questa ripresa. I 4 mancanti (`mog-ixxQlPY`, `dlgQiyG8m78`, `nxcJ3PG_fhQ`, `LhwmZJR_JLE` — trascrizione già presente) sono stati completati da digest: nuova selezione editoriale, payload generati con `build_payloads.py` (snap ai cue 4s, nessun segmento fuori limite; 2 hook dichiarati 15s tagliati a 15s/13s dal builder).

| Video | Titolo | Segmenti | Job | Stato | mp4 su Drive |
|---|---|---|---|---|---|
| mog-ixxQlPY | Il giudizio sul Tango di Barbara D'Urso e Pasquale La Rocca - Ballando con le Stelle 04/10/2025 | 8 (4,2,2) | job_1797343022783427943_67533db5 | SUCCEEDED | 8 |
| 5-EUyY22Hm8 | "Ballando con le Stelle": le polemiche tra Ornella Muti e Barbara D'Urso - Domenica In 06/12/2026 | 7 | job_1797342078899264719_2a8fffcb | SUCCEEDED | 7 |
| J3ph5yHFTqU | "Ballando con le Stelle": lo scontro Barbara D'Urso-Guillermo Mariotto - Domenica In 15/11/2026 | 8 | job_1797342179245413984_3bbcbcba | SUCCEEDED | 8 |
| dlgQiyG8m78 | Ballando, Barbara D'Urso: "Così ho respinto polemiche e cattiverie" - Porta a porta 16/12/2025 | 6 (3,1,2) | job_1797342872134286169_ccbb19ef | SUCCEEDED | 6 |
| LkRZ-X_tXDQ | Barbara D'Urso: "Ho deciso di partecipare a Ballando per il mio pubblico" - Domenica In 30/11/2025 | 7 | job_1797342282316802266_b3ff7c89 | SUCCEEDED | 7 |
| nxcJ3PG_fhQ | Ballando con le stelle: scontro tra D'Urso e Lucarelli - La volta buona 25/11/2025 | 8 (4,2,2) | job_1797343123120121776_f5fe9fed | SUCCEEDED | 8 |
| bWSKMcsZ5qk | Barbara d'Urso VS Sergio Vessicchio: "Salutame a soreta" | 4 | job_1797342382638152076_6ac6926b | SUCCEEDED | 4 |
| TiVNgBq8Sl0 | Sgarbi perde le staffe contro Barbara d'Urso, lei lo zittisce: "Vai via cafone" | 4 (2,1,1) | job_1797342539316640727_0e217612 | SUCCEEDED | 4 |
| LhwmZJR_JLE | Lite tra Barbara D'Urso e Pasquale La Rocca in sala prove a "Ballando" - La volta buona 15/12/2026 | 7 (3,2,2) | job_1797342771760205694_93f556c7 | SUCCEEDED | 7 |
| sSPFHOstS8c | Simona Ventura contro Barbara D'Urso: "Irriconoscente. Non saluta nemmeno" - La volta buona 25/11/26 | 7 | job_1797342689784054803_d58f5798 | SUCCEEDED | 7 |
| 7irNL45qZjw | Ballando, Barbara D'Urso: "Qualcuno è ossessionato da me" - La volta buona 26/10/2026 | 4 | job_1797342464080461727_30b12994 | SUCCEEDED | 4 |
| d4VXo20aJtg | Ballando, Barbara D'Urso al Tg1: "Mi sono sentita umiliata, ma tornerò" - La volta buona 18/11/2026 | 7 | job_1797342614522515516_c597d77a | SUCCEEDED | 7 |

Totale verificato su Drive (`drive-ls -folder 1w7gEoQs7rFtbw39WVY4gNmfSAGovjFbY -recursive -files-only`): **77/77** mp4, conteggi per sottocartella uguali agli attesi dei payload.
Tutti i job inviati uno alla volta con poll immediato; nessun CANCELLED in questa ripresa. Niente commit/push.
