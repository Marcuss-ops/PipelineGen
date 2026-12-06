# Certificazione transizioni overlay + SFX (2026-12-06)

Payload: `../test-overlay-transitions-sfx-20261206.generate.json`
Producer live: commit `1cbc5d554` (clean).

## Esito

| Prova | Job | Esito |
|---|---|---|
| pre-fix | `job_1796553158851490172_cd04f56e` | SFX corretti, ma `enter_frames` 12 finiva solo sul container della chain |
| post-fix | `job_1796553896062306392_4c55e981` | 12/8 su container **e** su entrambi i segmenti |

Verifiche sul piano del job post-fix:

- `overlay_plan.items[].motion_params` = `enter_frames: 12`, `exit_frames: 8`;
  gli stessi valori su ogni `params.chain_segments[].motion_params`.
- `audio_plan` track `SFX`: `whoosh1` a 50 ms per 400 ms a -10 dB, `whop1` a
  7.894 s per 300 ms a -12 dB — il cue di uscita termina a 8.194 s, cioè
  esattamente con l'ultimo frame dell'overlay (fine 8.194 s).
- Overlay renderizzato: 195 frame, 8.125 s, 1920x1080 (ObjectStore).
- YDIF del MP4: movimento nei frame 1–11 e fermo dal 12 → la finestra di
  ingresso da 12 frame è applicata dal renderer.

## Bug corretto

Il planner Rust timbra `enter_frames: 8` su ogni item. La proiezione Go non
sovrascriveva le chiavi esistenti, quindi `transition_in.duration_frames`
veniva scartato su tutti gli overlay normali e sui segmenti delle chain.
Ora il valore 8 è trattato come default del planner e sostituito dalla
finestra run-level; un valore diverso (animation directive) resta prioritario.

## Effetti clip: passo rimasto

Il Producer accetta e mappa i nuovi effetti (`retro_tv`, `film_halation`,
`anamorphic_streak`, `radial_blur`, `bulge`, `echo`, `twirl`, `ripple`), e il
renderer li sa abbassare (`RenderingGen` commit `1b5ef32`). Il worker in
esecuzione è però ancora quello del 2026-12-05 e risponde:

```
overlay: unsupported clip effect type "retro_tv"
```

Binari pronti in `/tmp/renderinggen.new` e `/tmp/renderinggen-queue.new`.
L'install richiede sudo con password (non disponibile da questa sessione):

```bash
sudo install -m 0755 /tmp/renderinggen.new       /usr/local/bin/renderinggen
sudo install -m 0755 /tmp/renderinggen-queue.new /usr/local/bin/renderinggen-queue
sudo systemctl restart renderinggen-queue
sudo systemctl restart renderinggen-worker
```

Poi rilanciare il render effetti:

```bash
refactored/scripts/with-velox-auth bash -c '
curl -sS -X POST "${VELOX_BASE_URL:-http://127.0.0.1:8000}/api/clips/render" \
  -H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN" \
  -H "Content-Type: application/json" \
  -H "Idempotency-Key: test-clip-effects-20261206-r2" \
  --data-binary @ops/jobs/test-clip-effects-20261206.render.json'
```
