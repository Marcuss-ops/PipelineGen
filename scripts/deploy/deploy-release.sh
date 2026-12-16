#!/usr/bin/env bash
# Deploy an immutable release with a running-job guard, cooperative drain,
# atomic symlink switch and health-based rollback.
#
# Usage: scripts/deploy/deploy-release.sh <git-sha> [--drain] [--dry-run]
# Env:
#   PIPELINEGEN_RELEASES_ROOT  default /opt/pipelinegen/releases
#   PIPELINEGEN_CURRENT_LINK   default /opt/pipelinegen/current
#   PIPELINEGEN_SERVICE        default pipelinegen.service
#   PIPELINEGEN_BASE_URL       default http://127.0.0.1:8000
#   PIPELINEGEN_DATA_DIR       default ./data (for jobs/jobs.db.sqlite)
#   DEPLOY_DRAIN_TIMEOUT_SEC   default 3600
#   DEPLOY_HEALTH_TIMEOUT_SEC  default 90
set -Eeuo pipefail

ROOT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.." && pwd)"
RELEASES_ROOT="${PIPELINEGEN_RELEASES_ROOT:-/opt/pipelinegen/releases}"
CURRENT_LINK="${PIPELINEGEN_CURRENT_LINK:-/opt/pipelinegen/current}"
SERVICE="${PIPELINEGEN_SERVICE:-pipelinegen.service}"
BASE_URL="${PIPELINEGEN_BASE_URL:-http://127.0.0.1:8000}"
DATA_DIR="${PIPELINEGEN_DATA_DIR:-$ROOT_DIR/data}"
DRAIN_TIMEOUT="${DEPLOY_DRAIN_TIMEOUT_SEC:-3600}"
HEALTH_TIMEOUT="${DEPLOY_HEALTH_TIMEOUT_SEC:-90}"
SUDO_BIN="${DEPLOY_SUDO_BIN:-sudo}"
SYSTEMCTL_BIN="${DEPLOY_SYSTEMCTL_BIN:-systemctl}"

SHA=""
DRAIN=0
DRY_RUN=0
for arg in "$@"; do
  case "$arg" in
    --drain) DRAIN=1 ;;
    --dry-run) DRY_RUN=1 ;;
    -h|--help) sed -n '2,20p' "${BASH_SOURCE[0]}"; exit 0 ;;
    -*) printf '[deploy-release] unknown option: %s\n' "$arg" >&2; exit 2 ;;
    *)
      [ -z "$SHA" ] || { printf '[deploy-release] only one SHA is accepted\n' >&2; exit 2; }
      SHA="$arg"
      ;;
  esac
done

log() { printf '[deploy-release] %s\n' "$*"; }
die() { printf '[deploy-release] ERROR: %s\n' "$*" >&2; exit 1; }
[ -n "$SHA" ] || { printf '[deploy-release] usage: %s <git-sha> [--drain] [--dry-run]\n' "$0" >&2; exit 2; }
case "$SHA" in *[!0-9a-f]*) die "release SHA must be lowercase hex: $SHA" ;; esac
[ "${#SHA}" -eq 40 ] || die "release SHA must be a full 40-character commit: $SHA"

# Serialize the whole release against builds and other deploys. A dry run is
# read-only and does not take the operational lock.
# shellcheck source=../lib/production-lock.sh
source "$ROOT_DIR/scripts/lib/production-lock.sh"
if [ "$DRY_RUN" != "1" ]; then
  velox_production_lock_acquire "deploy release $SHA" || exit $?
fi

RELEASE_DIR="$RELEASES_ROOT/$SHA"
[ -x "$RELEASE_DIR/pipelinegen" ] || die "release binary not found: $RELEASE_DIR/pipelinegen (run scripts/build-release.sh first)"
[ -x "$RELEASE_DIR/admin" ] || die "release admin not found: $RELEASE_DIR/admin"

# Refuse a release directory whose recorded or embedded revision does not match
# the SHA being deployed. A stale binary is worse than a failed deploy: the
# service would run code nobody can attribute while /health reports a commit
# that does not belong to it.
recorded_sha="$(sed -n 's/^sha=//p' "$RELEASE_DIR/VERSION" 2>/dev/null | head -n1)"
[ "$recorded_sha" = "$SHA" ] || die "release VERSION records '${recorded_sha:-nothing}', expected $SHA"
embedded_sha="$(grep -ao 'GitCommit=[0-9a-f]\{7,40\}' "$RELEASE_DIR/pipelinegen" | head -n1 | cut -d= -f2)"
[ -n "$embedded_sha" ] || die "release pipelinegen carries no embedded GitCommit; rebuild with scripts/build-release.sh"
case "$SHA" in
  "$embedded_sha"*) ;;
  *) die "release pipelinegen embeds commit $embedded_sha, not $SHA" ;;
esac

git -C "$ROOT_DIR" cat-file -e "$SHA^{commit}" 2>/dev/null || die "commit $SHA is not in this repository"
if git -C "$ROOT_DIR" rev-parse --verify origin/main >/dev/null 2>&1; then
  git -C "$ROOT_DIR" merge-base --is-ancestor "$SHA" origin/main || die "commit $SHA is not on origin/main"
else
  die "origin/main is unavailable, so the release provenance cannot be verified"
fi

running_jobs() {
  python3 - "$DATA_DIR/jobs/jobs.db.sqlite" <<'PY'
import sqlite3, sys
path = sys.argv[1]
try:
    db = sqlite3.connect(f"file:{path}?mode=ro", uri=True)
    row = db.execute("SELECT COUNT(*) FROM jobs WHERE UPPER(status)='RUNNING'").fetchone()
    print(int(row[0] if row else 0))
except Exception:
    # An unreadable job DB is NOT zero running jobs. Fail closed.
    print("UNKNOWN")
PY
}

count="$(running_jobs)"
[ "$count" != "UNKNOWN" ] || die "cannot read $DATA_DIR/jobs/jobs.db.sqlite; refusing to deploy without the running-job guard"
log "running jobs: $count"
if [ "$DRY_RUN" = "1" ]; then
  log "DRY RUN — release: $RELEASE_DIR"
  log "DRY RUN — would stop $SERVICE, point $CURRENT_LINK at $SHA, start and verify $BASE_URL/health"
  [ "$count" = "0" ] || [ "$DRAIN" = "1" ] || log "DRY RUN — would REFUSE: $count running job(s), pass --drain"
  exit 0
fi

if [ "$count" != "0" ]; then
  [ "$DRAIN" = "1" ] || die "$count job(s) RUNNING; pass --drain to wait, or wait for them explicitly"
  deadline=$((SECONDS + DRAIN_TIMEOUT))
  while [ "$count" != "0" ]; do
    [ "$SECONDS" -lt "$deadline" ] || die "drain timed out after ${DRAIN_TIMEOUT}s with $count job(s) still RUNNING"
    log "drain: $count job(s) still RUNNING; waiting 10s"
    sleep 10
    count="$(running_jobs)"
    [ "$count" != "UNKNOWN" ] || die "job DB became unreadable during drain"
  done
  log "drain: complete"
fi

previous=""
if [ -L "$CURRENT_LINK" ]; then previous="$(readlink -f "$CURRENT_LINK" || true)"; fi
log "previous release: ${previous:-none}"
"$SUDO_BIN" -n "$SYSTEMCTL_BIN" stop "$SERVICE" || die "failed to stop $SERVICE (restricted sudo?)"

switch_link() {
  local target="$1" tmp
  tmp="$(dirname "$CURRENT_LINK")/.current-$$"
  ln -sfn "$target" "$tmp"
  # rename(2) replaces the symlink atomically; there is no window where
  # /opt/pipelinegen/current is missing.
  mv -Tf "$tmp" "$CURRENT_LINK"
}
switch_link "$RELEASE_DIR" || die "failed to switch $CURRENT_LINK"
"$SUDO_BIN" -n "$SYSTEMCTL_BIN" start "$SERVICE" || {
  log "start failed; rolling back to ${previous:-no previous release}"
  [ -n "$previous" ] && switch_link "$previous"
  "$SUDO_BIN" -n "$SYSTEMCTL_BIN" start "$SERVICE" || true
  die "service failed to start after deploy"
}

deadline=$((SECONDS + HEALTH_TIMEOUT))
while :; do
  body="$(curl -sf --max-time 3 "$BASE_URL/health" 2>/dev/null || true)"
  ready_code="$(curl -sS -o /dev/null -w '%{http_code}' --max-time 3 "$BASE_URL/ready" 2>/dev/null || true)"
  if [ -n "$body" ] && python3 - "$SHA" "$body" <<'PY'
import json, sys
try:
    body = json.loads(sys.argv[2])
except Exception:
    raise SystemExit(1)
ok = bool(body.get("ok")) and not bool(body.get("git_dirty")) and body.get("release_sha") == sys.argv[1]
raise SystemExit(0 if ok else 1)
PY
  then
    if [ "$ready_code" = "200" ]; then
      log "health: release_sha=$SHA ok=true git_dirty=false; ready=200"
      exit 0
    fi
    log "health confirmed release $SHA but /ready returned ${ready_code:-none}; waiting"
  fi
  if [ "$SECONDS" -ge "$deadline" ]; then
    log "health did not confirm release $SHA within ${HEALTH_TIMEOUT}s; rolling back"
    "$SUDO_BIN" -n "$SYSTEMCTL_BIN" stop "$SERVICE" || true
    [ -n "$previous" ] && switch_link "$previous"
    "$SUDO_BIN" -n "$SYSTEMCTL_BIN" start "$SERVICE" || true
    die "deploy of $SHA failed health/ready verification; previous release restored"
  fi
  sleep 2
done
