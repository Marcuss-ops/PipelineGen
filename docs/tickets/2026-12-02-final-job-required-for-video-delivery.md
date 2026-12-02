# Make final video delivery explicit in script generation

**Type:** API and operator workflow  
**Observed:** 2026-12-02  
**Job:** `job_1796221772340512500_6ca9b0cd`

## Problem

With `output.render.enabled=true` but envelope-level `final_job` omitted, the
script job returned `SUCCEEDED` and `render_status=rendered` after rendering
42 scene assets. Its artifact manifest contained `script.json` and
`final_audio.m4a`, but no final MP4. This is easy to mistake for a completed
video when reading the success status alone.

The final longform required envelope-level `final_job=true`; that produced and
published the final MP4.

## Requested change

Make the distinction between scene rendering and final video composition
obvious at preflight and completion. When a caller requests rendered video but
omits `final_job`, return a prominent warning or fail preflight unless the
caller explicitly selects scene-only output.

## Acceptance criteria

- A successful scene-only render is clearly labeled as not containing a final
  video.
- A requested final video is not reported as complete until the final MP4 is
  present and published.
- Preflight reports the exact top-level `final_job=true` requirement.
