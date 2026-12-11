#!/usr/bin/env bash
# scripts/lib/production-lock.sh — one operational lock for every action that
# can interrupt a running production.
#
# Ticket belen-stefano-postmortem/09: two agents deployed different binaries,
# a third built Chronon3d, and a GC ran while three longforms were rendering.
# The result was 3 jobs killed at 70%, SQLite lock failures and a /ready=503
# deploy. Advice is not a control; this lock is.
#
# Use it from a bash script:
#
#   source "$(dirname "$0")/lib/production-lock.sh"
#   velox_production_lock_acquire deploy || exit $?
#   ...
#   velox_production_lock_release   # also installed as an EXIT trap
#
# The lock covers the WHOLE operation (build, install, restart, smoke test),
# not only the systemctl call. `flock` releases automatically when the holder
# dies, so a crashed agent cannot leave a permanent lock.
#
# Exit code 75 is EX_TEMPFAIL: "another production operation is in progress".

VELOX_PRODUCTION_LOCK="${VELOX_PRODUCTION_LOCK:-/var/lock/velox-production.lock}"
VELOX_PRODUCTION_LOCK_WAIT="${VELOX_PRODUCTION_LOCK_WAIT:-0}"
VELOX_PRODUCTION_LOCK_FD="${VELOX_PRODUCTION_LOCK_FD:-9}"
# Never clobber an inherited marker: a child that sources this file (a deploy
# calling pipelinegenctl restart) must inherit "already held", otherwise the
# re-entrancy check below is dead code and the child re-opens the lock file and
# refuses its own parent with exit 75.
VELOX_LOCK_HELD="${VELOX_LOCK_HELD:-0}"

velox_production_lock_path() {
    printf '%s' "${VELOX_PRODUCTION_LOCK}"
}

# velox_production_lock_acquire <purpose> [--wait seconds]
# Returns 0 on success, 75 when the lock is held by another operation.
velox_production_lock_acquire() {
    local purpose="${1:-production operation}"
    local wait="${2:-}"
    # Re-entrancy: a deploy acquires the lock and then invokes pipelinegenctl
    # restart as a child. Without this the child would fight its own parent.
    # The marker is exported deliberately; it is not a user-facing bypass
    # switch (a root operator can always bypass any advisory lock).
    if [ "${VELOX_LOCK_HELD:-0}" = "1" ]; then
        printf '[production-lock] already held by this operation (%s)\n' "$purpose" >&2
        return 0
    fi
    if [[ "$wait" == "--wait" ]]; then
        wait="${3:-$VELOX_PRODUCTION_LOCK_WAIT}"
    fi
    [[ "$wait" =~ ^[0-9]+$ ]] || wait="$VELOX_PRODUCTION_LOCK_WAIT"

    local lock="$VELOX_PRODUCTION_LOCK"
    local dir
    dir="$(dirname -- "$lock")"
    # /var/lock is root-owned on most hosts. An operator/agent running as the
    # service user still needs a shared lock, so fall back to the runtime dir.
    # The fallback is announced: silently using two different locks would
    # defeat the whole control.
    if ! mkdir -p -- "$dir" 2>/dev/null || ! : >>"$lock" 2>/dev/null; then
        local fallback="${VELOX_PRODUCTION_LOCK_FALLBACK:-${XDG_RUNTIME_DIR:-${TMPDIR:-/tmp}}/velox-production.lock}"
        printf '[production-lock] WARNING: cannot write %s; using %s\n' "$lock" "$fallback" >&2
        lock="$fallback"
        dir="$(dirname -- "$lock")"
        mkdir -p -- "$dir" 2>/dev/null || {
            printf '[production-lock] ERROR: cannot create %s\n' "$dir" >&2
            return 75
        }
        : >>"$lock" 2>/dev/null || {
            printf '[production-lock] ERROR: cannot open %s\n' "$lock" >&2
            return 75
        }
    fi

    if ! command -v flock >/dev/null 2>&1; then
        # A missing util-linux must not make the service unmanageable, but it
        # must be loud: the caller is now unprotected.
        printf '[production-lock] WARNING: flock not available; %s is NOT serialized\n' "$purpose" >&2
        return 0
    fi

    eval "exec ${VELOX_PRODUCTION_LOCK_FD}>\"\$lock\""
    local fd="$VELOX_PRODUCTION_LOCK_FD"
    local acquired=1
    if [ "$wait" -gt 0 ]; then
        flock -w "$wait" "$fd" || acquired=0
    else
        flock -n "$fd" || acquired=0
    fi
    if [ "$acquired" -ne 1 ]; then
        printf '[production-lock] BUSY: another production operation holds %s (wanted: %s)\n' \
            "$lock" "$purpose" >&2
        return 75
    fi
    VELOX_LOCK_HELD=1
    export VELOX_LOCK_HELD
    printf 'pid=%s started=%s purpose=%s\n' "$$" "$(date -u +%FT%TZ)" "$purpose" >&"$fd" 2>/dev/null || true
    # shellcheck disable=SC2064
    trap 'velox_production_lock_release' EXIT
    printf '[production-lock] acquired %s for %s\n' "$lock" "$purpose" >&2
    return 0
}

velox_production_lock_release() {
    if [ "${VELOX_LOCK_HELD:-0}" != "1" ]; then
        return 0
    fi
    VELOX_LOCK_HELD=0
    local fd="${VELOX_PRODUCTION_LOCK_FD:-9}"
    eval "exec ${fd}>&-" 2>/dev/null || true
    printf '[production-lock] released\n' >&2
}

# velox_production_running_jobs prints the RUNNING count from /ready, or the
# string UNKNOWN. It never invents zero: an unreadable endpoint must refuse a
# restart, not authorize one.
velox_production_running_jobs() {
    local base="${PIPELINEGEN_BASE_URL:-http://127.0.0.1:8000}"
    local body
    body="$(curl -fsS --max-time 5 "$base/ready" 2>/dev/null)" || { printf 'UNKNOWN'; return 0; }
    if command -v jq >/dev/null 2>&1; then
        printf '%s' "$body" | jq -r '(.running_jobs // .jobs.running // "UNKNOWN")' 2>/dev/null || printf 'UNKNOWN'
    else
        printf 'UNKNOWN'
    fi
}
