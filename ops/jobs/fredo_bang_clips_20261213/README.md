# Fredo Bang — clip per `Rap/Fredo Bang` (2026-12-13)

Destinazione: cartella Drive **Fredo Bang** `1vH3zt3V5cUBF6ezIdhz_AulDbbUtfRaD`,
dentro la radice canonica `Rap` (`1CsceU2THbcXuZ0w4wz7pveHtBPbT7Gyx`, albero A).
La cartella esisteva già ed era vuota (0 file, 0 sottocartelle) prima del run.
`create_subfolder: false`, quindi i clip restano piatti.

Endpoint: `POST /api/clips/process` (payload `ExtractRequest`, drift source
`internal/capabilities/youtube/dto/types.go`). `strategy: verify`,
`force_keyframes: true`, `keep_audio: true`, `concurrency: 3`.

## Payload

Generati da `build_payloads.py` (verifica 4–600 s per segmento; la produzione
ha `VELOX_YOUTUBE_MAX_SEGMENT_DURATION_SECONDS=600`).

| File | Video | Clip | Hook | Micro | Totale |
|---|---|---|---:|---:|---:|---:|
| `process_dba-HEVuRlE.json` | `dba-HEVuRlE` — detective e processo YNW Melly (Part 6) | 4 | 4 | 3 | 11 |
| `process_Z18GZtnnINM.json` | `Z18GZtnnINM` — affari propri e Boosie (Part 5) | 4 | 3 | 3 | 10 |

## Job inviati il 2026-12-13

| Job | Video | Stato |
|---|---|---|
| `job_1797168351557409979_98030c34` | dba-HEVuRlE | SUCCEEDED — Drive 11/11, catalogo 11/11 |
| `job_1797168351600479158_dcccf5ad` | Z18GZtnnINM | SUCCEEDED — Drive 10/10, catalogo 10/10 |

Totale: 21 clip, 0 fallite, `delivery.terminal: true`. `drive-ls` sulla cartella
mostra 21 file. Catalogo: 21/21 `INDEXED` + `READY`, con file Drive, transcript,
embedding e `assembly_ready=true`.

Idempotency-Key: `fredo-bang-process_dba-HEVuRlE-20261213`,
`fredo-bang-process_Z18GZtnnINM-20261213`.

## Comandi

```bash
cd refactored

python3 ops/jobs/fredo_bang_clips_20261213/build_payloads.py

./scripts/with-velox-auth bash -c 'curl -sS -X POST "${VELOX_BASE_URL:-http://127.0.0.1:8000}/api/clips/process" \
  -H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN" -H "Content-Type: application/json" \
  -H "Idempotency-Key: fredo-bang-process_dba-HEVuRlE-20261213" \
  --data-binary @ops/jobs/fredo_bang_clips_20261213/process_dba-HEVuRlE.json'

./scripts/with-velox-auth bash -c './bin/admin drive-ls -json -folder 1vH3zt3V5cUBF6ezIdhz_AulDbbUtfRaD'
```

Non eseguito: preflight pool stock sulla cartella destinazione; verifica del
profilo video misurato delle clip nuove.
