#!/usr/bin/env bash
# verify-with-tmp.sh — run a verification command with Go/linker temporaries on
# a checked, capacious filesystem (ticket 21).
#
# The worker's L2 cache lives on /tmp (tmpfs, 8 GiB on this host). When that
# fills, `go build` fails with `mapping output file failed: no space left on
# device` mid-gate. This wrapper checks bytes and inodes BEFORE invoking the
# command, creates one private temporary directory under the configured root,
# points TMPDIR + GOTMPDIR at it, and reports the filesystem and numbers when
# the space is insufficient.
#
# Environment:
#   VELOX_VERIFY_TMP_ROOT        filesystem root (default: /var/tmp)
#   VELOX_VERIFY_MIN_FREE_BYTES  required free bytes (default: 4294967296 = 4 GiB)
#   VELOX_VERIFY_MIN_FREE_INODES required free inodes (default: 16384; 0 disables)
set -euo pipefail

root="${VELOX_VERIFY_TMP_ROOT:-/var/tmp}"
min_bytes="${VELOX_VERIFY_MIN_FREE_BYTES:-4294967296}"
min_inodes="${VELOX_VERIFY_MIN_FREE_INODES:-16384}"

if [ "${#}" -eq 0 ]; then
    echo "usage: verify-with-tmp.sh COMMAND [ARGS...]" >&2
    exit 2
fi
case "$min_bytes" in
'' | *[!0-9]*)
    echo "❌ verify-with-tmp: VELOX_VERIFY_MIN_FREE_BYTES must be a non-negative integer (got '$min_bytes')" >&2
    exit 2
    ;;
esac

if [ ! -d "$root" ]; then
    echo "❌ verify-with-tmp: temporary root '$root' does not exist" >&2
    exit 2
fi

fs_info="$(df -Pk "$root" | awk 'NR==2 {print $1, $2, $3, $4, $5, $6}')"
if [ -z "$fs_info" ]; then
    echo "❌ verify-with-tmp: cannot read filesystem statistics for '$root'" >&2
    exit 2
fi
read -r fs_dev _fs_blocks _fs_used avail_kb _fs_pct mount <<< "$fs_info"
fs_dev="${fs_dev:-unknown}"
avail_kb="${avail_kb:-0}"
mount="${mount:-$root}"
avail_bytes=$((avail_kb * 1024))

avail_inodes="$(df -Pi "$root" | awk 'NR==2 {print $4}')"
case "$avail_inodes" in
'' | *[!0-9]*) avail_inodes=0 ;;
esac

echo "verify-with-tmp: path=$root filesystem=$fs_dev mount=$mount available_bytes=$avail_bytes required_bytes=$min_bytes available_inodes=$avail_inodes required_inodes=$min_inodes"

if [ "$avail_bytes" -lt "$min_bytes" ]; then
    echo "❌ verify-with-tmp: insufficient space on filesystem $fs_dev mounted at $mount for $root: available ${avail_bytes} bytes, required ${min_bytes} bytes" >&2
    exit 3
fi
if [ "${min_inodes}" -gt 0 ] && [ "$avail_inodes" -gt 0 ] && [ "$avail_inodes" -lt "$min_inodes" ]; then
    echo "❌ verify-with-tmp: insufficient inodes on filesystem $fs_dev mounted at $mount for $root: available ${avail_inodes}, required ${min_inodes}" >&2
    exit 3
fi

verify_tmp="$(mktemp -d "$root/velox-verify.XXXXXX")"
export TMPDIR="$verify_tmp"
export GOTMPDIR="$verify_tmp"
echo "verify-with-tmp: TMPDIR=$TMPDIR GOTMPDIR=$GOTMPDIR"

status=0
"$@" || status=$?
if [ "$status" -eq 0 ]; then
    rmdir "$verify_tmp" 2>/dev/null || rm -rf "$verify_tmp"
else
    echo "verify-with-tmp: command failed (exit $status); temp directory kept: $verify_tmp" >&2
fi
exit "$status"
