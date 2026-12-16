#!/usr/bin/env bash
set -euo pipefail

# Permanent cutover gate: production clip rendering must cross the shared
# RenderingGen queue boundary. Rust/Chronon and backend-selector symbols are
# allowed only in tests, migration documentation, and the queue adapter's
# implementation; they must not be wired from production application code.
# The retired direct-local Chronon implementation is stricter: those source
# files must not exist at all after the queue-only cutover.
#
# PATH B CUDA hybrid (DEMOLISHED): the cuda_native backend and its GPU
# compositing machinery were removed from the codebase — certified Chronon
# owns GPU compositing on the Chronon executor. The symbols below must be
# absent from BOTH the Go production tree and the Rust muscles source:
#   - Go: BackendCudaNative | cuda_native (no exemptions)
#   - Rust: cuda_native, scale_cuda, overlay_cuda, hwupload_cuda,
#     render_backend, the removed GPU graph builders, and any reference to
#     the chronon3d binary/engine (Rust must never invoke or embed Chronon)
#
# Fail-closed contract: missing tools, missing paths and rg errors (exit > 1)
# are failures, never "no match" PASS. rg exit 1 means no match only.
ROOT="${CLIP_RENDER_CUTOVER_ROOT:-$(cd "$(dirname "$0")/../.." && pwd)}"
cd "$ROOT"

for tool in rg sed dirname; do
  if ! command -v "$tool" >/dev/null 2>&1; then
    echo "CLIP_RENDER_CUTOVER=FAIL: required tool '$tool' is not available" >&2
    exit 2
  fi
done

fail=0
production_paths=(internal/app internal/capabilities internal/platform cmd)

# run_rg <pattern> [rg args...]
# stdout: matches (only for exit 0); return 0 = match, 1 = no match, 2 = error.
run_rg() {
  local pattern=$1
  shift
  local output status=0
  output=$(rg -n "$pattern" "$@" 2>&1) || status=$?
  if (( status == 0 )); then
    printf '%s\n' "$output"
    return 0
  fi
  if (( status == 1 )); then
    return 1
  fi
  printf 'rg error (exit %d): %s\n' "$status" "$output" >&2
  return 2
}

check_absent() {
  local pattern=$1
  local label=$2
  local hits rc=0
  hits=$(run_rg "$pattern" "${production_paths[@]}" \
    --glob '*.go' \
    --glob '!**/*_test.go' \
    --glob '!internal/platform/renderinggen/queue_client.go' \
    --glob '!internal/app/wiring/clip_render_runtime.go' \
    --glob '!internal/capabilities/localization/adapters/render.go' \
    --glob '!internal/capabilities/cliprender/adapters/cliprender_plan.go' \
    --glob '!internal/capabilities/cliprender/backend.go' \
    --glob '!internal/capabilities/cliprender/worker_result.go' \
    --glob '!internal/capabilities/cliprender/worker.go' \
    --glob '!internal/platform/media/rustexec/protocol.go') || rc=$?
  if (( rc == 2 )); then
    echo "FAIL: $label (search error)"
    fail=1
  elif (( rc == 0 )); then
    echo "FAIL: $label"
    printf '%s\n' "$hits" | sed 's/^/  /'
    fail=1
  else
    echo "PASS: $label"
  fi
}

# check_absent_strict has NO exemptions: after the PATH B demolition these
# symbols must not exist anywhere in production Go, not even in comments.
check_absent_strict() {
  local pattern=$1
  local label=$2
  local hits rc=0
  hits=$(run_rg "$pattern" "${production_paths[@]}" --glob '*.go' --glob '!**/*_test.go') || rc=$?
  if (( rc == 2 )); then
    echo "FAIL: $label (search error)"
    fail=1
  elif (( rc == 0 )); then
    echo "FAIL: $label"
    printf '%s\n' "$hits" | sed 's/^/  /'
    fail=1
  else
    echo "PASS: $label"
  fi
}

# The PipelineGen Rust workspace was removed in 4efe1b68f (Rust muscles are
# owned and certified in the BrainRust repository; PipelineGen consumes the
# published release through mediaexec.v2). There is no rust/ tree to scan here;
# the previous unconditional scan silently passed when rg was missing and
# failed with a search error when rg was present. The BrainRust boundary stays
# enforced by its own CI and the PipelineGen consumer contract gate.

legacy_local_files=(
  internal/app/wiring/chronon_clip_renderer.go
  internal/app/wiring/chronon_clip_render_support.go
)
for legacy in "${legacy_local_files[@]}"; do
  if [[ -e "$legacy" ]]; then
    echo "FAIL: retired local Chronon file must not exist: $legacy"
    fail=1
  else
    echo "PASS: retired local Chronon file absent: $legacy"
  fi
done

# Wave C gate (single-pass overlays). The FFmpeg overlay compositor was the last
# "encode the clip a second time" path; it is DELETED. Chronon composites a
# declared overlay as a timed video layer inside the single render pass, so any
# reference to an FFmpeg overlay compositor in production is a regression that
# would reintroduce a second full transcode — rejected outright.
check_ffmpeg_overlay_compositor_callers() {
  local hits rc=0
  hits=$(run_rg 'NewFFmpegOverlayCompositor|FFmpegOverlayCompositor|OverlayCompositor' \
    "${production_paths[@]}" --glob '*.go' --glob '!**/*_test.go') || rc=$?
  if (( rc == 2 )); then
    echo 'FAIL: FFmpeg overlay compositor search error'
    fail=1
  elif (( rc == 0 )); then
    printf '%s\n' "$hits" | sed 's/^/  /'
    echo 'FAIL: FFmpeg overlay compositor reference (a second transcode path) was reintroduced'
    fail=1
  else
    echo 'PASS: no FFmpeg overlay compositor (overlays composite inside the single Chronon pass)'
  fi
}

check_absent 'NewChrononClipRenderExecutor|chrononClipRenderExecutor' 'direct local Chronon clip executor'
check_absent 'CHRONON_RENDER_SOCKET|CHRONON_SOCKET_PATH|exec\.Command[^\n]*chronon' 'direct local Chronon process/socket wiring'
check_absent 'NewClipRendererWithExecutor|\.RenderClip\(' 'direct Rust RenderClip production caller'
check_absent 'BackendFFmpegFallback|ffmpeg_fallback' 'production FFmpeg clip fallback selector'
check_absent_strict 'BackendCudaNative|cuda_native' 'PATH B CUDA hybrid backend (demolished — must not exist anywhere)'
check_ffmpeg_overlay_compositor_callers

runtime_file=internal/app/modules/clips/runtime.go
if [[ ! -f "$runtime_file" ]]; then
  echo "FAIL: shared RenderingGen clip runtime is missing ($runtime_file)"
  fail=1
else
  hits=''
  rc=0
  hits=$(run_rg 'RenderingGenExecutor' "$runtime_file") || rc=$?
  if (( rc == 2 )); then
    echo 'FAIL: shared RenderingGen clip runtime search error'
    fail=1
  elif (( rc != 0 )) || [[ -z "$hits" ]]; then
    echo 'FAIL: shared RenderingGen clip runtime is missing'
    fail=1
  else
    echo 'PASS: shared RenderingGen clip runtime is present'
  fi
fi

if (( fail )); then
  echo 'CLIP_RENDER_CUTOVER=FAIL'
  exit 1
fi
echo 'CLIP_RENDER_CUTOVER=PASS'
