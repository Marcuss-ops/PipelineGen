#!/usr/bin/env bash
# Fail a deploy when the binaries on disk cannot apply a WITHIN-journaled field.
#
# Why this exists (ticket rossella-izzo-clips-20261212/04): the Go server sent the
# mediaexec.v2 `copyright` block, the old Rust worker parsed the JSON with serde,
# silently ignored the key it did not know, and published an untreated clip with
# the job SUCCEEDED. Nothing failed. The only cheap, deterministic proof that a
# worker understands the field is that the symbol reached its binary, so this
# check is the release gate: it refuses to call a deploy healthy when either
# binary on disk is older than the contract it must enforce.
#
# It also catches the second half of that failure: a new file on disk while the
# long-lived worker processes still run the old inode (`systemctl restart` reuses
# nothing, but a manually started server does not respawn its workers).
#
# Usage: scripts/check-media-deploy.sh [--go <path>] [--rust <path>] [--pid <pid>]
# Exit:  0 all checks pass, 1 something would silently drop the treatment.
set -u

ROOT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
GO_BIN="$ROOT_DIR/bin/pipelinegen"
RUST_BIN="$ROOT_DIR/bin/pipelinegen-muscles"
PID=""

while [ "$#" -gt 0 ]; do
  case "$1" in
    --go) GO_BIN="$2"; shift 2 ;;
    --rust) RUST_BIN="$2"; shift 2 ;;
    --pid) PID="$2"; shift 2 ;;
    *) echo "unknown argument: $1" >&2; exit 2 ;;
  esac
done

status=0
fail() {
  echo "FAIL $1" >&2
  status=1
}

# The marker is the JSON key the executor must know. `zoom_percent` is used
# because it appears in the Go wire struct and in the Rust deserializer only.
marker_hits() {
  local binary="$1"
  if [ ! -f "$binary" ]; then
    echo "missing"
    return
  fi
  strings -- "$binary" 2>/dev/null | grep -c "zoom_percent"
}

go_hits="$(marker_hits "$GO_BIN")"
rust_hits="$(marker_hits "$RUST_BIN")"

case "$go_hits" in
  missing) fail "no Go server binary at $GO_BIN" ;;
  0) fail "$GO_BIN has no copyright field: it would send no treatment" ;;
  *) echo "ok   go   $GO_BIN copyright symbols=$go_hits" ;;
esac

case "$rust_hits" in
  missing) fail "no Rust worker binary at $RUST_BIN" ;;
  0) fail "$RUST_BIN has no copyright field: it would ignore the treatment and still report success" ;;
  *) echo "ok   rust $RUST_BIN copyright symbols=$rust_hits" ;;
esac

if [ -n "$PID" ]; then
  if [ ! -e "/proc/$PID/exe" ]; then
    fail "pid $PID is not running"
  else
    running="$(readlink "/proc/$PID/exe" | sed 's/ (deleted)$//')"
    if [ "$(stat -Lc %i "/proc/$PID/exe" 2>/dev/null)" != "$(stat -Lc %i "$running" 2>/dev/null)" ]; then
      fail "pid $PID runs $running, but the file on disk is a different inode: restart the service, the old code is still loaded"
    else
      echo "ok   pid  $PID runs the binary on disk ($running)"
    fi
  fi
fi

if [ "$status" -ne 0 ]; then
  echo "" >&2
  echo "Do not restart on this build: build the Rust worker from BrainRust first" >&2
  echo "  cd ../BrainRust && cargo build --release -p pipelinegen-muscles" >&2
  echo "  cp target/release/pipelinegen-muscles ../refactored/bin/pipelinegen-muscles" >&2
  exit 1
fi

echo "ok   mediaexec.v2 copyright treatment is deployable"
