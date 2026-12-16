#!/usr/bin/env bash
# Hermetic self-test for scripts/ci/check_clip_render_cutover.sh.
# Covers: valid fixture passes; missing tool, missing path, missing runtime
# file and forbidden symbol all fail closed.
set -Eeuo pipefail

SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
GATE="$SCRIPT_DIR/check_clip_render_cutover.sh"
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

failures=0
pass() { printf '  PASS %s\n' "$1"; }
fail() { printf '  FAIL %s\n' "$1"; failures=$((failures + 1)); }

make_fixture() {
  local root=$1
  mkdir -p "$root/internal/app/modules/clips" \
    "$root/internal/app/wiring" \
    "$root/internal/capabilities" \
    "$root/internal/platform" \
    "$root/cmd" \
    "$root/rust"
  printf 'package clips\nvar RenderingGenExecutor = 1\n' \
    > "$root/internal/app/modules/clips/runtime.go"
}

run_gate() {
  local root=$1
  CLIP_RENDER_CUTOVER_ROOT="$root" "$GATE"
}

valid="$TMP/valid"
make_fixture "$valid"
if out=$(run_gate "$valid" 2>&1); then
  if printf '%s' "$out" | grep -q 'CLIP_RENDER_CUTOVER=PASS'; then
    pass "valid fixture passes"
  else
    fail "valid fixture prints PASS marker"
  fi
else
  fail "valid fixture passes (output: $out)"
fi

forbidden="$TMP/forbidden"
make_fixture "$forbidden"
printf 'package capabilities\nconst backend = "BackendCudaNative"\n' \
  > "$forbidden/internal/capabilities/bad.go"
if run_gate "$forbidden" >/dev/null 2>&1; then
  fail "forbidden symbol fails"
else
  pass "forbidden symbol fails"
fi

missing_path="$TMP/missing-path"
make_fixture "$missing_path"
rm -rf "$missing_path/internal/platform"
if run_gate "$missing_path" >/dev/null 2>&1; then
  fail "missing production path fails"
else
  pass "missing production path fails"
fi

missing_runtime="$TMP/missing-runtime"
make_fixture "$missing_runtime"
rm -f "$missing_runtime/internal/app/modules/clips/runtime.go"
if run_gate "$missing_runtime" >/dev/null 2>&1; then
  fail "missing RenderingGen runtime fails"
else
  pass "missing RenderingGen runtime fails"
fi

no_rg_bin="$TMP/no-rg-bin"
mkdir -p "$no_rg_bin"
for tool in dirname sed; do
  target="$(command -v "$tool")"
  ln -s "$target" "$no_rg_bin/$tool"
done
if out=$(CLIP_RENDER_CUTOVER_ROOT="$valid" PATH="$no_rg_bin" /bin/bash "$GATE" 2>&1); then
  fail "missing rg fails"
else
  if printf '%s' "$out" | grep -q "required tool 'rg'"; then
    pass "missing rg fails with diagnostic"
  else
    fail "missing rg fails with diagnostic (output: $out)"
  fi
fi

printf '== clip-render-cutover selftest: %d failure(s)\n' "$failures"
[ "$failures" -eq 0 ]
