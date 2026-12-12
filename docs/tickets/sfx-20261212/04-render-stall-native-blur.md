# 04 — `overlay.render` stalls in the software backend (`native-blur` loop)

Status: FIXED IN SOURCE — chronon3d_cli rebuild/deploy pending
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

## Root cause (found 2026-12-12)

`try_native_full_frame_blur`
(`Chronon3d/src/render_graph/nodes/effect_stack_node_native_filter.cpp`) was
the only native effect without the canonical capability guard:

```cpp
if (!ctx.backend || !ctx.backend_stats_api()->supports_native_surfaces() ||
    !ctx.surface_registry || effect_stack.size() != 1) {
    return false;
}
```

Every sibling (`try_native_full_frame_sdf_bevel`, the `native_detail` glow /
bloom / halation / shadow routes) already had it. On the software backend the
blur branch therefore allocated registry handles and called
`RenderBackendSurfaceApi::create_surface`, which is exactly the method that
returns `native surfaces are not supported`. The effect stack retried on the
next frame, so the failure repeated forever while progress stayed at 207/239.

Patch applied to Chronon3d `main` as **`5e6a76405`** (`fix(render): skip native
blur when the backend has no native surfaces`): the same guard was added to
`try_native_full_frame_blur`. The software path now degrades to the CPU box
blur on the first frame, with no per-frame log and no native surface attempt.
The commit was staged hunk-by-hunk so the other uncommitted changes in that
file (lazy horizontal scratch allocation) stayed in the working tree.

**Not yet verified at runtime:** this host has no Chronon3d build directory
(`Chronon3d/build` and `.tmp/chronon-builds` are absent; ccache is empty) and
the deployed `/usr/local/bin/chronon3d_cli` is a 2.7 GB release artifact. A
from-scratch rebuild was deliberately not started here (heavy, long job).
Rebuild with the canonical preset (`Chronon3d/build-fast.sh video-dev`, or the
release preset used for the deployed artifact) before marking the runtime
criterion green.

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

## Cancel route (verified, route was misnamed)

The canonical route already exists in the Jobs module and is mounted under
`/api/jobs`, not `/api/script/jobs`:

```bash
curl -sS -X POST http://127.0.0.1:8000/api/jobs/<job_id>/cancel \
  -H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN"
# {"error":"jobs: transition conflict — current status/lease/revision differs
#  from expected (CAS-fence mismatch)","ok":false}
```

`/api/script/jobs/<id>/cancel` is intentionally absent
(`internal/capabilities/script/handler_jobs.go` mounts only `GET
/jobs/:id`). The remaining gap is propagation/child-kill semantics: the CAS
error above is a state conflict (the test job was already terminal), not a
missing endpoint. Verify propagation on a live run before claiming child-kill.

## Acceptance criteria

- [ ] The failing plan renders to completion (or fails fast) on `--backend software`.
      **Source patch applied; runtime proof blocked on the chronon3d_cli rebuild.**
- [ ] No repeated `native-blur … native surfaces are not supported` loop.
      **Source patch applied; same rebuild dependency.**
- [ ] A stalled render is failed by a watchdog within a bounded time.
      **Not implemented:** `RenderingGen/renderinggen/internal/processor/gpu_progress.go`
      only logs `note=no_new_frames`; it never fails the render. A bounded
      stall timeout there is the next code change.
- [ ] `POST /api/script/jobs/<id>/cancel` exists and stops the render child.
      **Canonical route is `POST /api/jobs/<id>/cancel` and exists; child-kill
      propagation is unverified.**
