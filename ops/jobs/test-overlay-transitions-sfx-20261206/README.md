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

## Effetti clip: deploy eseguito, verifica pixel

Il Producer accetta e mappa i nuovi effetti (`retro_tv`, `film_halation`,
`anamorphic_streak`, `radial_blur`, `bulge`, `echo`, `twirl`, `ripple`), e il
renderer li abbassa (`RenderingGen` commit `1b5ef32`). Il 2026-12-06 i binari
sono stati installati e i servizi riavviati:

- `/usr/local/bin/renderinggen` sha256 `a268917583fd…b34436`
- `/usr/local/bin/renderinggen-queue` sha256 `eb009e5e117f…5baea1`
- `renderinggen-queue` e `renderinggen-worker` active; worker pronto con
  RTX A4000, Vulkan e IPC.
- Il render di certificazione ora **passa** (prima falliva con
  `unsupported clip effect type "retro_tv"`).

Il piano inviato a Chronon contiene gli effetti (verificato in
`render_jobs.render_plan->'clip_effects'` e `prepared layers=1`, cioè gli
effetti sono agganciati alla layer `source`), ma non tutti producono pixel.
Confronto sul frame a 10 s contro il render baseline senza effetti
(`job_1796554963183105731_164972f6`, stesso sorgente):

| Effetto | Job | Diff medio RGB (frame 10 s) | Esito |
|---|---|---|---|
| `retro_tv` (amount 0.5, seed 11) | `job_1796554905430143820_a55bfb96` | 0 / 0 / 0 | no-op |
| `film_halation` (intensity 8, threshold 0.05, radius 64) | `job_1796555681134293189_f4571178` | 0 / 0 / 0 | no-op |
| `twirl` (180°, radius 1.0) | `job_1796555462161904000_65273aeb` | 0 / 0 / 0 | no-op |
| `gaussian_blur` (radius 40) | `job_1796555761246428551_54c69b62` | 16.96 / 15.22 / 15.15 | applicato |
| `vignette` (amount 1, radius 0.8) | `job_1796556171929631432_208a1d70` | 0.35 / 0.32 / 0.33 | applicato (debole) |
| `bulge` (amount 1, radius 1.0) | `job_1796556241430566586_60b98f29` | 38.33 / 34.38 / 33.91 | applicato |

Diagnosi: il lowering Producer → RenderingGen è corretto (blur, vignette e
bulge arrivano ai pixel). Il buco è nel layer stack Vulkan di Chronon
(build `d7d3b13cb`): `doctor --json` dichiara
`stylize.retro_tv` e `light.anamorphic_streak` **unsupported**
(`route=unsupported`), mentre `distort.twirl` e `light.halation` risultano
`supported` ma vengono scartati in fase di compositing. Non è quindi un
problema di payload né di installazione: serve cablare questi kind nel
effect stack nativo (o far fallire il job quando il kind non è eseguibile,
per non pubblicare un no-op silenzioso).

Riproduzione:

```bash
refactored/scripts/with-velox-auth bash -c '
curl -sS -X POST "${VELOX_BASE_URL:-http://127.0.0.1:8000}/api/clips/render" \
  -H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN" \
  -H "Content-Type: application/json" \
  -H "Idempotency-Key: test-clip-effects-20261206-r4" \
  --data-binary @ops/jobs/test-clip-effects-20261206.render.json'
```
