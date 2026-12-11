#!/usr/bin/env bash
# Shell test for scripts/lib/production-lock.sh.
#
# Proves the contract the agents kept violating:
#   1. a second production operation exits 75 while the first holds the lock;
#   2. the lock is released when the holder exits (no stale lock);
#   3. a dead holder does not block the next operation.
set -Eeuo pipefail

ROOT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.." && pwd)"
LOCK="$(mktemp -u "${TMPDIR:-/tmp}/velox-lock-test.XXXXXX")"
export VELOX_PRODUCTION_LOCK="$LOCK"
export VELOX_PRODUCTION_LOCK_FALLBACK="$LOCK"

cleanup() { rm -f "$LOCK"; }
trap cleanup EXIT

holder_log="$(mktemp)"
second_log="$(mktemp)"
trap 'cleanup; rm -f "$holder_log" "$second_log"' EXIT

# 1. Hold the lock for a moment.
bash -c '
  source "$1/scripts/lib/production-lock.sh"
  velox_production_lock_acquire "test holder" || exit $?
  echo held >"'$holder_log'"
  sleep 2
' _ "$ROOT_DIR" &
holder_pid=$!
for _ in $(seq 1 50); do
  [ -s "$holder_log" ] && break
  sleep 0.1
done
[ -s "$holder_log" ] || { echo "FAIL: holder never acquired the lock" >&2; exit 1; }

# 2. A second acquisition must fail with 75.
set +e
bash -c '
  source "$1/scripts/lib/production-lock.sh"
  velox_production_lock_acquire "test contender"
' _ "$ROOT_DIR" >"$second_log" 2>&1
status=$?
set -e
if [ "$status" -ne 75 ]; then
  echo "FAIL: contender exited $status, want 75" >&2
  cat "$second_log" >&2
  exit 1
fi

wait "$holder_pid"

# 3. After the holder exits, the lock is free.
set +e
bash -c '
  source "$1/scripts/lib/production-lock.sh"
  velox_production_lock_acquire "test after release"
' _ "$ROOT_DIR" >/dev/null 2>&1
status=$?
set -e
if [ "$status" -ne 0 ]; then
  echo "FAIL: lock was not released by the holder exit (status $status)" >&2
  exit 1
fi

# 4. Re-entrancy: a child that sources the lib while the parent holds the lock
#    (deploy -> pipelinegenctl restart) must inherit the marker and proceed.
#    Without this, the child re-opens the lock file and refuses its own parent.
child_script="$(mktemp)"
cat >"$child_script" <<'CHILD'
#!/usr/bin/env bash
set -Eeuo pipefail
source "$1/scripts/lib/production-lock.sh"
velox_production_lock_acquire "test child"
CHILD
reentry_log="$(mktemp)"
set +e
bash -c '
  source "$1/scripts/lib/production-lock.sh"
  velox_production_lock_acquire "test parent" || exit $?
  bash "$2" "$1"
' _ "$ROOT_DIR" "$child_script" >"$reentry_log" 2>&1
status=$?
set -e
rm -f "$child_script" "$reentry_log"
if [ "$status" -ne 0 ]; then
  echo "FAIL: re-entrant child exited $status, want 0" >&2
  exit 1
fi

echo "PASS: production lock serializes operations and releases on exit"
