# Longform generation reports little progress during long model stages

**Type:** job observability / generation latency  
**Observed:** 2026-12-02  
**Job:** `job_1796225111209202702_c8b72662`

## Problem

The 4,000-word Gratteri longform job remained at 5% for about twelve minutes
while `generate_scene_text` ran. Heartbeats showed that the worker was alive,
but progress stayed at 5% across scene generation, editorial enrichment, and
semantic search. The job later reached render and succeeded, so the percentage
did not communicate the real progress or long-running substage clearly.

## Acceptance criteria

- Long model stages expose their active substage and elapsed time in job status.
- Progress advances by completed scenes or completed substeps, rather than
  staying at a single percentage for the entire generation stage.
- A long-running stage distinguishes an active heartbeat from a stalled
  operation and reports the relevant timeout or retry state.
