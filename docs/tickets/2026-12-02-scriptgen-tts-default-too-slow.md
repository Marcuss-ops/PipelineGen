# Script generation defaults to a slow TTS rate

**Type:** voiceover configuration / product default  
**Observed:** 2026-12-02  
**Affected render:** Gratteri longform, revision r4  
**Evidence:** the payload omitted `output.tts_rate`, so the adapter selected its
`-20%` default (0.8x). The rendered narration sounded substantially too slow.

## Problem

The script generation voiceover adapter silently applies a slow default when a
job omits its TTS rate. A caller can submit a longform request without noticing
that its audio will be rendered at 0.8x.

## Correction for this render

Set `output.tts_rate` explicitly to `1.1x` and regenerate the final video.

## Acceptance criteria

- The service validates and records the effective TTS rate in job metadata.
- The default rate is documented and appropriate for normal narration, or
  callers are required to specify it.
- A longform request with an explicit rate renders at that rate without falling
  back to the adapter default.
