# TICKET — verbatim clip payload did not preserve clip duration

**Date:** 2026-11-30  
**Priority:** P2 — invalid certification payload shape  
**Status:** CLOSED FOR CURRENT VIDEO — normal Gemma scene generation used

## Evidence

Job `job_1796076078722005634_c4b1036d` failed in `COMPILING_AUDIO` with
`scene scene-01 clip yt_J7GpwFrGsiU_105_157_v1 has no usable duration`. The
payload combined `source_text_verbatim=true` with source clip IDs; this shape
did not preserve the clip duration in the canonical plan.

## Resolution

The final Italian payload uses normal generated scene text
(`source_text_verbatim=false`) and retains the fixed five-scene story prompts.
Do not reuse the failed verbatim payload for the final job.

## Acceptance

- [x] The final payload uses generated text rather than the verbatim clip path.
- [x] Each scene has an explicit clip duration from the indexed media catalog.
- [x] No further code change is required for the current final video.
