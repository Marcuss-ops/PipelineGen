#!/usr/bin/env bash
# build-server-from-sha.sh — build bin/pipelinegen from an explicit revision.
#
# Why this exists: `make build-server` correctly refuses a dirty worktree, but
# the only documented way to ship while a feature branch was in progress was to
# hand-create a temporary worktree, build there and copy the binary back. That
# manual dance is what produced the 2026-12-05 overlay-v7 binary: an artifact
# nobody could trace to a reviewed revision. This script performs the same
# operation as a single, auditable step: the release gate is NOT bypassed — the
# build runs in a genuinely clean worktree checked out at the requested SHA.
#
# Usage:
#   scripts/ci/build-server-from-sha.sh <sha-or-ref> [output-path]
#
# Output defaults to <repo>/bin/pipelinegen and is installed atomically.
# Exit codes: 2 bad usage, 1 build/worktree failure.
set -Eeuo pipefail

if [ "$#" -lt 1 ] || [ -z "${1:-}" ]; then
  printf 'usage: %s <sha-or-ref> [output-path]\n' "$0" >&2
  exit 2
fi

rev="$1"
repo="$(git rev-parse --show-toplevel)"
out="${2:-$repo/bin/pipelinegen}"

if ! commit="$(git -C "$repo" rev-parse --verify --quiet "$rev^{commit}")"; then
  printf 'ERROR: %s is not a commit in %s\n' "$rev" "$repo" >&2
  exit 1
fi
short="$(git -C "$repo" rev-parse --short "$commit")"

# A build killed with SIGKILL cannot run the EXIT trap, so its worktree stays
# registered and its directory keeps occupying disk. Prune only this script's
# own prefix, only when older than the retention window (default 24h), and
# never touch a path whose basename does not match — an operator worktree must
# survive regardless of age.
prune_stale_build_worktrees() {
  local retention_hours="${PIPELINEGEN_STALE_BUILD_RETENTION_HOURS:-24}"
  [[ "$retention_hours" =~ ^[0-9]+$ ]] || retention_hours=24
  local cutoff path base mtime
  cutoff=$(( $(date +%s) - retention_hours * 3600 ))
  while IFS= read -r path; do
    [[ -n "$path" ]] || continue
    base="$(basename "$path")"
    [[ "$base" == pipelinegen-build-* ]] || continue
    if [[ ! -d "$path" ]]; then
      git -C "$repo" worktree remove --force "$path" >/dev/null 2>&1 || true
      continue
    fi
    mtime="$(stat -c %Y "$path" 2>/dev/null || stat -f %m "$path" 2>/dev/null || echo 0)"
    [[ "$mtime" =~ ^[0-9]+$ ]] || continue
    if (( mtime < cutoff )); then
      printf 'build-server-from-sha: pruning stale worktree %s\n' "$path" >&2
      git -C "$repo" worktree remove --force "$path" >/dev/null 2>&1 || rm -rf "$path"
    fi
  done < <(git -C "$repo" worktree list --porcelain | awk '/^worktree /{print substr($0,10)}')
  git -C "$repo" worktree prune >/dev/null 2>&1 || true
}
prune_stale_build_worktrees

worktree="$(mktemp -d "${TMPDIR:-/tmp}/pipelinegen-build-${short}-XXXXXX")"
cleanup() {
  git -C "$repo" worktree remove --force "$worktree" >/dev/null 2>&1 || rm -rf "$worktree"
}
trap cleanup EXIT

printf 'build-server-from-sha: checking out %s into %s\n' "$short" "$worktree"
git -C "$repo" worktree add --detach --quiet "$worktree" "$commit"

# `make build-server` still runs the clean-tree gate; that is the point. A
# worktree created this way can only be dirty if the checkout itself is broken.
make -C "$worktree" build-server

mkdir -p "$(dirname "$out")"
tmp="$out.new.$$"
cp "$worktree/bin/pipelinegen" "$tmp"
chmod 0755 "$tmp"
mv -f "$tmp" "$out"
printf 'build-server-from-sha: installed %s from %s\n' "$out" "$short"
