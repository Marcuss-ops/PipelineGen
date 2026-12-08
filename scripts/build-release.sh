#!/usr/bin/env bash
# Build an immutable release from a clean, pushed commit.
#
# The live service used to execute bin/pipelinegen from a dirty working tree:
# "which code is running?" had no answer, and any checkout could erase the
# fixes. This script refuses a dirty tree or a commit that is not exactly
# origin/main, builds server and admin from the same revision, and installs
# them under <releases>/<sha>/ without touching the running symlink.
#
# Usage: scripts/build-release.sh [--dry-run]
# Env:   PIPELINEGEN_RELEASES_ROOT (default /opt/pipelinegen/releases)
#        PIPELINEGEN_BUILD_CMD (default "make build-server")
set -Eeuo pipefail

ROOT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
RELEASES_ROOT="${PIPELINEGEN_RELEASES_ROOT:-/opt/pipelinegen/releases}"
BUILD_CMD="${PIPELINEGEN_BUILD_CMD:-make build-server}"
DRY_RUN=0
for arg in "$@"; do
  case "$arg" in
    --dry-run) DRY_RUN=1 ;;
    -h|--help) sed -n '2,18p' "${BASH_SOURCE[0]}"; exit 0 ;;
    *) printf '[release-build] unknown argument: %s\n' "$arg" >&2; exit 2 ;;
  esac
done

log() { printf '[release-build] %s\n' "$*"; }
die() { printf '[release-build] ERROR: %s\n' "$*" >&2; exit 1; }

cd "$ROOT_DIR"
command -v git >/dev/null 2>&1 || die "git is required"
status="$(git status --porcelain)"
[ -z "$status" ] || die "worktree is dirty; a release must be attributable to a commit:
$status"

SHA="$(git rev-parse HEAD)"
ORIGIN="$(git rev-parse origin/main 2>/dev/null)" || die "origin/main is not available (fetch it first)"
[ "$SHA" = "$ORIGIN" ] || die "HEAD ($SHA) is not origin/main ($ORIGIN); push the commit before building a release"

RELEASE_DIR="$RELEASES_ROOT/$SHA"
log "revision: $SHA"
log "release dir: $RELEASE_DIR"
if [ "$DRY_RUN" = "1" ]; then
  log "DRY RUN — would run: $BUILD_CMD"
  log "DRY RUN — would build bin/admin from the same revision"
  log "DRY RUN — would install pipelinegen, admin and VERSION into $RELEASE_DIR"
  exit 0
fi

[ -w "$RELEASES_ROOT" ] || [ -w "$(dirname "$RELEASES_ROOT")" ] || die "cannot write $RELEASES_ROOT (run as the deploy user or set PIPELINEGEN_RELEASES_ROOT)"
log "build: $BUILD_CMD"
# shellcheck disable=SC2086
$BUILD_CMD
log "build: go build ./cmd/admin"
go build -trimpath -o bin/admin ./cmd/admin
[ -x bin/pipelinegen ] || die "build did not produce bin/pipelinegen"
[ -x bin/admin ] || die "build did not produce bin/admin"

mkdir -p "$RELEASE_DIR"
install -m 0755 bin/pipelinegen "$RELEASE_DIR/pipelinegen"
install -m 0755 bin/admin "$RELEASE_DIR/admin"
{
  printf 'sha=%s\n' "$SHA"
  printf 'built_at=%s\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)"
  printf 'ffmpeg=%s\n' "$(/usr/local/bin/ffmpeg -version 2>/dev/null | head -n1 || true)"
  printf 'ffprobe=%s\n' "$(/usr/local/bin/ffprobe -version 2>/dev/null | head -n1 || true)"
} > "$RELEASE_DIR/VERSION"
chmod 0644 "$RELEASE_DIR/VERSION"
cmp -s bin/pipelinegen "$RELEASE_DIR/pipelinegen" || die "installed pipelinegen differs from the built binary"
cmp -s bin/admin "$RELEASE_DIR/admin" || die "installed admin differs from the built binary"
log "release ready: $RELEASE_DIR"
log "next: scripts/deploy/deploy-release.sh $SHA --drain"
