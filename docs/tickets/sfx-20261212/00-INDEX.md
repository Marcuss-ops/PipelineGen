# SFX overlay lane — ticket index (2026-12-12)

Goal: 300 ms entrance SFX on image/entity overlay moments, without a dead
catalog row failing the run.

## Status

| Ticket | Problem | Status |
|---|---|---|
| [01](01-sfx-pool-bytes-missing.md) | 29/31 SFX assets have no bytes; Drive unreachable | OPEN |
| [02](02-clip-certification-without-drive.md) | Clips cannot be certified without Drive; Drive link gate | PARTIALLY FIXED |
| [03](03-ready-503-drive-checks.md) | `/ready` 503 from Drive checks on a serving server | OPEN |
| [04](04-render-stall-native-blur.md) | `overlay.render` stalls in software backend (`native-blur` loop) | OPEN |
| [05](05-endpoint-verification-recipe.md) | How to verify SFX on endpoints cheaply | DONE |
| [06](06-concurrent-session-stash.md) | Concurrent session stashed uncommitted files | OPEN |

## Code landed in this session (main)

| Commit | Change |
|---|---|
| `f796185a5` | 300 ms default/cap, whoosh trim, 7-family vocabulary, same-frame dedupe, flat-pool fallback |
| `d454087de` | Substitute an unmaterializable overlay cue instead of failing the run (8 probes) |
| `ab6e3d6b6` | `rehydrate-clip` measures and commits video facts |
| `eade1c75c` | `rehydrate-clip --keep-drive-binding` preserves the Drive location |

Deployed build: version `sfx-0.3s-r2`, commit `70e7c7d4e+sfx2`
(binary sha256 `e053a52214149646…`), installed at `refactored/bin/pipelinegen`
and running under `pipelinegen.service`.

## Evidence

- `sfx_cues: 2` in `runner: overlay plan compiled` for a clip job with
  `overlay_categories.images/phrases/entities=enabled` (run
  `run_6a705a3b-e3e9-4092-9f6e-ac2e60b5f6a5`).
- Preflight `"ok":true` for the same clip after `rehydrate-clip` measured facts
  and preserved the Drive binding.
- `TestListenGateOverlaySFXAudibleOnMaster` green: peak −14 dB, 300 ms cue,
  silence at `[2.6, 2.9) s`.
- `TestExtendAudioPlanSubstitutesUnmaterializableCue` green.
