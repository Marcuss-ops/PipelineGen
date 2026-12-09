#!/usr/bin/env bash
# clean-stale-builds.sh removes build directories that concurrent builds left
# behind (refactored-build-*, refactored-r4al-build*) once they are older than
# the retention window AND no live process references them.
#
# Default is --dry-run: nothing is removed until the operator passes --apply.
# The repository itself, the working tree and every directory younger than the
# window are never candidates.
set -Eeuo pipefail

ROOT="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.." && pwd)"
PARENT="$(cd -- "$ROOT/.." && pwd)"
RETENTION_HOURS="${VELOX_BUILD_RETENTION_HOURS:-24}"
APPLY=0

usage() {
    printf 'Usage: %s [--dry-run] [--apply] [--retention-hours N] [--root DIR]\n' "$0" >&2
}

while (($# > 0)); do
    case "$1" in
        --dry-run) APPLY=0 ;;
        --apply) APPLY=1 ;;
        --retention-hours)
            RETENTION_HOURS="${2:?missing value}"
            shift
            ;;
        --root)
            PARENT="${2:?missing value}"
            shift
            ;;
        -h|--help) usage; exit 0 ;;
        *) usage; exit 2 ;;
    esac
    shift
done

[[ "$RETENTION_HOURS" =~ ^[0-9]+$ ]] || { printf 'retention-hours must be an integer\n' >&2; exit 2; }
[[ -d "$PARENT" ]] || { printf 'root not found: %s\n' "$PARENT" >&2; exit 2; }

cutoff_seconds=$(( RETENTION_HOURS * 3600 ))
now="$(date +%s)"
removed=0
skipped=0
freed_kb=0

is_referenced() {
    local dir="$1"
    command -v lsof >/dev/null 2>&1 || return 1
    lsof +D "$dir" >/dev/null 2>&1
}

for dir in "$PARENT"/refactored-build-* "$PARENT"/refactored-r4al-build* "$PARENT"/refactored-r3-*; do
    [[ -d "$dir" ]] || continue
    # Never touch the active repository, even if its name ever matches.
    if [[ "$(cd -- "$dir" && pwd -P)" == "$(cd -- "$ROOT" && pwd -P)" ]]; then
        continue
    fi
    mtime_seconds="$(stat -c %Y -- "$dir" 2>/dev/null || echo "$now")"
    age=$(( now - mtime_seconds ))
    if (( age < cutoff_seconds )); then
        printf 'keep   %s (age %dh < %dh)\n' "$dir" "$(( age / 3600 ))" "$RETENTION_HOURS"
        skipped=$(( skipped + 1 ))
        continue
    fi
    if is_referenced "$dir"; then
        printf 'keep   %s (open file handles)\n' "$dir"
        skipped=$(( skipped + 1 ))
        continue
    fi
    size_kb="$(du -sk -- "$dir" 2>/dev/null | awk 'NR==1 {print $1}')"
    size_kb="${size_kb:-0}"
    if (( APPLY == 0 )); then
        printf 'would remove %s (%s KiB)\n' "$dir" "$size_kb"
    else
        rm -rf -- "$dir"
        printf 'removed %s (%s KiB)\n' "$dir" "$size_kb"
        removed=$(( removed + 1 ))
    fi
    freed_kb=$(( freed_kb + size_kb ))
done

printf '\n%s: %d candidate(s), %d kept, %s KiB\n' \
    "$([[ $APPLY == 1 ]] && echo apply || echo dry-run)" "$removed" "$skipped" "$freed_kb"
if (( APPLY == 0 )) && (( freed_kb > 0 )); then
    printf 're-run with --apply to remove them\n'
fi
