#!/usr/bin/env bash
# Focused tests for scripts/submit-series-batch.sh (no network).
set -Eeuo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT
mkdir -p "$TMP/payloads"

printf '{"items":[{"id":"ep01"}]}\n' > "$TMP/payloads/ep01-canary.generate.json"
printf '{"items":[{"id":"ep02"}]}\n' > "$TMP/payloads/ep02.generate.json"
printf '{"items":[{"id":"ep03"}]}\n' > "$TMP/payloads/ep03.generate.json"

cat > "$TMP/fake-submit" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "$1" >> "$TEST_SUBMIT_LOG"
exit 0
EOF
chmod +x "$TMP/fake-submit"

fail() { echo "FAIL: $*" >&2; exit 1; }

hex64="$(printf 'a%.0s' {1..64})"
cat > "$TMP/valid-cert.json" <<EOF
{
  "job_id": "job_canary_1",
  "manifest_sha256": "$hex64",
  "final_mp4_sha256": "$hex64",
  "ffprobe": {"duration_video_s": 1800.0, "duration_audio_s": 1800.0},
  "av_delta_frames": 0,
  "voice_check": "passed",
  "user_approved": true
}
EOF
cat > "$TMP/bad-cert.json" <<'EOF'
{
  "job_id": "job_canary_1",
  "manifest_sha256": "not-a-sha",
  "ffprobe": {"duration_video_s": 1800.0, "duration_audio_s": 1800.0},
  "voice_check": "passed",
  "user_approved": true
}
EOF

run_batch() {
  local log="$1"; shift
  local -a extra=()
  if (( $# > 0 )); then extra=("$@"); fi
  TEST_SUBMIT_LOG="$log" VELOX_SUBMIT_BIN="$TMP/fake-submit" \
    "$ROOT/scripts/submit-series-batch.sh" "$TMP/payloads" test-series ${extra[@]+"${extra[@]}"}
}

# 1. Single payload is submitted as canary with no certification required.
mkdir -p "$TMP/single"
cp "$TMP/payloads/ep01-canary.generate.json" "$TMP/single/"
: > "$TMP/log-single"
TEST_SUBMIT_LOG="$TMP/log-single" VELOX_SUBMIT_BIN="$TMP/fake-submit" \
  "$ROOT/scripts/submit-series-batch.sh" "$TMP/single" test-series >/dev/null 2>&1 || fail "single payload failed"
[[ "$(wc -l < "$TMP/log-single")" -eq 1 ]] || fail "single payload should submit once"

# 2. Multiple payloads without certification: only the canary is submitted,
#    batch stops with exit 3 and episodes 02..N stay blocked.
: > "$TMP/log-no-cert"
set +e
out="$(TEST_SUBMIT_LOG="$TMP/log-no-cert" VELOX_SUBMIT_BIN="$TMP/fake-submit" \
  "$ROOT/scripts/submit-series-batch.sh" "$TMP/payloads" test-series 2>&1)"
code=$?
set -e
[[ $code -eq 3 ]] || fail "no-cert batch exit=$code, want 3; output=$out"
grep -q 'BLOCCATI' <<<"$out" || fail "missing block notice: $out"
[[ "$(wc -l < "$TMP/log-no-cert")" -eq 1 ]] || fail "only canary should run: $(cat "$TMP/log-no-cert")"
grep -q 'ep01-canary.generate.json' "$TMP/log-no-cert" || fail "canary not submitted"

# 3. --canary-only always stops after the canary, exit 0.
: > "$TMP/log-canary-only"
out="$(TEST_SUBMIT_LOG="$TMP/log-canary-only" VELOX_SUBMIT_BIN="$TMP/fake-submit" \
  "$ROOT/scripts/submit-series-batch.sh" "$TMP/payloads" test-series --canary-only 2>&1)" || fail "canary-only failed: $out"
[[ "$(wc -l < "$TMP/log-canary-only")" -eq 1 ]] || fail "canary-only submitted more than one"

# 4. Invalid certification is refused before any submit.
: > "$TMP/log-bad-cert"
set +e
out="$(TEST_SUBMIT_LOG="$TMP/log-bad-cert" VELOX_SUBMIT_BIN="$TMP/fake-submit" \
  "$ROOT/scripts/submit-series-batch.sh" "$TMP/payloads" test-series --certification "$TMP/bad-cert.json" 2>&1)"
code=$?
set -e
[[ $code -eq 2 ]] || fail "bad-cert exit=$code, want 2; output=$out"
[[ ! -s "$TMP/log-bad-cert" ]] || fail "bad certification still submitted"

# 5. Valid certification unlocks episodes 02..N in sorted order.
: > "$TMP/log-valid"
out="$(TEST_SUBMIT_LOG="$TMP/log-valid" VELOX_SUBMIT_BIN="$TMP/fake-submit" \
  "$ROOT/scripts/submit-series-batch.sh" "$TMP/payloads" test-series --certification "$TMP/valid-cert.json" 2>&1)" || fail "valid cert batch failed: $out"
[[ "$(wc -l < "$TMP/log-valid")" -eq 3 ]] || fail "valid cert should submit 3 payloads: $(cat "$TMP/log-valid")"
grep -q 'ep01-canary.generate.json' "$TMP/log-valid" || fail "canary missing"
grep -q 'ep02.generate.json' "$TMP/log-valid" || fail "ep02 missing"
grep -q 'ep03.generate.json' "$TMP/log-valid" || fail "ep03 missing"
[[ "$(head -n1 "$TMP/log-valid")" == *ep01-canary.generate.json ]] || fail "canary was not first"

echo "OK: submit-series-batch tests passed"
