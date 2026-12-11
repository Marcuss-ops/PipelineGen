# Mixed chain window overlaps a map card and fails the whole job at COMPILING_AUDIO

> **ARCHIVIATO 2026-12-10** — chiuso con prova; registro: [CHIUSURA-20261210.md](../../CHIUSURA-20261210.md).

**Stato:** CHIUSO (2026-12-05) — catene e mappe non si sovrappongono più nel planner/validator.
**Evidenza:** `cargo test -p overlay-compiler --lib cumulative_chain --offline` → 5 PASS, 0 FAIL.

**Priority:** P0  
**Area:** Overlay plan compilation, BrainRust editorial plan v2, map/chain timing  
**Reproduced:** 2026-12-05, RT-001 runtime certification (second fresh run)  
**Evidence:** `ops/jobs/runtime_editorial_certification/results/rt001-runtime2-20261205T150448Z-29040/status-payload.json`; job `job_1796483089076443143_753ad020`, run `run_56787b4a-7862-4099-a82a-3fa06f635ef7`

## Problem

The job generated all 5 scenes, completed the voiceover, then failed during
overlay compilation before rendering:

```
status=FAILED stage=COMPILING_AUDIO code=ENQUEUE_FAILED
overlay plan: compile v2: semantic-engine editorial plan worker:
editorial plan: invalid plan.items.static__dopo-il-matrimonio-nel-1970-al-bano-e-romina-pow__mixed-chain__01:
chain window [38520000,80898770) overlaps item "static__francia__map__01" [67945838,75945838)
(class=deterministic_contract)
```

The mixed chain spans **38.52 s → 80.90 s** (42.4 s) and swallows the France
map card at **67.95 s → 75.95 s**. The plan validator treats a chain window as
the editorial owner of its time range and fails closed instead of resolving
the collision. A text/voiceover-correct job therefore produces no video.

## Root cause / expected owner

- `BrainRust/overlay-compiler/src/editorial_plan_v2/planner/coalesce.rs`:
  coalescing reserves fused chain windows against non-chain items, but
  **resolved maps are explicitly exempt** ("maps, which must survive for
  rendering and category certification"). That leaves the map inside the
  chain window.
- `BrainRust/overlay-compiler/src/editorial_plan_v2/response.rs`: the
  validator then rejects the plan (`chain window [...] overlaps item ...`).
  It correctly refuses to render an overlay that would be hidden, but no
  upstream stage trims/splits the chain around the map or moves the map.
- `refactored/internal/capabilities/scripts/overlayplan/freeze.go` and the
  semantic render bundle are the Go side that seals the plan; they must not
  receive a plan that already violates this invariant.

This is a scheduling conflict between two legitimate editorial items, not a
data-quality problem: the chain and the map are both wanted, and the chain
grew over a resolved map because it was coalesced after map placement.

## Impact

- RT-001/RT-011 cannot be certified on this text: the job fails after paying
  for text, NER, images and TTS.
- The failure is content-dependent: earlier RT-001 runs with the same brief
  and model succeeded, so a green run does not prove the path is stable.
- A retry regenerates the text and can silently change the overlay layout,
  which makes the regression gate non-deterministic.

## Acceptance criteria

1. A mixed chain never overlaps a map card: the planner trims/splits the
   chain, moves the map, or drops the colliding chain segment, and the job
   proceeds.
2. If the conflict is genuinely unresolvable, the error names the scene, the
   chain, the map and the exact windows (it already does) and the job does not
   lose the generated text/TTS.
3. A regression test places a long `mixed_chain` and a map in the same scene
   and asserts a valid plan (no `chain window ... overlaps item`).
4. RT-001 runtime with maps enabled completes; the current workaround is
   `script_params.overlay_group_limits: {"maps": 0}`, which disables the map
   lane rather than fixing the collision.

## Notes

No code was changed while opening this ticket. The failed run is intentionally
kept as evidence; the next certification retry may disable maps to isolate the
editorial pipeline, but that is a workaround, not a certification of the map
path.

## Resolution (2026-12-05)

Planner now treats a cumulative chain's authored pauses as the occupied time, so a map in a pause is kept and one that lands on a segment is moved to the nearest free pause; the validator applies the same rule. Regression tests `cumulative_chain_keeps_a_map_in_an_authored_pause` and `cumulative_chain_moves_a_map_off_a_segment_into_a_pause` assert a valid sealed plan. Full `cargo test -p overlay-compiler` passes (34 contract tests + planner suite).

Runtime evidence: run `rt001-maps-on9-20261205T174032Z-7624` completed the full job (main `job_1796491935393439172_d10c2328`, warm `job_1796492074319554787_5349c38f`) through overlay compilation with no chain/map overlap; the payload does not disable the map lane.
