# Vincent Fisher — clip per Clip/PierTv/AndrewPhiser/Vincent Fisher (2026-12-13)

La cartella padre dentro `PierTv` ha il nome strano **AndrewPhiser**
`19biPTaf0VCb-nclXmyZqrMn-uMlMBPlh` (vuota, confermata dall'utente). Dentro
quella e stata creata la sottocartella **Vincent Fisher**
`1K3HmRnoF003r7vN4NawoElsyca_bDZ-w`, `create_subfolder: false`, quindi i clip
restano piatti.

Endpoint: `POST /api/clips/process` (payload `ExtractRequest`, drift source
`internal/capabilities/youtube/dto/types.go`). Regole come in
`../king_azoulay_20261213/README.md`. `VELOX_YOUTUBE_MAX_SEGMENT_DURATION_SECONDS=600`
in produzione, quindi le clip da 77 a 183 s passano.

## Payload

Generati da `build_payloads.py` (verifica 4–600 s per segmento).

| File | Video | Clip |
|---|---|---|
| `process_bk_znznraik.json` | `bK_ZnZnRAIk` — il crollo del fake alpha male | 4 clip, 4 hook, 4 micro = 12 |
| `process_aivf2psj2ak.json` | `AIvF2pSJ2Ak` — estratti conto e causa Amex | 3 clip, 4 hook, 3 micro = 10 |
| `process_p7gh7szdafg.json` | `p7gH7sZDaFg` — fuga in Thailandia | 4 clip, 4 hook, 4 micro = 12 |

## Job inviati il 2026-12-13

| Job | Video | Stato |
|---|---|---|
| `job_1797153404865851081_6ef6fc42` | bK_ZnZnRAIk | SUCCEEDED — Drive 12/12, catalogo 12/12 |
| `job_1797153406915815119_9ba0ce98` | AIvF2pSJ2Ak | SUCCEEDED — Drive 10/10, catalogo 10/10 |
| `job_1797153408992363274_111574cc` | p7gH7sZDaFg | SUCCEEDED — Drive 12/12, catalogo 12/12 |

Totale: 34 clip, 0 fallite, `delivery.terminal: true`. `drive-ls` sulla cartella
mostra 34 file.

## Comandi

```bash
cd refactored

./scripts/with-velox-auth bash -c 'curl -sS -X POST "${VELOX_BASE_URL:-http://127.0.0.1:8000}/api/clips/process" \
  -H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN" -H "Content-Type: application/json" \
  -H "Idempotency-Key: vf-process_bk_znznraik-20261213" \
  --data-binary @ops/jobs/vincent_fisher_20261213/process_bk_znznraik.json'

./scripts/with-velox-auth bash -c 'curl -sS "http://127.0.0.1:8000/api/jobs/<JOB_ID>/full" \
  -H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN"'

./scripts/with-velox-auth bash -c './bin/admin drive-ls -json -folder 1K3HmRnoF003r7vN4NawoElsyca_bDZ-w'
```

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
