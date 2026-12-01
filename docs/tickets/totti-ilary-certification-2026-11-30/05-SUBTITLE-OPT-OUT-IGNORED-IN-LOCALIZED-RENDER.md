# TICKET — `subtitles.enabled=false` did not suppress source transcript burn-in

**Date:** 2026-11-30  
**Priority:** P0 — corrupts the final picture when captions are explicitly disabled  
**Status:** CLOSED — fix deployed and final video verified live

## Evidence

Final job `job_1796076168469768193_fceeec2b` succeeded with the payload setting
`output.render.subtitles.enabled=false`, but frames from its MP4 still showed
Italian ASR captions. The original YouTube source clip had no burned captions.
The localized render path always resolved and wired an ASS track, so a false
subtitle flag never reached the subtitle wire/renderer.

The first attempted workaround skipped localized renders. The final-job guard
then correctly rejected `job_1796077323207959526_fe9dd601` in
`PUBLISHING_DOCUMENTS`: a clip-only scene must have a certified rendered clip
and may not pass the unmodified source clip to the runtime.

## Fix

Carry `DisableSubtitleBurn` from `output.render.subtitles.enabled=false` through
the localized-render adapter, localization service, sealed render plan and its
fingerprint. The renderer still creates the certified video, but skips ASS
wiring and passes no subtitle artifact to the render executor. It also skips
subtitle artifact upload. Keep the subtitle track references for provenance.

## Verification

- `TestLocalizedClipRenderer_DisableSubtitleBurnStillProducesCertifiedClip`
  proves the subtitle wire is not called and a certified video is still returned.
- `TestLocalizeInputPreservesSubtitleBurnOptOut` proves the adapter carries the
  opt-out and suppresses subtitle artifact upload.
- Targeted renderer, adapter, localization and scripts tests pass.
- Final job `job_1796077903513559877_5895e292` succeeded with
  `expected=5`, `successful=5`, `failed=0`; remote master job
  `job_fd0c39f802db285a` succeeded.
- The final MP4 fully decodes, is 17:49 H.264/AAC at 1920×1080, and frame
  inspection of both a localized source clip and the assembled master confirms
  no subtitle text is burned in. Output SHA-256:
  `b3e49288b50f58827eca264616ccff57fea193db014e181239ecb3cab2186735`.
- Uploaded to Drive:
  [Totti e Ilary — master finale IT](https://drive.google.com/file/d/1rwOpLDhFK6IUc9aVoO7GpflvB5OPyQET/view?usp=drivesdk)
  (file size 235,893,576 bytes; metadata verified).

## Acceptance

- [x] Disabled subtitles do not invoke the ASS wire.
- [x] The output remains a certified localized clip for final-job assembly.
- [x] Subtitle opt-out changes the render fingerprint.
- [x] Live Italian final job has no burned subtitles and completes publication.
