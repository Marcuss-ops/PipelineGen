# Fixed-media clip window exceeds the certified source duration

> **ARCHIVIATO 2026-12-10** — chiuso con prova; registro: [CHIUSURA-20261210.md](../../CHIUSURA-20261210.md).

**Stato:** CHIUSO (2026-12-10) — sentinel `SourceOutMS=0` e preflight del trim esplicito.
**Evidenza:** `go test ./internal/capabilities/scripts/ -run 'FixedMediaUnprovenanced|ApplySegmentNoVoiceoverScenesDefers'` → 2 PASS; `go test ./internal/app/modules/media/ -run TestPreflightRejectsOutOfRangeNoVoiceoverSegmentDuration` → PASS. Residuo dichiarato: rerun live senza il workaround `duration_ms: 49002`.

**Priority:** P1
**Area:** Script generation preflight, fixed-media clip audio
**Observed:** 2026-12-03
**Job:** `job_1796307352016719641_2f67df59` (v5, failed)
**Related successful job:** `job_1796308028117439827_e657ec50` (v6)

## Problem

The v5 job reached audio compilation and failed because `clip-originale-21`
requested original audio from 0 to 70,800 ms while its certified source asset
`vuqdEtl_gd0_main_02_part01` is only 49,002 ms long. The failure happened after
scene generation, TTS, and rendering work had already run.

The media catalog reports `duration_seconds: 49.002`. Adding
`duration_ms: 49002` to the v6 segment avoided the failure and the final job
succeeded. That payload change is a workaround; callers should not need to
repeat catalog metadata to prevent an out-of-range fixed-playback window.

## Evidence

The v5 job error was:

```text
scene clip-originale-21 clip vuqdEtl_gd0_main_02_part01 fixed playback validation failed:
source window [0,70800]ms exceeds original audio duration 49003ms
```

In v6, `script_params.segments[]` for `clip-originale-21` specifies
`duration_ms: 49002`; the final audio and render completed and the video was
published. See:

- `ops/jobs/gratteri_longform_20261203/gratteri-de-gennaro-listenability-chromatic-aberration-v6.generate.json`
- `ops/jobs/gratteri_longform_20261203/gratteri-de-gennaro-listenability-chromatic-aberration-v6.script.json`

## Expected behavior

When a `no_voiceover` fixed-media segment has no editorial trim, derive its
playback window from the certified physical asset duration. If a requested
window exceeds that duration, reject it in preflight with the segment, asset,
requested range, and certified duration.

## Acceptance criteria

- A full-clip `no_voiceover` segment uses the certified source duration even
  when a provisional/generated scene duration is longer.
- An explicit out-of-range `duration_ms` fails preflight before TTS or render.
- A fixture with a 49,002 ms source and a 70,800 ms provisional scene duration
  cannot fail late in `COMPILING_AUDIO`.
- A real rerun without the v6 duration workaround passes the fixed-playback
  gate.
