# King Azoulay — clip per la cartella Clip/PierTv/King Azoulay (2026-12-13)

Destinazione: cartella Drive **King Azoulay** `1RQRsDSOjyn1s1z5g8hTFBy1FOsgCOP38`
(sottocartella di `PierTv` `11QUzbvQT2scbxrDY7AKOB7CT5ZAmwc6a`), creata il
2026-12-13, `create_subfolder: false` quindi i clip restano piatti.

Endpoint: `POST /api/clips/process` (payload `ExtractRequest`, drift source
`internal/capabilities/youtube/dto/types.go`). Le regole sono le stesse descritte
in `../fbi_kash_patel_20261213/README.md` (decode stretto, id clip deterministico).

## Limite di durata

La produzione ha `VELOX_YOUTUBE_MAX_SEGMENT_DURATION_SECONDS=600` (letto da
`/proc/<pid>/environ`), quindi le clip lunghe richieste (fino a 03:04) passano.
Il default del repository è 60 s: non usare questi payload con un profilo
configurato a 60 s.

## Payload

Generati da `build_payloads.py` (verifica 4–600 s per segmento).

| File | Video | Clip |
|---|---|---|
| `process_r1d4qr1ge2y.json` | `R1D4qr1ge2Y` — confronto con Natan Marcon | 5 clip, 4 hook, 4 micro = 13 |
| `process_j7khomny-sc.json` | `j7kHomnY-sc` — Azoulay e la situazione legale | 5 clip, 4 hook, 3 micro = 12 |
| `process_g2cwtfbo15m.json` | `G2cwTFbO15M` — Azoulay e la legge | 5 clip, 4 hook, 5 micro = 14 |

## Job inviati il 2026-12-13

| Job | Video | Stato |
|---|---|---|
| `job_1797152137421949068_d13b6084` | R1D4qr1ge2Y | SUCCEEDED — Drive 13/13, catalogo 13/13 |
| `job_1797152142127950887_d4d65809` | j7kHomnY-sc | SUCCEEDED — Drive 12/12, catalogo 12/12 |
| `job_1797152147588930953_c3a53015` | G2cwTFbO15M | SUCCEEDED — Drive 14/14, catalogo 14/14 |

Totale: 39 clip, 0 fallite, `delivery.terminal: true` su tutti e tre.
`drive-ls` sulla cartella mostra 39 file.

## Comandi

```bash
cd refactored

# invio
./scripts/with-velox-auth bash -c 'curl -sS -X POST "${VELOX_BASE_URL:-http://127.0.0.1:8000}/api/clips/process" \
  -H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN" -H "Content-Type: application/json" \
  -H "Idempotency-Key: ka-r1d4qr1ge2y-20261213" \
  --data-binary @ops/jobs/king_azoulay_20261213/process_r1d4qr1ge2y.json'

# stato
./scripts/with-velox-auth bash -c 'curl -sS "http://127.0.0.1:8000/api/jobs/<JOB_ID>/full" \
  -H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN"'

# contenuto cartella
./scripts/with-velox-auth bash -c './bin/admin drive-ls -json -folder 1RQRsDSOjyn1s1z5g8hTFBy1FOsgCOP38'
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
