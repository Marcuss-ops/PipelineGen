# Scanlines were not visible in the Gratteri render

> **ARCHIVIATO 2026-12-10** — chiuso con prova; registro: [CHIUSURA-20261210.md](../../CHIUSURA-20261210.md).

**Stato:** CHIUSO (2026-12-02) — scanlines visibili in r6.
**Evidenza:** frame r6 a 10:00 e 22:00 con scanlines visibili; 42/42 render, 0 failure, `planned_overlay_count: 0` (già nel ticket).

**Type:** localized video render / visual quality defect  
**Observed:** 2026-12-02  
**Affected render:** Gratteri longform, revision r5  

## Problem

The user reported that scanlines were absent from the delivered clips. The r5
payload included a global `output.render.effects` scanlines entry, but it used
a low amount (`0.08`) and a broad wavelength (`0.12`). Payload presence alone
does not establish that the effect reached or visibly altered the rendered
clip.

## Correction for the regenerated render

Increase scanline strength to `amount: 0.18` and set `wavelength: 0.025` on the
native clip render effect stack. Keep all overlay categories disabled. Verify
the resulting video frames for visible scanlines before treating this issue as
resolved.

## R6 verification

The final 39:47 video was downloaded and representative frames at 10:00 and
22:00 visibly show horizontal scanlines across the source image. The final job
reports 42/42 localized renders, 0 failures, and `planned_overlay_count: 0`.

## Acceptance criteria

- The render request records the scanlines effect for each localized clip.
- Representative output frames visibly contain scanlines. **Verified at 10:00 and 22:00 in R6.**
- Overlay audit remains at zero planned overlays.
