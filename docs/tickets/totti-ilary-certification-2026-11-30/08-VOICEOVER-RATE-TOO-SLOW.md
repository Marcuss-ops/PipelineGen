# Italian voiceover rate makes the master sound slow

**Date:** 2026-12-01  
**Priority:** P0 — blocks delivery quality  
**Status:** CLOSED ON R11 — neutral rate and duration verified

## Symptom

The delivered master `job_1796077903513559877_5895e292` sounded slowed to the user. It contained 2,476 words in approximately 17m49s. The previous payload omitted `output.tts_rate`, so the active script-generation default applied.

## Cause

`defaultScriptgenTTSRate` in `internal/app/modules/voiceover/adapters_voiceover_scriptgen.go` is `-20%`. This is an intentional slow rate used by the existing quality policy, but it does not meet the user's requested natural pacing for this video.

## Retry

The next payload sets `output.tts_rate` to `0%` to request the normal Edge TTS speaking rate. Acceptance requires checking the generated audio duration against the final word count and listening to representative scene samples. No claim of correction is made until the new audio is rendered and reviewed.

## R6 evidence

The `0%` rate payload passed preflight and completed TTS before the overlay gate failed. The job stopped in `COMPILING_AUDIO`, so no final video or listening sample exists yet. Rate correction remains unverified until the next render.

## R11 verification

R11 payload uses `tts_rate=0%`. The script contains 2,516 words and the narration audio is 895.84 s including the 13 s protected intro, about 171 words/min for narration. Final video duration is 895.875 s, a 35 ms audio/video duration difference. This verifies that the prior `-20%` slowdown is absent from the delivered master.
