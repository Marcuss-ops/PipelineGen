#!/usr/bin/env bash
# scripts/deploy/pipelinegen_deploy.sh — the ONE command that turns "deploy"
# from a six-step hunt into build → install → restart → wait-for-ready →
# prove-the-running-binary-is-the-built-one.
#
# Why this exists (measured, not hypothetical)
# --------------------------------------------
# The previous procedure was manual and had three ways to lie:
#   1. `sudo -n install ... | tail` exited 0 even when sudo failed with
#      "a password is required", because the pipe masked the exit code; the
#      failure surfaced only later, by comparing sha1sum by hand.
#   2. The installed binary had to be moved into the path the unit executes
#      (WorkingDirectory/bin/pipelinegen) as a workaround.
#   3. Nothing waited for readiness: /health returned 000 for 45+ seconds and
#      the operator had to poll by eye.
#
# Contract
# --------
#   1. build    — `make build-server` (stamped through platform/buildinfo)
#   2. install  — the built binary IS bin/pipelinegen, the exact path the unit
#                 ExecStart runs, so no privileged install is required
#   3. restart  — scripts/systemd/pipelinegenctl restart (fail-closed `sudo -n`,
#                 never piped, so a denied restart fails the deploy)
#   4. ready    — block until /health answers, bounded by --health-timeout
#   5. identity — sha256 of /proc/<MainPID>/exe MUST equal the built binary
#
# Usage
# -----
#   scripts/deploy/pipelinegen_deploy.sh                 # full deploy
#   scripts/deploy/pipelinegen_deploy.sh --dry-run        # preflight + plan only
#   scripts/deploy/pipelinegen_deploy.sh --skip-build     # deploy the current bin
#   scripts/deploy/pipelinegen_deploy.sh --skip-restart   # install + verify only
#   scripts/deploy/pipelinegen_deploy.sh --status         # inspect checkout/runtime/Rust identity
#   scripts/deploy/pipelinegen_deploy.sh --refresh-rust   # rebuild local BrainRust artifacts first
#
# Exit codes
# ----------
#   0 success, 1 deploy/verification failure, 2 preflight/usage error.
#
# Testability: every external command is overridable via an env var so the
# self-test (scripts/deploy/deploy_selftest.sh) can exercise the restart,
# ready-wait and identity stages against fakes with no live systemd.
set -Eeuo pipefail

SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
ROOT_DIR="$(cd -- "$SCRIPT_DIR/../.." && pwd)"

SERVICE="${DEPLOY_SERVICE:-pipelinegen.service}"
BASE_URL="${VELOX_BASE_URL:-http://127.0.0.1:8000}"
HEALTH_TIMEOUT="${DEPLOY_HEALTH_TIMEOUT:-90}"
READY_TIMEOUT="${DEPLOY_READY_TIMEOUT:-90}"
DRAIN_SECONDS="${DEPLOY_DRAIN_SECONDS:-15}"
# Disk guard (ticket belen-stefano-postmortem/10): a deploy that needs to write
# a rebuild must not start on a full filesystem. 5% or 2 GiB is the hard floor;
# 15% is the warning band.
DISK_PATH="${DEPLOY_DISK_PATH:-$ROOT_DIR}"
MIN_FREE_PERCENT="${DEPLOY_MIN_FREE_PERCENT:-5}"
MIN_FREE_BYTES="${DEPLOY_MIN_FREE_BYTES:-2147483648}"

MAKE_BIN="${DEPLOY_MAKE_BIN:-make}"
CURL_BIN="${DEPLOY_CURL_BIN:-curl}"
SHA256_BIN="${DEPLOY_SHA256_BIN:-sha256sum}"
SHA1_BIN="${DEPLOY_SHA1_BIN:-sha1sum}"
SYSTEMCTL_BIN="${DEPLOY_SYSTEMCTL_BIN:-systemctl}"
SUDO_BIN="${DEPLOY_SUDO_BIN:-sudo}"
PIPELINEGENCTL_BIN="${DEPLOY_PIPELINEGENCTL_BIN:-$ROOT_DIR/scripts/systemd/pipelinegenctl}"
PROC_ROOT="${DEPLOY_PROC_ROOT:-/proc}"

BIN_PATH="${DEPLOY_BIN_PATH:-$ROOT_DIR/bin/pipelinegen}"
# Production deploys are serialized by the shared operational lock acquired
# after argument parsing above.
BRAINRUST_MANIFEST="${DEPLOY_BRAINRUST_MANIFEST:-$ROOT_DIR/bin/BRAINRUST_RELEASE.json}"

DRY_RUN=0
SKIP_BUILD=0
SKIP_RESTART=0
STATUS_ONLY=0
REFRESH_RUST=0
for arg in "$@"; do
  case "$arg" in
    --dry-run)      DRY_RUN=1 ;;
    --skip-build)   SKIP_BUILD=1 ;;
    --skip-restart) SKIP_RESTART=1 ;;
    --status)       STATUS_ONLY=1 ;;
    --refresh-rust) REFRESH_RUST=1 ;;
    -h|--help)      sed -n '2,50p' "${BASH_SOURCE[0]}"; exit 0 ;;
    *) printf 'unknown argument: %s\n' "$arg" >&2; exit 2 ;;
  esac
done

if [ "$STATUS_ONLY" = "1" ]; then
  [ "$#" = "1" ] || { printf '[deploy] --status must be used alone\n' >&2; exit 2; }
  exec bash "$ROOT_DIR/scripts/deploy/pipelinegen_deploy_status.sh"
fi
[ "$SKIP_BUILD" = "0" ] || [ "$REFRESH_RUST" = "0" ] || { printf '[deploy] ERROR: --refresh-rust requires the normal Go build; remove --skip-build\n' >&2; exit 1; }

log() { printf '[deploy] %s\n' "$*"; }
die() { printf '[deploy] ERROR: %s\n' "$*" >&2; exit 1; }

# One production operation per host (ticket belen-stefano-postmortem/09). The
# lock is taken before the build and held through install, restart and the
# identity check, so two agents cannot install different binaries at once.
# shellcheck source=../lib/production-lock.sh
source "$ROOT_DIR/scripts/lib/production-lock.sh"
velox_production_lock_acquire "deploy ${SERVICE}" || exit $?

require_cmd() {
  command -v "$1" >/dev/null 2>&1 || die "missing required command: $1"
}

file_sha256() { "$SHA256_BIN" "$1" | cut -d' ' -f1; }

# ── 1. build ──────────────────────────────────────────────────────────
# ── 0. preflight ──────────────────────────────────────────────────────
# The 2026-11-03 deploy attempts failed for two avoidable reasons: the binary
# was invoked as bare `pipelinegenctl` (not in PATH) and `sudo -n` had no
# restricted rule, so the restart was denied only after a full build. Both are
# now checked up front, before spending a build.
systemctl_path() {
  command -v "$SYSTEMCTL_BIN" 2>/dev/null || printf '%s' "$SYSTEMCTL_BIN"
}

# `sudo -n -l <cmd>` checks the exact restricted rule, not general NOPASSWD.
# `sudo -n true` would reject a correct per-service rule and send operators
# looking for a broader privilege they do not need.
sudo_can_restart() {
  "$SUDO_BIN" -n -l "$(systemctl_path)" restart "$SERVICE" >/dev/null 2>&1
}

step_rust_freshness() {
  local brainrust="$ROOT_DIR/../BrainRust" out
  local source
  # rust-fetch installs a checksum-pinned release. A sibling checkout is
  # unrelated to those bytes and must not make a release deploy fail merely
  # because that checkout has local edits.
  [ -s "$BRAINRUST_MANIFEST" ] || die "missing BrainRust release manifest: $BRAINRUST_MANIFEST"
  source="$(python3 - "$BRAINRUST_MANIFEST" <<'PY'
import json, sys
with open(sys.argv[1], encoding="utf-8") as f:
    data = json.load(f)
print(data.get("source", "release"))
PY
)"
  if [ "$source" != "worktree" ]; then
    log "rust: installed source=$source is release-pinned; sibling checkout freshness is not applicable"
    return 0
  fi
  if [ "$REFRESH_RUST" = "1" ]; then
    log "rust: freshness check deferred until requested local rebuild"
    return 0
  fi
  # Locally-built binaries are attributable to the BrainRust worktree and need
  # a freshness check against that exact checkout.
  if [ ! -d "$brainrust/.git" ] && [ ! -f "$brainrust/.git" ]; then
    die "semantic-engine source=worktree but BrainRust checkout is missing at $brainrust"
  fi
  if [ "${DEPLOY_SKIP_RUST_FRESHNESS:-0}" = "1" ]; then
    log "rust: freshness check skipped (DEPLOY_SKIP_RUST_FRESHNESS=1)"
    return 0
  fi
  if out="$(bash "$ROOT_DIR/scripts/ci/build-semantic-engine.sh" --check 2>&1)"; then
    log "rust: $out"
    return 0
  fi
  die "$out (rebuild with 'make build-rust-local' or set DEPLOY_SKIP_RUST_FRESHNESS=1)"
}

step_refresh_rust() {
  [ "$REFRESH_RUST" = "1" ] || return 0
  log "rust: make build-rust-local"
  "$MAKE_BIN" -C "$ROOT_DIR" build-rust-local
  local out
  if out="$(bash "$ROOT_DIR/scripts/ci/build-semantic-engine.sh" --check 2>&1)"; then
    log "rust: refreshed artifacts verified: $out"
  else
    die "refreshed BrainRust artifacts failed verification: $out"
  fi
}

# ── 0. disk guard ─────────────────────────────────────────────────────
# `df -Pk` prints one line per filesystem with 1K blocks, avoiding the wrapped
# long-device-name output. The byte floor catches a small volume where 5% is
# still only a few hundred MB.
step_disk_guard() {
  require_cmd df
  local avail_kb used_pct free_pct
  read -r avail_kb used_pct <<<"$(df -Pk "$DISK_PATH" | awk 'NR==2 {gsub("%","",$5); print $4, $5}')"
  if ! [[ "$avail_kb" =~ ^[0-9]+$ && "$used_pct" =~ ^[0-9]+$ ]]; then
    die "cannot read free space for $DISK_PATH"
  fi
  free_pct=$((100 - used_pct))
  if [ "$free_pct" -lt 15 ]; then
    log "WARN: disk free ${free_pct}% at $DISK_PATH is below the 15% warning band"
  fi
  if [ "$free_pct" -lt "$MIN_FREE_PERCENT" ]; then
    die "disk free ${free_pct}% is below the ${MIN_FREE_PERCENT}% floor at $DISK_PATH; run 'velox gc --apply' first"
  fi
  if [ $((avail_kb * 1024)) -lt "$MIN_FREE_BYTES" ]; then
    die "disk free $((avail_kb / 1024)) MiB is below the $((MIN_FREE_BYTES / 1024 / 1024)) MiB floor at $DISK_PATH; run 'velox gc --apply' first"
  fi
  log "disk: ${free_pct}% free ($((avail_kb / 1024)) MiB) at $DISK_PATH"
}

step_preflight() {
  step_disk_guard
  step_rust_freshness
  if [ "$SKIP_RESTART" = "1" ]; then
    log "preflight: restart skipped (--skip-restart)"
    return 0
  fi
  [ -x "$PIPELINEGENCTL_BIN" ] || die "pipelinegenctl not found or not executable: $PIPELINEGENCTL_BIN (set DEPLOY_PIPELINEGENCTL_BIN or run from the repo)"
  require_cmd "$SYSTEMCTL_BIN"
  if ! sudo_can_restart; then
    die "restricted passwordless sudo is not configured for '$(systemctl_path) restart $SERVICE': add the NOPASSWD rule (see scripts/systemd/pipelinegenctl) or run the deploy as root"
  fi
  log "preflight: pipelinegenctl present, sudo -n can restart $SERVICE"
}

step_build() {
  if [ "$SKIP_BUILD" = "1" ]; then
    log "build: skipped (--skip-build); using $BIN_PATH"
  else
    log "build: make build-server"
    require_cmd "$MAKE_BIN"
    "$MAKE_BIN" -C "$ROOT_DIR" build-server
    # The operator CLIs are part of the deployment: if they are not rebuilt
    # from this commit, `admin` diagnoses the previous contract (ticket 16,
    # P2-8).
    log "build: make build-tools"
    "$MAKE_BIN" -C "$ROOT_DIR" build-tools
  fi
  [ -f "$BIN_PATH" ] || die "built binary not found at $BIN_PATH"
  [ -x "$BIN_PATH" ] || die "built binary is not executable: $BIN_PATH"
  BUILT_SHA="$(file_sha256 "$BIN_PATH")"
  BUILT_SHA1="$("$SHA1_BIN" "$BIN_PATH" | cut -d' ' -f1)"
  log "build: sha256=$BUILT_SHA"
  for tool in admin velox; do
    tool_path="$ROOT_DIR/bin/$tool"
    if [ -x "$tool_path" ]; then
      log "build: tool $tool sha256=$(file_sha256 "$tool_path")"
    elif [ "$SKIP_BUILD" = "1" ]; then
      log "build: WARN tool $tool unavailable (--skip-build); its revision is not attributable"
    else
      die "built tool not found or not executable: $tool_path"
    fi
  done
}

# ── 2. install ────────────────────────────────────────────────────────
# No privileged install: the unit executes $ROOT_DIR/bin/pipelinegen, which is
# exactly where `make build-server` writes. Replacing the file is atomic from
# the running process's point of view (Linux keeps the old inode open), and the
# restart below is what makes the new inode the running one.
step_install() {
  log "install: $BIN_PATH is already the unit's ExecStart path — no sudo install"
}

# ── 3. drain ──────────────────────────────────────────────────────────
# pipelinegen has no active-job query endpoint, so the deploy reserves an
# explicit window before SIGTERM. It is configurable per environment; 0 skips
# the wait for hermetic tests. A restart is never silent: the window is logged.
step_drain() {
  if [ "$SKIP_RESTART" = "1" ]; then
    log "drain: skipped (--skip-restart)"
    return 0
  fi
  case "$DRAIN_SECONDS" in
    ''|*[!0-9]*) die "DEPLOY_DRAIN_SECONDS must be a non-negative integer (got '$DRAIN_SECONDS')" ;;
  esac
  log "drain: waiting ${DRAIN_SECONDS}s before restart for in-flight jobs"
  sleep "$DRAIN_SECONDS"
}

step_sync_tts_runtime() {
  if [ "${DEPLOY_TTS_SYNC:-1}" = "0" ]; then
    log "TTS runtime sync: skipped by DEPLOY_TTS_SYNC=0"
    return 0
  fi
  local python_bin="${DEPLOY_TTS_PYTHON:-$ROOT_DIR/.venv-whisper/bin/python3}"
  local requirements="$ROOT_DIR/scripts/requirements-tts.txt"
  [ -x "$python_bin" ] || die "TTS Python runtime not found: $python_bin"
  [ -f "$requirements" ] || die "TTS requirements not found: $requirements"
  local expected installed
  expected="$(sed -nE 's/^edge-tts==([0-9]+(\.[0-9]+){1,3})$/\1/p' "$requirements")"
  [ -n "$expected" ] || die "requirements-tts.txt must contain one exact edge-tts pin"
  installed="$("$python_bin" -c 'import importlib.metadata as m; print(m.version("edge-tts"))' 2>/dev/null || true)"
  if [ "$installed" != "$expected" ]; then
    log "TTS runtime: syncing edge-tts $installed -> $expected"
    "$python_bin" -m pip install --disable-pip-version-check --no-cache-dir --requirement "$requirements" \
      || die "failed to install the pinned Edge TTS runtime"
    installed="$("$python_bin" -c 'import importlib.metadata as m; print(m.version("edge-tts"))' 2>/dev/null || true)"
  fi
  [ "$installed" = "$expected" ] || die "TTS runtime version mismatch: expected $expected, found ${installed:-missing}"
  log "TTS runtime: edge-tts $installed verified"
}

# ── 4. restart ────────────────────────────────────────────────────────
step_restart() {
  if [ "$SKIP_RESTART" = "1" ]; then
    log "restart: skipped (--skip-restart)"
    return 0
  fi
  log "restart: pipelinegenctl restart (fail-closed sudo -n)"
  # IMPORTANT: never pipe this. A pipe would mask the exit code — the exact
  # failure that let a denied `sudo -n install` report success.
  if ! DEPLOY_SYSTEMCTL_BIN="$SYSTEMCTL_BIN" "$PIPELINEGENCTL_BIN" restart; then
    die "restart failed (check the restricted sudoers rule for $SERVICE)"
  fi
}

# ── 4. wait for ready ─────────────────────────────────────────────────
step_wait_health() {
  require_cmd "$CURL_BIN"
  local deadline=$((SECONDS + HEALTH_TIMEOUT))
  log "ready: waiting for $BASE_URL/health (max ${HEALTH_TIMEOUT}s)"
  while :; do
    if "$CURL_BIN" -sf --max-time 2 "$BASE_URL/health" >/dev/null 2>&1; then
      log "ready: /health answered"
      return 0
    fi
    if [ "$SECONDS" -ge "$deadline" ]; then
      die "/health did not answer within ${HEALTH_TIMEOUT}s"
    fi
    sleep 2
  done
}

# ── 5. identity ───────────────────────────────────────────────────────
main_pid() {
  "$SYSTEMCTL_BIN" show -p MainPID --value "$SERVICE" 2>/dev/null | tr -d '[:space:]'
}

step_identity() {
  if [ "$SKIP_RESTART" = "1" ]; then
    log "identity: skipped (--skip-restart)"
    return 0
  fi
  require_cmd "$SYSTEMCTL_BIN"
  local pid running_sha deadline
  deadline=$((SECONDS + READY_TIMEOUT))
  while :; do
    pid="$(main_pid)"
    if [ -n "$pid" ] && [ "$pid" != "0" ] && [ -e "$PROC_ROOT/$pid/exe" ]; then
      break
    fi
    [ "$SECONDS" -ge "$deadline" ] && die "no MainPID for $SERVICE after restart"
    sleep 1
  done
  running_sha="$(file_sha256 "$PROC_ROOT/$pid/exe")"
  if [ "$running_sha" != "$BUILT_SHA" ]; then
    die "running binary ($running_sha) is NOT the built binary ($BUILT_SHA)"
  fi
  log "identity: MainPID=$pid sha256=$running_sha — running IS the built binary"
}

step_rust_identity() {
  local out source expected_semantic expected_muscles actual_semantic actual_muscles
  source="$(python3 - "$BRAINRUST_MANIFEST" <<'PY'
import json, sys
with open(sys.argv[1], encoding="utf-8") as f:
    print(json.load(f).get("source", "release"))
PY
  )"
  if [ "$source" != "worktree" ]; then
    expected_semantic="$(python3 - "$BRAINRUST_MANIFEST" <<'PY'
import json, sys
with open(sys.argv[1], encoding="utf-8") as f:
    print(json.load(f).get("binaries", {}).get("semantic-engine", ""))
PY
    )"
    expected_muscles="$(python3 - "$BRAINRUST_MANIFEST" <<'PY'
import json, sys
with open(sys.argv[1], encoding="utf-8") as f:
    print(json.load(f).get("binaries", {}).get("pipelinegen-muscles", ""))
PY
    )"
    actual_semantic="$(file_sha256 "$ROOT_DIR/bin/semantic-engine")"
    actual_muscles="$(file_sha256 "$ROOT_DIR/bin/pipelinegen-muscles")"
    [ -n "$expected_semantic" ] && [ "$expected_semantic" = "$actual_semantic" ] \
      || die "release semantic-engine does not match the BrainRust manifest"
    [ -n "$expected_muscles" ] && [ "$expected_muscles" = "$actual_muscles" ] \
      || die "release pipelinegen-muscles does not match the BrainRust manifest"
    log "rust identity: release-pinned binaries match manifest sha256"
    return 0
  fi
  if out="$(bash "$ROOT_DIR/scripts/ci/build-semantic-engine.sh" --check 2>&1)"; then
    log "rust identity: manifest and installed semantic-engine match BrainRust HEAD: $out"
  else
    die "post-deploy BrainRust identity check failed: $out"
  fi
}

if [ "$DRY_RUN" = "1" ]; then
  log "DRY RUN — plan only"
  log "  service:      $SERVICE"
  log "  base url:     $BASE_URL"
  log "  binary:       $BIN_PATH"
  log "  build:        $([ "$SKIP_BUILD" = "1" ] && echo skip || echo 'make build-server + build-tools')"
  log "  tools:        $ROOT_DIR/bin/{admin,velox} sha256 logged after build"
  log "  disk:         ${DISK_PATH} (floor ${MIN_FREE_PERCENT}% / $((MIN_FREE_BYTES / 1024 / 1024)) MiB)"
  log "  drain:        $([ "$SKIP_RESTART" = "1" ] && echo skip || echo "${DRAIN_SECONDS}s before restart")"
  log "  restart:      $([ "$SKIP_RESTART" = "1" ] && echo skip || echo "$PIPELINEGENCTL_BIN restart")"
  if [ "$SKIP_RESTART" = "1" ]; then
    log "  preflight:    restart skipped, pipelinegenctl not required"
  elif [ -x "$PIPELINEGENCTL_BIN" ]; then
    log "  preflight:    pipelinegenctl present"
  else
    log "  preflight:    pipelinegenctl MISSING ($PIPELINEGENCTL_BIN)"
  fi
  if [ "$SKIP_RESTART" != "1" ] && sudo_can_restart; then
    log "  preflight:    sudo -n can restart $SERVICE"
  elif [ "$SKIP_RESTART" != "1" ]; then
    log "  preflight:    sudo -n CANNOT restart $SERVICE (deploy will fail closed)"
  fi
  log "  ready probe:  $BASE_URL/health (timeout ${HEALTH_TIMEOUT}s)"
  log "  identity:     sha256($PROC_ROOT/<MainPID>/exe) == sha256($BIN_PATH)"
  log "  rust refresh: $([ "$REFRESH_RUST" = "1" ] && echo 'make build-rust-local' || echo skip)"
  exit 0
fi

step_preflight
step_refresh_rust
step_build
step_install
step_drain
step_sync_tts_runtime
step_restart
step_wait_health
step_identity
step_rust_identity

printf '[deploy] OK  sha256=%s  sha1=%s\n' "$BUILT_SHA" "$BUILT_SHA1"
