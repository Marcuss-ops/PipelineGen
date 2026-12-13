# Wes Watson — clip per Clip/PierTv/WesWatson (2026-12-13)

Destinazione: cartella Drive **WesWatson** `1Ox8UA8yveAtXOaZLd89zASQGRsJ9264a`
(sottocartella di `PierTv` `11QUzbvQT2scbxrDY7AKOB7CT5ZAmwc6a`), era vuota.
`create_subfolder: false`, quindi i clip restano piatti.

Endpoint: `POST /api/clips/process` (payload `ExtractRequest`, drift source
`internal/capabilities/youtube/dto/types.go`). Regole come in
`../king_azoulay_20261213/README.md`. `VELOX_YOUTUBE_MAX_SEGMENT_DURATION_SECONDS=600`
in produzione, quindi le clip lunghe (fino a 257 s) passano.

## Payload

Generati da `build_payloads.py` (verifica 4–600 s per segmento).

| File | Video | Clip |
|---|---|---|
| `process_l4ps-im9dfc.json` | `L4PS-Im9Dfc` — filmato trapelato con l'ex Angie | 4 clip, 4 hook, 4 micro = 12 |
| `process_md4n_zwt5mi.json` | `Md4N_ZWT5mI` — condanna in aula a Miami-Dade | 3 clip, 3 hook, 3 micro = 9 |
| `process_8njaw8xzyve.json` | `8njAW8xzyVE` — accusa di complotto dal carcere | 4 clip, 4 hook, 3 micro = 11 |
| `process_esfwvokhvls.json` | `EsfwvoKhVls` — inchiesta sui suoi milioni | 3 clip, 4 hook, 3 micro = 10 |

## Job inviati il 2026-12-13

| Job | Video | Stato |
|---|---|---|
| `job_1797154496338547086_8af611f9` | L4PS-Im9Dfc | SUCCEEDED — Drive 12/12, catalogo 12/12 |
| `job_1797154498408219885_4fd0f596` | Md4N_ZWT5mI | SUCCEEDED — Drive 9/9, catalogo 9/9 |
| `job_1797154500483345734_7c2dcb0c` | 8njAW8xzyVE | SUCCEEDED — Drive 11/11, catalogo 11/11 |
| `job_1797154502542790937_6b794750` | EsfwvoKhVls | SUCCEEDED — Drive 10/10, catalogo 10/10 |

Totale: 42 clip, 0 fallite, `delivery.terminal: true` su tutti e quattro.
`drive-ls` sulla cartella mostra 42 file.

## Comandi

```bash
cd refactored

./scripts/with-velox-auth bash -c 'curl -sS -X POST "${VELOX_BASE_URL:-http://127.0.0.1:8000}/api/clips/process" \
  -H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN" -H "Content-Type: application/json" \
  -H "Idempotency-Key: ww-process_l4ps-im9dfc-20261213" \
  --data-binary @ops/jobs/wes_watson_20261213/process_l4ps-im9dfc.json'

./scripts/with-velox-auth bash -c 'curl -sS "http://127.0.0.1:8000/api/jobs/<JOB_ID>/full" \
  -H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN"'

./scripts/with-velox-auth bash -c './bin/admin drive-ls -json -folder 1Ox8UA8yveAtXOaZLd89zASQGRsJ9264a'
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
