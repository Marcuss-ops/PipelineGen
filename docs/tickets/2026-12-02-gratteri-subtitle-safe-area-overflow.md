# Gratteri subtitles exceed the lower safe area

**Type:** subtitle layout / visual quality  
**Observed:** 2026-12-02  
**Affected render:** Gratteri longform, revision r6 (`job_1796227148282603684_b1170d46`)  
**Stato:** CHIUSO (2026-12-02) — fix `14aec4b17`, verificato sui frame di r9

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

## R9 verification (2026-12-02)

Il master r9 (`job_1796238377430963940_e846be36`, 39:47, 349.204.156 byte,
sha256 `4cf1166b…50e3`) è stato scaricato dall'artifact finale e campionato con
una griglia di 120 frame (uno ogni 20 s, contatto 5×6). I sottotitoli
`subs-young`, incluse le righe lunghe su due e tre righe, restano interamente
dentro la fascia bassa sicura: nessuna riga è tagliata dal bordo, nessun volto
nei campioni è coperto dal testo e le scene split-screen mantengono il testo
nella stessa area. Il fix `14aec4b17` è quindi confermato anche sul master
successivo a r6.

## Acceptance criteria

- Two-line subtitles fit inside a defined lower safe area at 1080p.
- Long Italian lines wrap without clipping or obscuring key faces.
- Check representative source footage and split-screen scenes after rerender.
