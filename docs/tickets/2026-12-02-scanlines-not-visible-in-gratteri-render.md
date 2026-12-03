# Scanlines were not visible in the Gratteri render

**Type:** localized video render / visual quality defect  
**Observed:** 2026-12-02  
**Affected render:** Gratteri longform, revision r5  
**Status:** CLOSED (2026-12-02) — corrected and visually checked in revision r6 (`job_1796227148282603684_b1170d46`)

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
