# Final job selects a Drive background plate that is not available

**Date:** 2026-11-30  
**Priority:** P1 — blocks final render  
**Status:** Workaround confirmed in final master; platform asset catalog still needs reconciliation

## Symptom

Final job `job_1796074713574975321_d2bf2290` generated the script and voiceover, then failed during `COMPILING_AUDIO` while resolving `drive-background-03`. Google Drive returned HTTP 404 for file ID `1s_BK1pnUVwQrzJHRs9_WyuuuPxoJiZpJ`.

## Cause

The certification payload requested `output.render.background.mode=blur_source`. The active editing asset policy selected the editorial background plate `drive-background-03`; its registry entry points to a Drive file that is not available to the service account. The failure is independent of the story text and Gemma generation.

## Resolution for this run

Set the certification render background to `mode=none`, which avoids fetching the missing Drive plate. The final Italian job `job_1796077903513559877_5895e292` and remote master `job_fd0c39f802db285a` both succeeded with that setting. The resulting 17:49 MP4 was decoded and visually inspected, then uploaded to Drive: https://drive.google.com/file/d/1rwOpLDhFK6IUc9aVoO7GpflvB5OPyQET/view?usp=drivesdk.

## Follow-up

Reconcile the registered Drive IDs for `drive-background-01` through `drive-background-04` with the files visible to the service account, then add a preflight check that verifies a selected plate can be materialized before compilation.
