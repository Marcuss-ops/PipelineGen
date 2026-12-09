#!/usr/bin/env bash
# Self-test for pipelinegenctl's fail-closed guards: active-job drain, rogue
# port owner (PID mismatch), and inactive-but-answering service.
set -Eeuo pipefail

ROOT="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.." && pwd)"
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT
mkdir -p "$TMP/bin"

cat > "$TMP/bin/curl" <<'CURL'
#!/usr/bin/env bash
case "${*: -1}" in
  */health)
    pid="${TEST_HEALTH_PID:-}"
    if [[ -z "$pid" ]]; then
      # Nothing answers before a restart; the restarted unit does.
      [[ -e "${TEST_RESTART_MARKER:-}" ]] || exit 7
      pid="${TEST_MAIN_PID:-42424}"
    fi
    printf '{"build":{"pid":%s}}\n' "$pid"
    ;;
  */api/jobs\?status=RUNNING\&limit=1)
    [[ -z "${TEST_JOBS_QUERIED:-}" ]] || : > "$TEST_JOBS_QUERIED"
    printf '{"jobs":[{"status":"RUNNING"}],"count":%s}\n' "$TEST_RUNNING_COUNT"
    ;;
  *) exit 0 ;;
esac
CURL
cat > "$TMP/bin/jq" <<'JQ'
#!/usr/bin/env bash
body="$(cat)"
if [[ "$body" =~ \"pid\"[[:space:]]*:[[:space:]]*([0-9]+) ]]; then
  printf '%s\n' "${BASH_REMATCH[1]}"
  exit 0
fi
if [[ "$body" =~ \"count\"[[:space:]]*:[[:space:]]*([0-9]+) ]]; then
  printf '%s\n' "${BASH_REMATCH[1]}"
  exit 0
fi
exit 1
JQ
cat > "$TMP/bin/auth" <<'AUTH'
#!/usr/bin/env bash
export VELOX_ADMIN_TOKEN=test-token
exec "$@"
AUTH
cat > "$TMP/bin/systemctl" <<'SYSTEMCTL'
#!/usr/bin/env bash
if [[ "$1" == "is-active" && "${TEST_SERVICE_ACTIVE:-1}" == "0" && ! -e "${TEST_RESTART_MARKER:-}" ]]; then exit 3; fi
if [[ "$1" == "is-active" ]]; then exit 0; fi
if [[ "$1" == "show" ]]; then printf '%s\n' "${TEST_MAIN_PID:-0}"; exit 0; fi
if [[ "$1" == "restart" ]]; then : > "$TEST_RESTART_MARKER"; exit 0; fi
exit 0
SYSTEMCTL
cat > "$TMP/bin/sudo" <<'SUDO'
#!/usr/bin/env bash
[[ "$1" == "-n" ]] && shift
exec "$@"
SUDO
chmod +x "$TMP/bin/"*

export TEST_HEALTH_PID="${TEST_HEALTH_PID-42424}"
export TEST_MAIN_PID="${TEST_MAIN_PID-42424}"

run_ctl() {
  local args=(restart)
  [[ -z "${2:-}" ]] || args+=("$2")
  TEST_RUNNING_COUNT="$1" TEST_SERVICE_ACTIVE="${3:-1}" TEST_RESTART_MARKER="$TMP/restarted" TEST_JOBS_QUERIED="$TMP/jobs-queried" \
  WITH_VELOX_AUTH_BIN="$TMP/bin/auth" CURL_BIN="$TMP/bin/curl" JQ_BIN="$TMP/bin/jq" \
  SYSTEMCTL_BIN="$TMP/bin/systemctl" SUDO_BIN="$TMP/bin/sudo" \
  PIPELINEGEN_BASE_URL="http://127.0.0.1:8000" \
  "$ROOT/scripts/systemd/pipelinegenctl" "${args[@]}"
}

expect_refused() {
  local label="$1" out code
  set +e
  out="$(run_ctl 0 2>&1)"
  code=$?
  set -e
  [[ $code -eq 1 ]] || { echo "$label: expected refusal (exit 1), got $code: $out" >&2; exit 1; }
  [[ ! -e "$TMP/restarted" ]] || { echo "$label: refused restart reached systemctl" >&2; exit 1; }
}

set +e
out="$(run_ctl 1 2>&1)"
code=$?
set -e
[[ $code -eq 1 && "$out" == *"RUNNING job(s) found"* ]] || { echo "active-job restart was not refused: $out" >&2; exit 1; }
[[ ! -e "$TMP/restarted" ]] || { echo "refused restart reached systemctl" >&2; exit 1; }

run_ctl 0 >/dev/null
[[ -e "$TMP/restarted" ]] || { echo "idle restart did not reach systemctl" >&2; exit 1; }
rm "$TMP/restarted"
run_ctl 1 --force >/dev/null
[[ -e "$TMP/restarted" ]] || { echo "forced restart did not reach systemctl" >&2; exit 1; }

rm -f "$TMP/restarted" "$TMP/jobs-queried"
TEST_HEALTH_PID="" run_ctl 1 "" 0 >/dev/null
[[ -e "$TMP/restarted" ]] || { echo "inactive service restart did not reach systemctl" >&2; exit 1; }
[[ ! -e "$TMP/jobs-queried" ]] || { echo "inactive service queried an unavailable jobs endpoint" >&2; exit 1; }

# Rogue process: the port answers, but it is not systemd's MainPID. The restart
# must be refused even though the unit looks active.
rm -f "$TMP/restarted" "$TMP/jobs-queried"
TEST_HEALTH_PID=99999 expect_refused "rogue port owner (pid 99999)"

# The unit is inactive, yet something answers /health: treat that as a rogue
# instance, not as "stopped" (this was the 2026-12-09 crash-loop blind spot).
rm -f "$TMP/restarted"
TEST_SERVICE_ACTIVE=0 TEST_HEALTH_PID=99999 expect_refused "inactive but answering"

echo "pipelinegenctl guards (jobs, rogue owner, inactive-but-answering): PASS"
