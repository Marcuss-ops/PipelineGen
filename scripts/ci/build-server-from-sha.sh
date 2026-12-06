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
