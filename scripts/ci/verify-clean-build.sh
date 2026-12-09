#!/usr/bin/env bash
# verify-clean-build.sh — build the tree that a fresh clone would receive.
#
# `git worktree` is not enough: it carries untracked files from the checkout,
# which is exactly how an ignored-but-embedded fixture stayed invisible while
# every clean clone failed with `pattern testdata/progressive.mp4: no matching
# files found` (2026-12-09). `git archive HEAD` contains only tracked files, so
# it is the authoritative "clean clone" boundary.
set -Eeuo pipefail

root="$(git rev-parse --show-toplevel)"
# VERIFY_CLEAN_BUILD_REF lets the gate run against the staged tree before a
# commit (git write-tree), which is how the fixture fix was certified while the
# working tree also carried unrelated changes.
ref="${VERIFY_CLEAN_BUILD_REF:-HEAD}"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

git -C "$root" archive --format=tar "$ref" | tar -x -C "$tmp"

# Every //go:embed target must be tracked, otherwise the same failure returns
# through a different file. The check runs on the archive (HEAD), so it names
# the missing path instead of failing later inside `go build`.
check_embedded_files() {
  local file directive pattern dir match
  while IFS=: read -r file _ directive; do
    [ -f "$tmp/$file" ] || continue
    dir="$(dirname "$file")"
    pattern="${directive#*//go:embed }"
    pattern="${pattern%% *}"
    [ -n "$pattern" ] || continue
    # Go embed patterns are shell globs relative to the source file.
    while IFS= read -r match; do
      [ -n "$match" ] || continue
      if ! git -C "$root" ls-files --error-unmatch "$dir/$match" >/dev/null 2>&1; then
        printf 'verify-clean-build: %s embeds untracked file %s/%s\n' "$file" "$dir" "$match" >&2
        return 1
      fi
    done < <(cd "$tmp/$dir" 2>/dev/null && compgen -G "$pattern" || true)
  done < <(grep -rn --include='*.go' -E '^[[:space:]]*//go:embed ' "$tmp" 2>/dev/null | sed "s#^$tmp/##")
}

check_embedded_files

cd "$tmp"
if [ -f go.mod ]; then
  go build ./...
fi
if [ -f refactored/go.mod ]; then
  (cd refactored && go build ./...)
fi

echo "verify-clean-build: OK (tracked archive builds)"
