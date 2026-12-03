# media-constants-v1

One origin for the numbers the Go producer (PipelineGen) and the BrainRust
planner must agree on:

- the delivery frame grid (`canonical.fps_num` / `canonical.fps_den`) — the
  audio master is rounded to the same grid the video stream is encoded on;
- the fast-transition bounds and the per-preset default durations;
- the light-leak insert cap (`light_leak.max_duration_us`).

Neither language reads this JSON directly. Both read generated constants, so
a number cannot be hand-copied into one side and drift from the other:

| consumer | generated file |
|---|---|
| PipelineGen (Go) | `internal/kernel/media/mediaconstants/generated.go` |
| BrainRust (Rust) | `overlay-compiler/src/editorial_plan_v2/generated_media_constants.rs` |

## Regenerate

```bash
cd refactored
make gen-media-constants        # write both files
make gen-media-constants-check  # exit 1 when either file is stale
```

The generator is `refactored/cmd/gen_media_constants`; its rendering lives in
`refactored/cmd/gen_media_constants/mediacontracts`, which the staleness test
(`TestGeneratedFilesAreCurrent`) reuses. Editing a generated file by hand fails
that test — change this JSON and regenerate instead.

## Consumers

- `internal/kernel/media.CanonicalFPSNum` / `CanonicalFPSDen`,
  `internal/kernel/media/mediaconstants`,
  `internal/kernel/media/clipsequence.MinTransitionMS`,
  `MaxFastTransitionMS`, `MaxTransitionFractionPercent`, and the per-preset
  `DefaultDurationMS` all come from here.
- The BrainRust planner caps every light-leak insert with
  `LIGHT_LEAK_MAX_DURATION_US` from the generated Rust file, so the planner
  covers a cut with exactly the window the renderer can produce.
