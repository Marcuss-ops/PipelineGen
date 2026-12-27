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
  */api/jobs/job-test/status*)
    count=$(cat "$TEST_STATE/status_polls" 2>/dev/null || echo 0)
    count=$((count + 1))
    printf '%s\n' "$count" > "$TEST_STATE/status_polls"
    limit=$(cat "$TEST_STATE/limit" 2>/dev/null || echo 999999)
    if (( count <= limit )); then exit 7; fi
    printf '{"revision":%d,"status":"SUCCEEDED"}\n' "$count"; exit 0 ;;
  */api/jobs/job-test/full)
    count=$(cat "$TEST_STATE/polls" 2>/dev/null || echo 0)
    count=$((count + 1))
    printf '%s\n' "$count" > "$TEST_STATE/polls"
    limit=$(cat "$TEST_STATE/limit" 2>/dev/null || echo 999999)
    if (( count <= limit )); then exit 7; fi
    drive_limit=$(cat "$TEST_STATE/drive_limit" 2>/dev/null || echo 0)
    publication=published
    if (( count <= drive_limit )); then publication=pending; fi
    if [[ -f "$TEST_STATE/fail_deterministic" ]]; then
      printf '{"status":"FAILED","current_stage":"compiling","error":{"code":"DURATION_SHORTFALL_AT_RUNTIME","class":"deterministic_contract","message":"epilogue too short"},"events":[]}\n'
      exit 0
    fi
    printf '{"status":"SUCCEEDED","current_stage":"done","drive_publication":"%s","result":{"result":{"render_metrics":{"expected":1,"successful":1,"failed":0},"localized_renders":[],"delivery_manifest":{"schema_version":"delivery-placement/v1","duration_video_s":1800.5,"duration_audio_s":1800.0,"av_delta_frames":12,"original_clips_s":1500.0,"epilogue_tts_s":300.0,"unique_voice_profiles":["edge-tts|it-IT-BrianMultilingualNeural|-8Hz|1.1x"],"manifest_sha256":"%064d","final_mp4_sha256":"%064d"}}}}\n' "$publication" 0 0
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
  local -a extra=()
  if (( $# > 4 )); then extra=("${@:5}"); fi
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
  VELOX_GUARD_STATE_FILE="$TMP/state/guard.json" \
  "$ROOT/scripts/submit-and-poll.sh" "$TMP/payload.json" test "$key" "$timeout" ${extra[@]+"${extra[@]}"}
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
grep -q 'CERTIFIED_SUMMARY job_id=job-test' <<<"$out" || fail "missing certified summary: $out"
for field in duration_video_s duration_audio_s av_delta_frames original_clips_s epilogue_tts_s unique_voice_profiles manifest_sha256 final_mp4_sha256; do
  grep -q "$field=" <<<"$out" || fail "certified summary missing $field: $out"
done
grep -q 'duration_video_s=1800.5 duration_audio_s=1800 av_delta_frames=12 original_clips_s=1500 epilogue_tts_s=300' <<<"$out" || fail "certified metrics wrong: $out"
grep -q 'unique_voice_profiles=1' <<<"$out" || fail "voice profile count wrong: $out"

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

# 11b. A manifest in a missing directory is created instead of losing the job.
nested="$TMP/newdir/sub/manifest.json"
rm -rf "$TMP/newdir" "$TMP/state/generate_called" "$TMP/state/polls"
out="$(run_poll key-manifest-nested 10 0 "$nested" 2>&1)" || fail "nested manifest run failed: $out"
[[ -s "$nested" ]] || fail "nested manifest not written"
[[ "$(jq -r '.job_id' "$nested")" == "job-test" ]] || fail "nested manifest job_id wrong: $(cat "$nested")"
grep -q 'job-test' <<<"$out" || fail "nested manifest job id not printed: $out"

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
# Ticket 13: deterministic failure circuit breaker. The first terminal failure
# records the ledger; a second submit for the same project+episode is refused
# before /generate until --ack-previous-failure gives a reason.
rm -f "$TMP/state/fail_deterministic" "$TMP/state/generate_called" "$TMP/state/polls" "$TMP/state/guard.json"
printf '0\n' > "$TMP/state/limit"
touch "$TMP/state/fail_deterministic"
set +e
out="$(run_poll key-circuit-fail 10 0 "" 2>&1)"
code=$?
set -e
[[ $code -eq 1 ]] || fail "circuit failure exit=$code, want 1; output=$out"
grep -q 'DURATION_SHORTFALL_AT_RUNTIME' <<<"$out" || fail "deterministic failure code missing: $out"
[[ -s "$TMP/state/guard.json" ]] || fail "circuit breaker ledger not written"
[[ "$(jq -r '."test:test".deterministic' "$TMP/state/guard.json")" == "true" ]] || fail "ledger deterministic flag wrong: $(cat "$TMP/state/guard.json")"

rm -f "$TMP/state/generate_called" "$TMP/state/polls"
set +e
out="$(run_poll key-circuit-blocked 10 0 "" 2>&1)"
code=$?
set -e
[[ $code -eq 1 ]] || fail "blocked circuit exit=$code, want 1; output=$out"
grep -q 'CIRCUIT_BREAKER' <<<"$out" || fail "circuit breaker message missing: $out"
grep -q -- '--ack-previous-failure' <<<"$out" || fail "circuit breaker ack hint missing: $out"
[[ ! -f "$TMP/state/generate_called" ]] || fail "circuit breaker still submitted the job"

rm -f "$TMP/state/generate_called" "$TMP/state/polls"
set +e
out="$(run_poll key-circuit-ack 10 0 "" --ack-previous-failure "corretto payload epilogo" 2>&1)"
code=$?
set -e
[[ $code -eq 1 ]] || fail "ack failure exit=$code, want 1; output=$out"
[[ -f "$TMP/state/generate_called" ]] || fail "ack did not allow submission: $out"
grep -q 'CIRCUIT_BREAKER: failure precedente' <<<"$out" || fail "ack not reported: $out"

# An acknowledged retry that succeeds clears the ledger entry.
rm -f "$TMP/state/fail_deterministic" "$TMP/state/generate_called" "$TMP/state/polls"
out="$(run_poll key-circuit-success 10 0 "" --ack-previous-failure "payload corretto" 2>&1)" || fail "ack success failed: $out"
grep -q 'CERTIFIED_SUMMARY' <<<"$out" || fail "ack success missing certified summary: $out"
if jq -e 'has("test:test")' "$TMP/state/guard.json" >/dev/null 2>&1; then
  fail "success did not clear circuit breaker ledger: $(cat "$TMP/state/guard.json")"
fi

# An empty ack reason is rejected at argument parsing time.
set +e
out="$(VELOX_GUARD_STATE_FILE="$TMP/state/guard.json" "$ROOT/scripts/submit-and-poll.sh" "$TMP/payload.json" test key-circuit-empty 10 --ack-previous-failure '   ' 2>&1)"
code=$?
set -e
[[ $code -eq 2 ]] || fail "empty ack exit=$code, want 2; output=$out"
grep -q 'motivo non vuoto' <<<"$out" || fail "empty ack rejection not reported: $out"

# Ticket 08 (risoluzione-20261216): refuse to re-run a project that already
# has a SUCCEEDED script.generate job unless --ack-project-success is given.
GUARD_DB="$TMP/guard.sqlite"
rm -f "$GUARD_DB"
sqlite3 "$GUARD_DB" <<'SQL'
CREATE TABLE jobs (
  id TEXT PRIMARY KEY, type TEXT NOT NULL, status TEXT NOT NULL,
  project TEXT NOT NULL DEFAULT '', completed_at TEXT,
  idempotency_key TEXT NOT NULL DEFAULT ''
);
INSERT INTO jobs (id,type,status,project,completed_at,idempotency_key)
VALUES ('job-old','script.generate','SUCCEEDED','guardproj','2026-12-16T07:53:00Z','guardproj-v1');
SQL

run_guard() {
  local project="$1" key="$2"
  shift 2
  TEST_STATE="$TMP/state" \
  VELOX_AUTH_BIN="$TMP/auth" \
  VELOX_CURL_BIN="$TMP/bin/curl" \
  VELOX_DF_BIN="$TMP/bin/df" \
  VELOX_MIN_FREE_BYTES=1 \
  VELOX_MIN_FREE_PERCENT=0 \
  VELOX_REQUIRED_STAGING_BYTES=0 \
  VELOX_WORKER_ROOT="$TMP" \
  VELOX_EXPECTED_SERVER_COMMIT="$(git -C "$ROOT" rev-parse --short=12 HEAD)" \
  VELOX_GUARD_STATE_FILE="$TMP/state/guard.json" \
  VELOX_JOBS_DB="$GUARD_DB" \
  VELOX_PREFLIGHT_ONLY=1 \
  "$ROOT/scripts/submit-and-poll.sh" "$TMP/payload.json" "$project" "$key" 10 "$@"
}

set +e
out="$(run_guard guardproj key-guard-blocked 2>&1)"
code=$?
set -e
[[ $code -eq 1 ]] || fail "SUCCEEDED guard exit=$code, want 1; output=$out"
grep -q 'PROJECT_ALREADY_SUCCEEDED' <<<"$out" || fail "SUCCEEDED guard message missing: $out"
grep -q 'job-old' <<<"$out" || fail "SUCCEEDED guard did not show existing job: $out"
grep -q -- '--ack-project-success' <<<"$out" || fail "SUCCEEDED guard ack hint missing: $out"

out="$(run_guard guardproj key-guard-ack --ack-project-success "nuova clip sostituita" 2>&1)" || fail "acked re-run failed: $out"
grep -q 'PROJECT_ALREADY_SUCCEEDED: ri-esecuzione autorizzata' <<<"$out" || fail "acked re-run notice missing: $out"

out="$(run_guard otherproj key-guard-ok 2>&1)" || fail "new project blocked by SUCCEEDED guard: $out"

set +e
out="$(VELOX_JOBS_DB="$GUARD_DB" "$ROOT/scripts/submit-and-poll.sh" "$TMP/payload.json" guardproj key-guard-empty 10 --ack-project-success '   ' 2>&1)"
code=$?
set -e
[[ $code -eq 2 ]] || fail "empty project ack exit=$code, want 2; output=$out"
grep -q 'motivo non vuoto' <<<"$out" || fail "empty project ack rejection not reported: $out"

for delivery_json in \
  '{"result":{"delivery":{"terminal":false,"drive":{"failed":2}}}}' \
  '{"delivery":{"terminal":false,"drive":{"failed":2}}}'; do
  terminal="$(jq -r '(.result.delivery // .delivery // {}) as $d | if ($d.terminal | type) == "boolean" then $d.terminal else "unknown" end' <<<"$delivery_json")"
  failed="$(jq -r '((.result.delivery // .delivery // {}).drive.failed // 0) + ((.result.delivery // .delivery // {}).index.failed // 0)' <<<"$delivery_json")"
  [[ "$terminal" == "false" ]] || fail "delivery false was lost: $delivery_json -> $terminal"
  [[ "$failed" == "2" ]] || fail "delivery failures were lost: $delivery_json -> $failed"
done

echo "OK: submit-and-poll tests passed"
