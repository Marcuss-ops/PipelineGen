# Gratteri subtitles exceed the lower safe area

**Type:** subtitle layout / visual quality  
**Observed:** 2026-12-02  
**Affected render:** Gratteri longform, revision r6 (`job_1796227148282603684_b1170d46`)

## Problem

Representative frames from the final 1920×1080 video show the `subs-young`
subtitles rendered very large and close to the bottom edge. In several frames,
the last subtitle line is cut off by the frame boundary or obscures the lower
part of the source clip.

## Evidence

- Extracted final-video frames at 00:02, 10:00, 22:00 and 37:00.
- The issue is visible on both single-speaker footage and a split-screen clip.
- Burned subtitles are enabled through `output.render.subtitles` with
  `style_id: subs-young`.

## Acceptance criteria

- Two-line subtitles fit inside a defined lower safe area at 1080p.
- Long Italian lines wrap without clipping or obscuring key faces.
- Check representative source footage and split-screen scenes after rerender.
