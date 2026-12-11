#!/usr/bin/env bash
# Run a build inside velox-build.slice so it cannot starve the production
# services on the same host.
#
# Usage:
#   scripts/build-isolated.sh make -C Chronon3d build
#   scripts/build-isolated.sh cargo build --release
#   sudo scripts/build-isolated.sh cargo build --release   # enter the slice
#
# The slice must be installed (ops/systemd/README.md). Without it, or without
# the privilege to enter it, the command still runs under `nice -n 19`: the
# build is never silently skipped, only deprioritized.
#
# Entering a system slice needs root, so the privileged invocation is via sudo;
# the build itself then runs as the invoking user (SUDO_UID/SUDO_GID), never as
# root. Artifacts keep their owner and target/ stays writable by later builds.
set -euo pipefail

if [ "$#" -eq 0 ]; then
    echo "usage: $0 <command> [args...]" >&2
    exit 2
fi

SLICE="${VELOX_BUILD_SLICE:-velox-build.slice}"
CMD=("$@")

# A build must not race a deploy or a restart on the same host (ticket
# belen-stefano-postmortem/09). The lock is inherited by the systemd scope and
# released when the build exits; the trap covers the nice fallback path.
# shellcheck source=lib/production-lock.sh
source "$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)/lib/production-lock.sh"
velox_production_lock_acquire "isolated build: ${CMD[0]}" || exit $?

fallback() {
    echo "build-isolated: ${1}; running with nice -n 19" >&2
    exec nice -n 19 "${CMD[@]}"
}

if ! command -v systemd-run >/dev/null 2>&1; then
    fallback "systemd-run not found"
fi

if ! systemctl cat "$SLICE" >/dev/null 2>&1; then
    fallback "$SLICE is not installed (see ops/systemd/README.md)"
fi

# Probe the slice with a no-op before running the real command. A permission
# failure must not be confused with a failing build.
if ! systemd-run --quiet --scope --slice="$SLICE" -- true 2>/dev/null; then
    fallback "cannot enter $SLICE (needs root)"
fi

# Entering the slice needs root, but the BUILD must not run as root: a root
# build leaves root-owned artifacts in a user-owned target/ directory (and
# writes the toolchain cache under /root), which breaks every later build with
# `could not write output ... Permission denied`. When invoked through sudo,
# drop back to the invoking user and give it that user's HOME and PATH so the
# toolchain it already has is the one that runs.
SLICE_ARGS=(--slice="$SLICE" --nice=19)
if [ "$(id -u)" -eq 0 ] && [ -n "${SUDO_UID:-}" ] && [ -n "${SUDO_GID:-}" ]; then
    user_home="$(getent passwd "$SUDO_UID" | cut -d: -f6)"
    user_path="$(runuser -u "${SUDO_USER:-$SUDO_UID}" -- bash -lc 'printf %s "$PATH"' 2>/dev/null || true)"
    [ -n "$user_path" ] || user_path="/usr/local/bin:/usr/bin:/bin"
    # sudo resets PATH and a login shell may still not source the toolchain
    # bootstrap (~/.cargo/env, ~/.local/bin shims, GOBIN). Prepend the per-user
    # tool directories that actually exist so the build finds its compiler.
    for tool_dir in "$user_home/.cargo/bin" "$user_home/.local/bin" "$user_home/go/bin"; do
        [ -d "$tool_dir" ] && user_path="$tool_dir:$user_path"
    done
    SLICE_ARGS+=(
        --uid="$SUDO_UID"
        --gid="$SUDO_GID"
        --setenv="HOME=$user_home"
        --setenv="PATH=$user_path"
    )
fi

# systemd resolves the executable with the MANAGER's PATH, before --setenv
# applies, so a toolchain that lives only in the invoking user's PATH
# (~/.cargo/bin/cargo, nvm, a virtualenv) must be resolved inside the scope by
# a shell. `exec` keeps the wrapper out of the process tree.
exec systemd-run --quiet --scope "${SLICE_ARGS[@]}" -- bash -c 'exec "$@"' _ "${CMD[@]}"
