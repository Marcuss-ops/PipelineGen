# SFX overlay lane — ticket index (2026-12-12)

> **ARCHIVIATI 2026-12-12** — i ticket 01, 02, 03 e 05 sono chiusi con prova e
> si trovano in [`archive/`](archive/). Non contano come lavoro aperto.

Goal: 300 ms entrance SFX on image/entity overlay moments, without a dead
catalog row failing the run.

## Status

| Ticket | Problem | Status |
|---|---|---|
| [01](archive/01-sfx-pool-bytes-missing.md) | 29/31 SFX assets have no bytes; Drive unreachable | **RESOLVED-ARCHIVIATO** — 344/344 indexed, all local paths present |
| [02](archive/02-clip-certification-without-drive.md) | Clips cannot be certified without Drive; Drive link gate | **RESOLVED-ARCHIVIATO** — facts measured, projection `READY`, bulk loop documented |
| [03](archive/03-ready-503-drive-checks.md) | `/ready` 503 from Drive checks on a serving server | **RESOLVED-ARCHIVIATO (Option A)** — `/ready` 200, all `drive_*` ok |
| [04](04-render-stall-native-blur.md) | `overlay.render` stalls in software backend (`native-blur` loop) | APERTO — fix in source, `chronon3d_cli` rebuild pending |
| [05](archive/05-endpoint-verification-recipe.md) | How to verify SFX on endpoints cheaply | **DONE-ARCHIVIATO** |
| [06](06-concurrent-session-stash.md) | Concurrent session stashed uncommitted files | PARTIALLY FIXED — deploy revision guard added |

## Code landed in this session (main)

| Commit | Change |
|---|---|
| `f796185a5` | 300 ms default/cap, whoosh trim, 7-family vocabulary, same-frame dedupe, flat-pool fallback |
| `d454087de` | Substitute an unmaterializable overlay cue instead of failing the run (8 probes) |
| `ab6e3d6b6` | `rehydrate-clip` measures and commits video facts |
| `eade1c75c` | `rehydrate-clip --keep-drive-binding` preserves the Drive location |
| `dbfc2faae` | Ticket closure + release attribution guard (`build-release.sh`, `deploy-release.sh`) |
| Chronon3d `5e6a76405` | `try_native_full_frame_blur` now requires `supports_native_surfaces()` |

Deployed build: version `sfx-0.3s-r2`, commit `70e7c7d4e+sfx2`
(binary sha256 `e053a52214149646…`), installed at `refactored/bin/pipelinegen`
and running under `pipelinegen.service`.

## Evidence

- **SFX catalog health (2026-12-12T10:20Z):** `index-sound-effects-drive --apply`
  indexed 344 files / 24 families, `failed=0`; `media_assets` has 344
  `sound_effect` rows and **0** missing local paths (`rows=344 missing_path=0
  missing_file=0`). Policy-family coverage: whoosh 22, impact 40, riser 3,
  transition 15, foley 39, photo 15, ui 53 (187 cues).
- **Readiness:** `GET /ready` = 200 with `drive_canary`, `drive_credentials`,
  `drive_folder`, `drive_root` and `script_generate` all `ok:true`.
- **Clip certification:** `yt_J7GpwFrGsiU_105_157_v1` is `INDEXED` + `ACTIVE`,
  so the canonical projection is `READY` (the physical legacy column stays
  `DISCOVERED` by design).
- **Blur stall root cause:** `try_native_full_frame_blur` lacked the
  `supports_native_surfaces()` guard every sibling effect has; patched in
  Chronon3d source (binary rebuild pending, see ticket 04).
- `sfx_cues: 2` in `runner: overlay plan compiled` for a clip job with
  `overlay_categories.images/phrases/entities=enabled` (run
  `run_6a705a3b-e3e9-4092-9f6e-ac2e60b5f6a5`).
- Preflight `"ok":true` for the same clip after `rehydrate-clip` measured facts
  and preserved the Drive binding.
- `TestListenGateOverlaySFXAudibleOnMaster` green: peak −14 dB, 300 ms cue,
  silence at `[2.6, 2.9) s`.
- `TestExtendAudioPlanSubstitutesUnmaterializableCue` green.
