#!/usr/bin/env bash
# Focused tests for scripts/submit-and-poll.sh. No network, no real service:
# curl and df are fake binaries, and the auth wrapper is a pass-through.
set -Eeuo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT
mkdir -p "$TMP/bin" "$TMP/state"

cat > "$TMP/bin/curl" <<'EOF'
#!/usr/bin/env bash
set -u
url=""
config_stdin=0
prev=""
for arg in "$@"; do
  case "$arg" in http://*|https://*) url="$arg" ;; esac
  [[ "$prev" == "--config" && "$arg" == "-" ]] && config_stdin=1
  prev="$arg"
done
# Real curl consumes the --config payload from stdin. Drain it so the writer
# never sees SIGPIPE when this fake exits first under load (pipefail=141).
# Other calls (/health) inherit the test's stdin, so they must not block on it.
if (( config_stdin )); then cat >/dev/null 2>&1 || true; fi
case "$url" in
  */ready)
    if [[ -f "$TEST_STATE/ready_fail" ]]; then exit 22; fi
    printf '{"status":"ready"}\n'; exit 0 ;;
  */health)
    dirty=false
    if [[ -f "$TEST_STATE/dirty_build" ]]; then dirty=true; fi
    printf '{"build":{"git_commit":"%s"},"git_dirty":%s,"temp_dir":"%s"}\n' "$VELOX_EXPECTED_SERVER_COMMIT" "$dirty" "$VELOX_WORKER_ROOT"; exit 0 ;;
  */api/script/preflight)
    if [[ -f "$TEST_STATE/preflight_fail" ]]; then
      printf '{"ok":false,"items":1,"clips":0,"unverified":0,"errors":["STOCK_BINDING_UNBOUND: epilogo-finale index=22"]}422'
      exit 0
    fi
    printf '{"ok":true,"items":1,"clips":0,"unverified":0,"errors":[]}200'; exit 0 ;;
  */api/script/generate) touch "$TEST_STATE/generate_called"; printf '{"job_id":"job-test"}200'; exit 0 ;;
  */api/jobs/job-test/full)
    count=$(cat "$TEST_STATE/polls" 2>/dev/null || echo 0)
    count=$((count + 1))
    printf '%s\n' "$count" > "$TEST_STATE/polls"
    limit=$(cat "$TEST_STATE/limit" 2>/dev/null || echo 999999)
    if (( count <= limit )); then exit 7; fi
    drive_limit=$(cat "$TEST_STATE/drive_limit" 2>/dev/null || echo 0)
    publication=published
    if (( count <= drive_limit )); then publication=pending; fi
    printf '{"status":"SUCCEEDED","current_stage":"done","drive_publication":"%s","result":{"result":{"render_metrics":{"expected":1,"successful":1,"failed":0},"localized_renders":[]}}}\n' "$publication"
    exit 0
    ;;
  *) exit 0 ;;
esac
EOF

cat > "$TMP/bin/df" <<'EOF'
#!/usr/bin/env bash
printf 'Filesystem 1024-blocks Used Available Capacity Mounted on\n/dev/fake 1000000 0 900000 10%% /\n'
EOF

cat > "$TMP/auth" <<'EOF'
#!/usr/bin/env bash
# Mirror scripts/with-velox-auth: it exports the token before exec.
export VELOX_ADMIN_TOKEN="$(printf '%064d' 0)"
exec "$@"
EOF
chmod +x "$TMP/bin/curl" "$TMP/bin/df" "$TMP/auth"
printf '{}\n' > "$TMP/payload.json"

run_poll() {
  local key="$1" timeout="$2" wait_drive="${3:-0}" manifest="${4:-}"
  TEST_STATE="$TMP/state" \
  VELOX_AUTH_BIN="$TMP/auth" \
  VELOX_CURL_BIN="$TMP/bin/curl" \
  VELOX_DF_BIN="$TMP/bin/df" \
  VELOX_MIN_FREE_BYTES=1 \
  VELOX_MIN_FREE_PERCENT=0 \
  VELOX_REQUIRED_STAGING_BYTES=0 \
  VELOX_WORKER_ROOT="$TMP" \
  VELOX_EXPECTED_SERVER_COMMIT="$(git -C "$ROOT" rev-parse --short=12 HEAD)" \
  VELOX_POLL_INTERVAL_SECONDS=0.01 \
  VELOX_WAIT_DRIVE_PUBLISHED="$wait_drive" \
  VELOX_MANIFEST="$manifest" \
  "$ROOT/scripts/submit-and-poll.sh" "$TMP/payload.json" test "$key" "$timeout"
}

fail() { echo "FAIL: $*" >&2; exit 1; }

# 1. Six consecutive transport misses must be reported as POLLING_UNAVAILABLE,
#    must not become JOB_FAILED, and must recover on the same job id.
printf '6\n' > "$TMP/state/limit"
rm -f "$TMP/state/polls"
set +e
out="$(run_poll key-recover 10 2>&1)"
code=$?
set -e
[[ $code -eq 0 ]] || fail "recovering poll exit=$code output=$out"
grep -q 'POLLING_UNAVAILABLE job_id=job-test' <<<"$out" || fail "missing POLLING_UNAVAILABLE: $out"
grep -q 'POLLING_RECOVERED job_id=job-test' <<<"$out" || fail "missing POLLING_RECOVERED: $out"
grep -q 'job_id.*SUCCEEDED\|status.*SUCCEEDED' <<<"$out" || fail "final success not reported: $out"

# 2. Successful rendering can precede the asynchronous Drive outbox. The
#    optional wait keeps polling until the final artifact is published.
printf '0\n' > "$TMP/state/limit"
printf '2\n' > "$TMP/state/drive_limit"
rm -f "$TMP/state/polls"
out="$(run_poll key-drive 10 1 2>&1)" || fail "Drive wait failed: $out"
grep -q 'waiting for Drive publication' <<<"$out" || fail "missing Drive wait notice: $out"
grep -q 'drive_publication.*published' <<<"$out" || fail "published state not reported: $out"

# 2. A polling outage that outlives the deadline exits with the distinct
#    POLLING_UNAVAILABLE code (4), never the JOB_FAILED code (1).
printf '999999\n' > "$TMP/state/limit"
rm -f "$TMP/state/polls"
set +e
out="$(run_poll key-outage 1 2>&1)"
code=$?
set -e
[[ $code -eq 4 ]] || fail "outage exit=$code, want 4; output=$out"
grep -q 'POLLING_UNAVAILABLE job_id=job-test reason=deadline' <<<"$out" || fail "missing deadline observation: $out"

# 3. The preflight requirement is the maximum of floor, percent and staging.
#    A staging estimate larger than free space must block before submit.
set +e
out="$(
  TEST_STATE="$TMP/state" \
  VELOX_AUTH_BIN="$TMP/auth" \
  VELOX_CURL_BIN="$TMP/bin/curl" \
  VELOX_DF_BIN="$TMP/bin/df" \
  VELOX_MIN_FREE_BYTES=1 \
  VELOX_MIN_FREE_PERCENT=0 \
  VELOX_REQUIRED_STAGING_BYTES=999999999999 \
  VELOX_WORKER_ROOT="$TMP" \
  VELOX_EXPECTED_SERVER_COMMIT="$(git -C "$ROOT" rev-parse --short=12 HEAD)" \
  "$ROOT/scripts/submit-and-poll.sh" "$TMP/payload.json" test key-disk 10 2>&1
)"
code=$?
set -e
[[ $code -eq 3 ]] || fail "disk preflight exit=$code, want 3; output=$out"
grep -q 'richiesti 999999999999' <<<"$out" || fail "staging estimate not enforced: $out"

# 4. Documentation-only drift: the running revision is an ancestor of HEAD and
#    only `docs/`, `ops/jobs/` payloads and `*.md` sit between them. A live run
#    must not require a redeploy of an identical binary.
make_drift_repo() {
  local dir="$1"
  mkdir -p "$dir/scripts" "$dir/internal"
  cp "$ROOT/scripts/submit-and-poll.sh" "$dir/scripts/"
  chmod +x "$dir/scripts/submit-and-poll.sh"
  git -C "$dir" init -q
  git -C "$dir" config user.email test@example.invalid
  git -C "$dir" config user.name test
  printf 'package internal\n' > "$dir/internal/x.go"
  git -C "$dir" add -A
  git -C "$dir" commit -qm 'code base'
  git -C "$dir" rev-parse --short=12 HEAD
}

run_preflight_only() {
  local repo="$1" server="$2" allow_revision="${3:-0}"
  TEST_STATE="$TMP/state" \
  VELOX_ALLOW_SERVER_REVISION="$allow_revision" \
  VELOX_AUTH_BIN="$TMP/auth" \
  VELOX_CURL_BIN="$TMP/bin/curl" \
  VELOX_DF_BIN="$TMP/bin/df" \
  VELOX_MIN_FREE_BYTES=1 \
  VELOX_MIN_FREE_PERCENT=0 \
  VELOX_REQUIRED_STAGING_BYTES=0 \
  VELOX_WORKER_ROOT="$TMP" \
  VELOX_EXPECTED_SERVER_COMMIT="$server" \
  VELOX_PREFLIGHT_ONLY=1 \
  "$repo/scripts/submit-and-poll.sh" "$TMP/payload.json" test key-docs 10
}

DRIFT_REPO="$TMP/drift-docs"
server_commit="$(make_drift_repo "$DRIFT_REPO")"
mkdir -p "$DRIFT_REPO/docs/tickets" "$DRIFT_REPO/ops/jobs/demo"
printf '# ticket\n' > "$DRIFT_REPO/docs/tickets/t.md"
printf '{}\n' > "$DRIFT_REPO/ops/jobs/demo/x.generate.json"
printf '# readme\n' > "$DRIFT_REPO/README.md"
git -C "$DRIFT_REPO" add -A
git -C "$DRIFT_REPO" commit -qm 'docs only'
set +e
out="$(run_preflight_only "$DRIFT_REPO" "$server_commit" 2>&1)"
code=$?
set -e
[[ $code -eq 0 ]] || fail "docs-only drift exit=$code, want 0; output=$out"
grep -q 'drift documentale accettato' <<<"$out" || fail "docs-only drift not reported: $out"

# 5. Code drift stays fatal: one non-documentation path is enough.
git -C "$DRIFT_REPO" checkout -q main 2>/dev/null || git -C "$DRIFT_REPO" checkout -q master
printf 'package internal // change\n' > "$DRIFT_REPO/internal/x.go"
git -C "$DRIFT_REPO" add -A
git -C "$DRIFT_REPO" commit -qm 'code change'
set +e
out="$(run_preflight_only "$DRIFT_REPO" "$server_commit" 2>&1)"
code=$?
set -e
[[ $code -eq 3 ]] || fail "code drift exit=$code, want 3; output=$out"
grep -q 'drift commit server=' <<<"$out" || fail "code drift not reported: $out"

# 6. An unknown server revision (not in local history) is never accepted.
set +e
out="$(run_preflight_only "$DRIFT_REPO" 'deadbeefcafe' 2>&1)"
code=$?
set -e
[[ $code -eq 3 ]] || fail "unknown server commit exit=$code, want 3; output=$out"

# 7. `VELOX_PREFLIGHT_ONLY=1` runs the API payload gate, not just health/disk.
#    A rejected payload exits non-zero and never reaches /api/script/generate.
#    Before ticket 04 the mode exited at the local checks, so a broken payload
#    looked green and was submitted anyway.
rm -f "$TMP/state/generate_called" "$TMP/state/polls"
printf '0\n' > "$TMP/state/limit"
touch "$TMP/state/preflight_fail"
set +e
out="$(run_preflight_only "$ROOT" "$(git -C "$ROOT" rev-parse --short=12 HEAD)" 2>&1)"
code=$?
set -e
[[ $code -ne 0 ]] || fail "preflight-only accepted a rejected payload: $out"
grep -q 'preflight non ammesso' <<<"$out" || fail "API preflight rejection not reported: $out"
[[ ! -f "$TMP/state/generate_called" ]] || fail "preflight-only submitted the job"
rm -f "$TMP/state/preflight_fail"

# 8. The same clean payload passes preflight-only through the API gate and
#    still stops before submission.
rm -f "$TMP/state/generate_called"
set +e
out="$(run_preflight_only "$ROOT" "$(git -C "$ROOT" rev-parse --short=12 HEAD)" 2>&1)"
code=$?
set -e
[[ $code -eq 0 ]] || fail "clean preflight-only exit=$code, want 0; output=$out"
grep -q '"ok":true' <<<"$out" || fail "API preflight summary missing: $out"
[[ ! -f "$TMP/state/generate_called" ]] || fail "preflight-only submitted the job"

# 9. A release tree may run a different revision: the flag skips only the
#    revision comparison, and /ready remains the authority.
rm -f "$TMP/state/ready_fail"
set +e
out="$(run_preflight_only "$ROOT" 'deadbeefcafe' 1 2>&1)"
code=$?
set -e
[[ $code -eq 0 ]] || fail "release-tree preflight exit=$code, want 0; output=$out"
grep -q 'revisione del release tree accettata' <<<"$out" || fail "release-tree acceptance not reported: $out"

# 10. The same drift is refused when /ready is not green: a dirty build or a
#     server without the final-job handoff must not accept a submit.
touch "$TMP/state/ready_fail"
set +e
out="$(run_preflight_only "$ROOT" 'deadbeefcafe' 1 2>&1)"
code=$?
set -e
[[ $code -eq 3 ]] || fail "release-tree preflight with /ready down exit=$code, want 3; output=$out"
grep -q 'accettato solo con /ready 200' <<<"$out" || fail "missing /ready refusal: $out"
rm -f "$TMP/state/ready_fail"

# 11. The local manifest records the accepted job and a retry with the same
#     key+payload resumes it without a second submit (ticket 14).
MANIFEST="$TMP/manifest.json"
rm -f "$MANIFEST" "$TMP/state/generate_called" "$TMP/state/polls"
printf '0\n' > "$TMP/state/limit"
out="$(run_poll key-manifest 10 0 "$MANIFEST" 2>&1)" || fail "manifest run failed: $out"
[[ -s "$MANIFEST" ]] || fail "manifest not written"
[[ "$(jq -r '.job_id' "$MANIFEST")" == "job-test" ]] || fail "manifest job_id wrong: $(cat "$MANIFEST")"
[[ "$(jq -r '.idempotency_key' "$MANIFEST")" == "key-manifest" ]] || fail "manifest key wrong: $(cat "$MANIFEST")"
[[ "$(jq -r '.project' "$MANIFEST")" == "test" ]] || fail "manifest project wrong: $(cat "$MANIFEST")"
[[ "$(jq -r '.payload_sha256 | length' "$MANIFEST")" == "64" ]] || fail "manifest digest missing: $(cat "$MANIFEST")"

rm -f "$TMP/state/generate_called" "$TMP/state/polls"
printf '0\n' > "$TMP/state/limit"
out="$(run_poll key-manifest 10 0 "$MANIFEST" 2>&1)" || fail "manifest resume failed: $out"
grep -q 'manifest: resume job_id=job-test key=key-manifest' <<<"$out" || fail "resume not reported: $out"
[[ ! -f "$TMP/state/generate_called" ]] || fail "resume submitted a second job"

# 12. The same key bound to a different payload is refused, not resubmitted.
printf '{"different": true}\n' > "$TMP/other.json"
set +e
out="$(
  TEST_STATE="$TMP/state" \
  VELOX_AUTH_BIN="$TMP/auth" \
  VELOX_CURL_BIN="$TMP/bin/curl" \
  VELOX_DF_BIN="$TMP/bin/df" \
  VELOX_MIN_FREE_BYTES=1 \
  VELOX_MIN_FREE_PERCENT=0 \
  VELOX_REQUIRED_STAGING_BYTES=0 \
  VELOX_WORKER_ROOT="$TMP" \
  VELOX_EXPECTED_SERVER_COMMIT="$(git -C "$ROOT" rev-parse --short=12 HEAD)" \
  VELOX_POLL_INTERVAL_SECONDS=0.01 \
  VELOX_MANIFEST="$MANIFEST" \
  "$ROOT/scripts/submit-and-poll.sh" "$TMP/other.json" test key-manifest 10 2>&1
)"
code=$?
set -e
[[ $code -eq 1 ]] || fail "manifest key reuse exit=$code, want 1; output=$out"
grep -q 'already bound to a different payload' <<<"$out" || fail "key reuse not refused: $out"

echo "submit-and-poll tests: PASS"

# Ticket 13: a dirty server build is refused before any job is created.
touch "$TMP/state/dirty_build"
rm -f "$TMP/state/generate_called"
set +e
out="$(run_poll key-dirty 10 2>&1)"
code=$?
set -e
rm -f "$TMP/state/dirty_build"
[[ $code -eq 3 ]] || fail "dirty build preflight exit=$code, want 3; output=$out"
grep -q 'git_dirty=true' <<<"$out" || fail "dirty build refusal not reported: $out"
[[ ! -f "$TMP/state/generate_called" ]] || fail "dirty build still created a job"
echo "OK: submit-and-poll tests passed"
