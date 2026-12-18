#!/usr/bin/env bash
# test-verify-with-tmp.sh — self-test for scripts/ci/verify-with-tmp.sh.
# Exercises the ordinary-path success and the insufficient-space fixture that
# must fail BEFORE running the command and name the saturated filesystem.
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
wrapper="$root/scripts/ci/verify-with-tmp.sh"

tmp_root="$(mktemp -d /var/tmp/verify-with-tmp-selftest.XXXXXX)"
trap 'rm -rf "$tmp_root"' EXIT

# 1. Success: TMPDIR/GOTMPDIR point to a private directory under the root.
marker="$tmp_root/marker"
VELOX_VERIFY_TMP_ROOT="$tmp_root" VELOX_VERIFY_MIN_FREE_BYTES=0 \
    bash "$wrapper" bash -c "printf '%s|%s' \"\$TMPDIR\" \"\$GOTMPDIR\" > '$marker'"
IFS='|' read -r got_tmp got_gotmp < "$marker" || true
case "$got_tmp" in
"$tmp_root"/velox-verify.*) ;;
*)
    echo "unexpected TMPDIR: $got_tmp" >&2
    exit 1
    ;;
esac
if [ "$got_tmp" != "$got_gotmp" ]; then
    echo "GOTMPDIR ($got_gotmp) must equal TMPDIR ($got_tmp)" >&2
    exit 1
fi
if [ -d "$got_tmp" ]; then
    echo "successful run did not clean its temp directory: $got_tmp" >&2
    exit 1
fi

# 2. Insufficient-space fixture: fails before running the command and names
#    the filesystem/root/required/available numbers.
never="$tmp_root/never-runs"
set +e
output="$(VELOX_VERIFY_TMP_ROOT="$tmp_root" VELOX_VERIFY_MIN_FREE_BYTES=999999999999999999 \
    bash "$wrapper" bash -c "touch '$never'" 2>&1)"
status=$?
set -e
if [ "$status" -eq 0 ]; then
    echo "insufficient-space fixture unexpectedly succeeded" >&2
    exit 1
fi
if [ -e "$never" ]; then
    echo "command ran despite insufficient space" >&2
    exit 1
fi
for want in "insufficient space" "filesystem" "$tmp_root" "available" "required"; do
    if ! printf '%s' "$output" | grep -q "$want"; then
        echo "failure diagnostic missing '$want': $output" >&2
        exit 1
    fi
done
echo "✅ verify-with-tmp self-test passed"
