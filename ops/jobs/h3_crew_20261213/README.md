# H3 crew / Ethan Klein — clips/process (2026-12-13)

Destinazione: `Clip/PierTv/EthanMo3` (`1UU_1Zh2C5TJT5-scqBQWp2Xf3uOkfOME`), piatte
(`create_subfolder: false`). Wire shape: `internal/capabilities/youtube/dto/types.go`.

| File | Video ID | Clip | Hook | Micro | Job | Esito |
|---|---|---|---|---|---|---|
| `process_idbhyqublpu.json` | idBHYQubLpU | 4 | 4 | 3 | `job_1797157130683108029_8704a4fe` | SUCCEEDED 11/11 Drive, 11/11 catalogo |
| `process_qxhg2zmctcg.json` | QXHG2Zmctcg | 4 | 4 | 4 | `job_1797157382304759152_86b682f1` | SUCCEEDED 12/12 Drive, 12/12 catalogo |

Totale: 23 clip in `EthanMo3` (la cartella contava 23 file dopo processing).
Idempotency-Key: `h3-idbhyqublpu-20261213`, `h3-qxhg2zmctcg-20261213`.

Payload rigenerabili con `python3 ops/jobs/h3_crew_20261213/build_payloads.py` e
`python3 ops/jobs/h3_crew_20261213/build_payload_qxhg2zmctcg.py`.

Non eseguito: preflight pool stock sulla cartella destinazione; verifica del profilo
video misurato delle clip nuove.
