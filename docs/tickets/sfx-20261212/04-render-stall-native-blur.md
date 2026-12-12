# 04 — `overlay.render` stalls in the software backend (`native-blur` loop)

Status: OPEN
Date: 2026-12-12
Area: RenderingGen / chronon3d software backend

## Symptom

A 52 s clip job (`sfx-ie-run2`) reached the overlay render and then stopped
making progress:

```text
job=run_6a705a3b-e3e9-4092-9f6e-ac2e60b5f6a5:item:000:…:render:3b34ab96241ed213
elapsed=17m45s frames_done=207 frames_total=239 progress=86.6% note=no_new_frames backend=software
```

The child process `chronon3d_cli render …` was alive at ~1022 % CPU and kept
logging, every few seconds:

```text
[error] [native-blur] radius=12 derived_box_radius=15 failed:
RenderBackend::create_surface: native surfaces are not supported
```

Rendering stayed at 207/239 for 17+ minutes; it never failed on its own and the
script job stayed `RUNNING`. The SFX lane is **not** involved: the overlay plan
had already compiled correctly (`sfx_cues: 2`).

There is also no public cancel route: `POST /api/script/jobs/<id>/cancel`
returns `404 page not found`. The render row had to be failed directly in
`render_jobs` and the child killed by pid.

## Resolution (step by step)

1. Reproduce in isolation with the persisted plan:
   ```bash
   d=/tmp/renderinggen/jobs/run_6a705a3b-e3e9-4092-9f6e-ac2e60b5f6a5:item:000:static__quando-entra-una-fotografia__mixed-chain__01:render:3b34ab96241ed213
   /usr/local/bin/chronon3d_cli render --plan "$d/plan.json" \
     --assets-root "$d" --backend software -o /tmp/out.mp4 \
     --prepared-package "$d/prepared.json" --report --hardware none \
     --encoder-backend pipe --gpu-hot-path-mode auto --pipe-pixfmt nv12
   ```
   Attach `perf`/`gdb` when it stops advancing; the repeated `native-blur`
   message points at `RenderBackend::create_surface` being called on a backend
   that does not implement native surfaces, likely in a retry loop.
2. Fix the blur path so a failed native surface degrades once (CPU box blur)
   instead of retrying every frame; the derived radius 15 must not re-enter
   `create_surface` after the first failure.
3. Until the fix ships, avoid the container-level settings that trigger it in
   endpoints: reduce/disable `overlay_style` blur (radius 12) for test payloads,
   or run with the Vulkan daemon (`--backend vulkan --gpu-device 0`) where
   native surfaces are supported.
4. Add a watchdog: if `progress_frames_done` does not advance for N minutes,
   fail the render with a typed error instead of holding the job lease. Current
   worker heartbeats keep the lease alive, so `lease_until` never expires.
5. Add a cancel API for script jobs that propagates to the render job and kills
   the child process; the DB should record `error_code=CANCELLED`.
6. Add a regression test that renders a short plan containing the radius-12
   blur on the software backend and asserts progress completes or fails fast.

## Acceptance criteria

- [ ] The failing plan renders to completion (or fails fast) on `--backend software`.
- [ ] No repeated `native-blur … native surfaces are not supported` loop.
- [ ] A stalled render is failed by a watchdog within a bounded time.
- [ ] `POST /api/script/jobs/<id>/cancel` exists and stops the render child.
