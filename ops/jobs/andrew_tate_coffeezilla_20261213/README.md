# Andrew Tate / Coffeezilla — clips/process (2026-12-13)

Destinazione: `Clip/PierTv/AndrewTate` (`1ER4nVLS2Pp23bgLFpKSt6LHT44uFj1i7`), piatte
(`create_subfolder: false`). Wire shape: `internal/capabilities/youtube/dto/types.go`.

| File | Video ID | Clip | Hook | Micro | Job | Esito |
|---|---|---|---|---|---|---|
| `process_e4uje8xbrus.json` | e4UJE8XbrUs | 5 | 4 | 4 | `job_1797156356731436654_14f71ab4` | SUCCEEDED 13/13 Drive, 13/13 catalogo |
| `process_iix6mio-jvk.json` | IIx6mio-Jvk | 3 | 3 | 3 | `job_1797156362245569466_692da0f9` | SUCCEEDED 9/9 Drive, 9/9 catalogo |

Totale: 22 clip nuove in `AndrewTate` (la cartella contava 52 file dopo processing).
Idempotency-Key: `at-e4uje8xbrus-20261213`, `at-iix6mio-jvk-20261213`.

Payload rigenerabili con `python3 ops/jobs/andrew_tate_coffeezilla_20261213/build_payloads.py`.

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
