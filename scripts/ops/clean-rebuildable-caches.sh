#!/usr/bin/env bash
# clean-rebuildable-caches.sh — reclaim disk space from rebuildable data only.
#
# Ticket 11: the release host filled `/` to 99% because the Go build cache,
# stale scratch directories and prunable Git worktrees accumulate. This script
# is safe to run before scripts/build-release.sh or
# scripts/deploy/deploy-release.sh:
#   - it only removes REBUILDABLE data: the Go build cache (above a size
#     threshold), prunable Git worktrees, and Velox scratch directories older
#     than the retention window;
#   - it NEVER touches the CAS/object store, production databases, logs,
#     media artifacts, Docker volumes or any tracked file.
#
# Usage:
#   scripts/ops/clean-rebuildable-caches.sh [--dry-run]
#
# Exit codes:
#   0 — cleanup (or dry-run) finished.
#   1 — free space is still below the requested minimum (see MIN_FREE_PCT /
#       MIN_FREE_GB), so the caller must not start a build or deploy.

set -euo pipefail

DRY_RUN=0
if [ "${1:-}" = "--dry-run" ]; then
    DRY_RUN=1
fi

GO_CACHE_THRESHOLD_BYTES=$((2 * 1024 * 1024 * 1024)) # 2 GiB
SCRATCH_RETENTION_DAYS=${SCRATCH_RETENTION_DAYS:-1}
MIN_FREE_PCT=${MIN_FREE_PCT:-10}
MIN_FREE_GB=${MIN_FREE_GB:-10}

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$root"

log() { printf '%s\n' "$*"; }

run_or_print() {
    if [ "$DRY_RUN" = "1" ]; then
        log "[dry-run] would run: $*"
    else
        "$@"
    fi
}

# 1. Go build cache (always rebuildable, no user data).
if command -v go >/dev/null 2>&1; then
    go_cache="$(go env GOCACHE 2>/dev/null || true)"
    if [ -n "$go_cache" ] && [ -d "$go_cache" ]; then
        cache_bytes="$(du -sb "$go_cache" 2>/dev/null | awk '{print $1}')"
        cache_bytes="${cache_bytes:-0}"
        if [ "$cache_bytes" -gt "$GO_CACHE_THRESHOLD_BYTES" ]; then
            log "Go build cache at $go_cache is $((cache_bytes / 1024 / 1024)) MiB (> $((GO_CACHE_THRESHOLD_BYTES / 1024 / 1024)) MiB): cleaning"
            if [ "$DRY_RUN" = "1" ]; then
                log "[dry-run] would run: go clean -cache"
            else
                go clean -cache
            fi
        else
            log "Go build cache at $go_cache is $((cache_bytes / 1024 / 1024)) MiB: below threshold, kept"
        fi
    fi
fi

# 2. Prunable Git worktrees (administrative metadata whose directory is gone).
if git -C "$root" rev-parse --is-inside-work-tree >/dev/null 2>&1; then
    run_or_print git -C "$root" worktree prune
fi

# 3. Velox scratch directories older than the retention window. Only the
#    explicit scratch roots are considered; data/, CAS, logs and databases are
#    deliberately never listed here.
for scratch_root in "$root/tmp" "$root/scratch"; do
    [ -d "$scratch_root" ] || continue
    if [ "$DRY_RUN" = "1" ]; then
        find "$scratch_root" -mindepth 1 -maxdepth 1 -type d -mtime "+$SCRATCH_RETENTION_DAYS" -print \
            | while IFS= read -r dir; do log "[dry-run] would remove scratch dir: $dir"; done
    else
        find "$scratch_root" -mindepth 1 -maxdepth 1 -type d -mtime "+$SCRATCH_RETENTION_DAYS" -print \
            | while IFS= read -r dir; do
                log "removing stale scratch dir: $dir"
                rm -rf -- "$dir"
            done
    fi
done

# 4. Report the resulting free space against the safety threshold.
free_kb="$(df -Pk / | awk 'NR==2 {print $4}')"
free_gb=$((free_kb / 1024 / 1024))
total_kb="$(df -Pk / | awk 'NR==2 {print $2}')"
free_pct=$((free_kb * 100 / total_kb))
log "free space on /: ${free_gb} GiB (${free_pct}%), thresholds: ${MIN_FREE_GB} GiB / ${MIN_FREE_PCT}%"
if [ "$free_gb" -lt "$MIN_FREE_GB" ] || [ "$free_pct" -lt "$MIN_FREE_PCT" ]; then
    log "❌ free space still below the safety threshold: run cleanup or free space before build/deploy"
    exit 1
fi
log "✅ rebuildable caches cleaned; enough free space to build or deploy"
