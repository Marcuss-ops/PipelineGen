# H3 crew / Ethan Klein — clips/process (2026-12-13)

Destinazione: `Clip/PierTv/EthanMo3` (`1UU_1Zh2C5TJT5-scqBQWp2Xf3uOkfOME`), piatte
(`create_subfolder: false`). Wire shape: `internal/capabilities/youtube/dto/types.go`.

| File | Video ID | Clip | Hook | Micro | Job | Esito |
|---|---|---|---|---|---|---|
| `process_idbhyqublpu.json` | idBHYQubLpU | 4 | 4 | 3 | `job_1797157130683108029_8704a4fe` | SUCCEEDED 11/11 Drive, 11/11 catalogo |
| `process_qxhg2zmctcg.json` | QXHG2Zmctcg | 4 | 4 | 4 | `job_1797157382304759152_86b682f1` | SUCCEEDED 12/12 Drive, 12/12 catalogo |
| `process_l8qnm2kzgmy.json` | l8QnM2KzGMY | 3 | 3 | 3 | `job_1797157658659642096_e5993a71` | SUCCEEDED 9/9 Drive, 9/9 catalogo |
| `process_lrp2qj2pcs.json` | LrP2qj2-pcs | 5 | 4 | 4 | `job_1797157658703215339_367a6975` | SUCCEEDED 13/13 Drive, 13/13 catalogo |
| `process_m0agfpk5pr4.json` | m0AgFpK5pr4 | 4 | 4 | 4 | `job_1797158499985998281_63a14370` | SUCCEEDED 12/12 Drive, 12/12 catalogo |
| `process_wdxpspgzyk.json` | -WdXPSPgZyk | 4 | 4 | 4 | `job_1797158500057363340_93c50954` | SUCCEEDED 12/12 Drive, 12/12 catalogo |

Totale: 69 clip in `EthanMo3` (la cartella contava 69 file dopo processing).
Idempotency-Key: `h3-idbhyqublpu-20261213`, `h3-qxhg2zmctcg-20261213`,
`h3-l8qnm2kzgmy-20261213`, `h3-lrp2qj2pcs-20261213`,
`h3-m0agfpk5pr4-20261213`, `h3-wdxpspgzyk-20261213`.

Payload rigenerabili con `python3 ops/jobs/h3_crew_20261213/build_payloads.py`,
`python3 ops/jobs/h3_crew_20261213/build_payload_qxhg2zmctcg.py`,
`python3 ops/jobs/h3_crew_20261213/build_payload_l8qn.py` e
`python3 ops/jobs/h3_crew_20261213/build_payload_m0ag.py`.

Non eseguito: preflight pool stock sulla cartella destinazione; verifica del profilo
video misurato delle clip nuove.

## Output grezzo (nessun effetto)

`POST /api/clips/process` taglia e basta: `ExtractRequest` non ha un campo
effetti, e un `effects` aggiunto viene rifiutato dal decode stretto. Le clip in
questo job sono quindi pulite, senza glitch, chromatic aberration, bloom o
griglia. Non è un effetto perso: è il contratto dell'endpoint.

Per un trattamento visivo serve un passaggio separato:

- singola clip: `POST /api/clips/render` con `{"source_asset_id": "<id>", "style_id": "fx-glitch"}`;
- video lungo: payload `script.generate` con `output.render.effects`
  (`docs/operations/script-generate-payload-schema.md`).

Dettaglio: `docs/tickets/effects-subs-plate-20261213/03-clips-process-senza-effetti.md`.
