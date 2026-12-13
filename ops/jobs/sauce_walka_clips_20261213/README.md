# Sauce Walka — clip per `Rap/Sauca Walka` (2026-12-13)

Destinazione: sottocartella Drive **Sauca Walka** `1s5dNl6a5PvmtoKcWxtYqeorneTFGzJ6l`,
dentro la radice canonica `Rap` (`1CsceU2THbcXuZ0w4wz7pveHtBPbT7Gyx`, albero A).
La cartella esisteva già: 265 file e 2 sottocartelle (`_excluded`, `qa-20261209`)
prima del run. `create_subfolder: false`, quindi i clip nuovi restano piatti.

Endpoint: `POST /api/clips/process` (payload `ExtractRequest`, drift source
`internal/capabilities/youtube/dto/types.go`). `strategy: verify`,
`force_keyframes: true`, `keep_audio: true`, `concurrency: 3`.

## Payload

Generati da `build_payloads.py` (verifica 4–600 s per segmento; la produzione
ha `VELOX_YOUTUBE_MAX_SEGMENT_DURATION_SECONDS=600`).

| File | Video | Clip | Hook | Micro | Totale |
|---|---|---|---:|---:|---:|---:|
| `process_mN1XTeDQgmE.json` | `mN1XTeDQgmE` — arresto federale e ruolo di Drake (17:35) | 9 | 5 | 6 | 20 |
| `process_biZLBm-iYHU.json` | `biZLBm-iYHU` — 607Unc su Sauce Walka e St. Louis (8:01) | 7 | 4 | 4 | 15 |
| `process_js_daQ-3SxY.json` | `js_daQ-3SxY` — affidavit FBI, Memphis, testimonianze (56:12) | 17 | 8 | 7 | 32 |

## Job inviati il 2026-12-13

| Job | Video | Stato |
|---|---|---|
| `job_1797169110930938967_9998b5f1` | mN1XTeDQgmE | SUCCEEDED — Drive 20/20, catalogo 20/20 |
| `job_1797169110975555070_d4915352` | biZLBm-iYHU | SUCCEEDED — Drive 15/15, catalogo 15/15 |
| `job_1797170186576841223_33806070` | js_daQ-3SxY | SUCCEEDED — Drive 32/32, catalogo 32/32 |

Totale: 67 clip, 0 fallite, `delivery.terminal: true`. `drive-ls` sulla cartella
mostra 332 file (265 di partenza + 67 nuovi). Catalogo: 67/67 `INDEXED` + `READY`,
con file Drive, transcript, embedding e `assembly_ready=true`.

Idempotency-Key: `sauce-walka-process_mN1XTeDQgmE-20261213`,
`sauce-walka-process_biZLBm-iYHU-20261213`,
`sauce-walka-process_js_daQ-3SxY-20261213`.

## Comandi

```bash
cd refactored

python3 ops/jobs/sauce_walka_clips_20261213/build_payloads.py

./scripts/with-velox-auth bash -c 'curl -sS -X POST "${VELOX_BASE_URL:-http://127.0.0.1:8000}/api/clips/process" \
  -H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN" -H "Content-Type: application/json" \
  -H "Idempotency-Key: sauce-walka-process_mN1XTeDQgmE-20261213" \
  --data-binary @ops/jobs/sauce_walka_clips_20261213/process_mN1XTeDQgmE.json'

./scripts/with-velox-auth bash -c './bin/admin drive-ls -json -folder 1s5dNl6a5PvmtoKcWxtYqeorneTFGzJ6l'
```

Non eseguito: preflight pool stock sulla cartella destinazione; verifica del
profilo video misurato delle clip nuove.
