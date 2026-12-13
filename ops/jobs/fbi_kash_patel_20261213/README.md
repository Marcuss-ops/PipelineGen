# FBI — clip per la cartella Clip-Rap-Fbi (2026-12-13)

Endpoint: `POST /api/clips/process` (payload `ExtractRequest`, drift source
`internal/capabilities/youtube/dto/types.go`). Destinazione per tutti e tre i
video: la cartella Drive **Clip-Rap-Fbi**
`1PrX7_8fWV3h6UpeGtOEO9YiAiha8WK01`, `create_subfolder: false`, quindi i clip
finiscono piatti nella cartella.

## Regole dell'endpoint

- Il corpo è decodificato con `DisallowUnknownFields`: un campo non previsto
  (per esempio `_comment`) fa rispondere `unknown field` e il job non parte.
  Per questo la nota sta in questo file.
- `start`/`end` accettano `SS`, `MM:SS` e `HH:MM:SS`. Qui sono in `HH:MM:SS`.
- La policy dei segmenti accetta 4–60 s: le clip di questi payload sono 6–16 s.
- `force_keyframes: true` e `keep_audio: true`. `strategy: verify`.
- L'id del clip è deterministico (`yt_<videoID>_<startSec>_<endSec>_v1`): un
  secondo invio con la stessa finestra aggiorna il clip, non lo duplica.
- `probe: true` taglia solo in locale: niente Drive, niente catalogo. Serve a
  validare le finestre prima di spendere un upload.

## Video e finestre

| File payload | Video | Clip |
|---|---|---|
| `process.json` | `SjyNZ_2vPwM` — FBI Director Kash Patel news conference | 02:58–03:07 hook fentanyl; 07:15–07:29 hook tesoro sequestrato; 07:53–08:09 hook taglia 2 milioni |
| `process_of7fzehas94.json` | `OF7FzeHAs94` | micro 02:32–02:38 estorsione in custodia ICE; micro 23:57–24:04 furti di droga ai cartelli |
| `process_smoln91argg.json` | `SmOln91Argg` | hook 2 02:42–02:56 decine di milioni in frodi e furti |

## Comandi

```bash
cd refactored

# invio
./scripts/with-velox-auth bash -c 'curl -sS -X POST "${VELOX_BASE_URL:-http://127.0.0.1:8000}/api/clips/process" \
  -H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN" -H "Content-Type: application/json" \
  -H "Idempotency-Key: fbi-process-20261213" \
  --data-binary @ops/jobs/fbi_kash_patel_20261213/process.json'

# stato
./scripts/with-velox-auth bash -c 'curl -sS "http://127.0.0.1:8000/api/jobs/<JOB_ID>" \
  -H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN"'
```

## Job inviati il 2026-12-13

| Job | Video | Stato |
|---|---|---|
| `job_1797150090276263026_a233930a` | SjyNZ_2vPwM (probe) | SUCCEEDED — solo taglio locale |
| `job_1797150878557555027_47eab054` | SjyNZ_2vPwM (3 clip) | SUCCEEDED — Drive 3/3, catalogo 3/3 |
| `job_1797150878591058516_ca33c4a7` | OF7FzeHAs94 (2 micro) | SUCCEEDED — Drive 2/2, catalogo 2/2 |
| `job_1797150878619194806_1ca477a4` | SmOln91Argg (1 hook) | SUCCEEDED — Drive 1/1, catalogo 1/1 |

Risultato: 6 file nella cartella `Clip-Rap-Fbi`, 6 indicizzati, 0 falliti.

File tagliati dal probe, prova che le finestre sono valide:

- `data/media/clips/general/yt_SjyNZ_2vPwM/yt_SjyNZ_2vPwM_178_187_v1_hook-fentanyl-per-uccidere-150-milioni-d.mp4`
- `..._435_449_v1_hook-il-tesoro-sequestrato-tra-mercedes.mp4`
- `..._473_489_v1_hook-taglia-da-2-milioni-e-canali-cripta.mp4`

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
