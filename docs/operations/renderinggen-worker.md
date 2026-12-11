# RenderingGen worker

RenderingGen is the GPU-only overlay worker profile of the existing Go
worker binary. It does not generate scripts, voiceovers, entities, stock
searches or final videos. PipelineGen owns the `OverlayPlan`; Chronon3d owns
the pixels.

The profile registers only:

```text
overlay.prepare
overlay.render
```

`overlay.render` emits the existing `ArtifactManifest` contract. Its
metadata carries `source=chronon` and `drive_subpath=["overlay"]`; the
Sender preserves those fields through staged completion and the Drive
publisher ensures/reuses the `overlay` folder below the already-resolved
video artifact folder. The manifest artifact also carries `sha256` and
`size_bytes` at emit time, plus `drive_file_id`/`drive_link` slots that
are populated by the Drive publisher after publication.

Example service environment on Worker 77:

```text
VELOX_WORKER_ID=worker-77-renderinggen
VELOX_WORKER_PROFILE=renderer
VELOX_MASTER_URL=http://127.0.0.1:8000
CHRONON_RENDER_BIN=/opt/chronon3d/bin/chronon3d_cli
RENDERINGGEN_CACHE_ROOT=/var/cache/renderinggen
RENDERINGGEN_GPU_LOCK=/run/pipelinegen/gpu-0.lock
```

The cache is disposable and content-addressed. Job state remains in the
PipelineGen broker. `overlay.prepare` may warm assets and overlay outputs;
`overlay.render` always verifies the plan/assets and can render from a cold
cache. The renderer profile skips the creator-only `script_generate`
readiness check and fails startup when `nvidia-smi -L` or `ffmpeg` is not
available.

## Chronon transport: keep the warm daemon (`chronon.mode: ipc`)

The clip.render path (PipelineGen → RenderingGen queue → Chronon3d) must run
Chronon as a **warm daemon over the IPC socket**, not as a CLI process spawned
per render:

```yaml
# /etc/renderinggen/renderinggen.yaml
chronon:
  mode: ipc
  socket_path: /run/chronon3d/chronon.sock
  hardware_encoder: nvenc
  encode_preset: p2
  strict_native_backend: true
```

- `mode: cli` spawns and initializes a fresh `chronon3d_cli` per job. That cost
  is not free: measured on the RTX A4000 host on 2026-09-13 it is **488–570 ms
  of `chronon_job_backend_init_ms` on EVERY render** — ~2 s over a 4-clip batch,
  about **7% of the render-plane wall**, spent re-opening device, pipelines and
  the glyph atlas the daemon already holds.
- `mode: ipc` reuses the warm daemon state and removes that cost entirely, with
  no change to the sealed plan or to the rendered bytes.
- An explicit `mode:` in the config always wins. The `gpu-vulkan-native`
  profile now **defaults** to `ipc` (it IS the native hot path, and every shipped
  GPU config already declares `ipc`); the global default stays `cli` for
  software/no-profile deployments. A deployment that genuinely wants a cold
  spawn must say `mode: cli`.

Operational check — confirm the daemon is actually being used:

```bash
# the socket must exist and the worker must have opened it
ls -l /run/chronon3d/chronon.sock
journalctl -u renderinggen-worker.service | grep -i 'chronon report telemetry'
# per-render backend init must NOT reappear in the metrics
#   chronon_job_backend_init_ms ~ 0  (ipc)   vs   490-570 ms (cli)
```

## Native rounded-mask observability (ticket 10, 2026-12-10)

A `clip.render` with `output.source_frame.clip_radius_px` masks the decoded
surface **on the device** (`mask_rounded_rect_surface`: analytic coverage +
`matte`, no readback). That path is visible without touching the daemons:

- one log line per process, always on:
  `[mask-native] applied on device: WxH mask=N radius=… feather=… (first frame=F)`;
- three counters in the frame-timing sidecar `summary` and in the job metadata:
  `mask_native_applied_frames`, `mask_native_failed_frames`,
  `mask_cpu_fallback_frames`.

A non-zero `mask_native_failed_frames` (or any `mask_cpu_fallback_frames` on the
native lane) is the alarm: the mask fell back to the CPU contract. Under
`require_gpu_native` the same condition fails the job instead.

> `CHRONON3D_NATIVE_SURFACE_PROMOTION_DIAG=1` is a **diagnostic** switch, not a
> logging switch: it enables the per-frame success line AND a per-frame
> promotion readback (~33 MB/frame, ~6.4 GB of PCIe traffic on an 8 s clip).
> Use it only on a scratch render, never on a production job. The always-on
> one-shot line above does not read anything back.

## Renderer epoch and forced re-render (ticket 11, 2026-12-10)

The deterministic render cache is keyed by the request fingerprint, which now
folds in the **renderer epoch**:

```
epoch = lowering + "+abi:" + backend_abi + "+sha256:" + CHRONON3D_BUILD_SHA256
```

- The deployment exports `CHRONON3D_BUILD_SHA256` (sha256 of the installed
  `chronon3d_cli`). Every renderer upgrade then changes the fingerprint, so the
  same payload renders again instead of returning the pre-fix artifact.
- When the variable is absent the epoch is the lowering version alone: the
  historical digest stays valid and no cache entry is invalidated. Set it at
  deploy time; an empty value is a deliberate "unversioned" state.
- The running epoch is published on `/health` as `renderer_epoch` (and
  `renderer.binary_sha256` is the PipelineGen binary, not Chronon — do not
  confuse the two).

To force one submission regardless of the cache:

```json
{ "execution": { "force": true } }
```

The request skips both reuse paths (handler cache, worker cache, and the
destination-independent `tryRenderReuse`), gets a correlation scoped as
`cliprender:<fp>:force:<nonce>`, and the job result declares
`force_render: true` / `render_reused: false`. The nonce comes from
`X-Request-ID` (or `Idempotency-Key`) when supplied, so a retried forced POST
still converges on one child; without either header it is random and the
submission is explicitly non-idempotent.
