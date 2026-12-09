#!/usr/bin/env bash
# Refresh the canonical YouTube cookie jar from a logged-in browser, validate
# that it carries a real session (not just anonymous consent cookies), and
# install it atomically with a timestamped backup.
#
# Ticket 18: the old jar had no SID/LOGIN_INFO, so yt-dlp hit
# "Sign in to confirm you're not a bot" and the failure surfaced as a generic
# job error. This script makes the refresh reproducible and fails before
# replacing a working jar with an anonymous one.
#
# Usage:
#   scripts/refresh-youtube-cookies.sh --source-jar /tmp/export.txt
#   scripts/refresh-youtube-cookies.sh --browser "chrome:Profile 2"
#
# Environment:
#   YOUTUBE_COOKIES_DEST   destination (default /etc/pipelinegen/secrets/youtube.cookies.txt)
#   YOUTUBE_COOKIE_BROWSER browser spec (default chrome:Profile 2)
#
# The destination directory is usually root-owned; run the install step with
# sudo. The script itself never invokes sudo and never prints cookie values.
set -euo pipefail

DEST="${YOUTUBE_COOKIES_DEST:-/etc/pipelinegen/secrets/youtube.cookies.txt}"
BROWSER="${YOUTUBE_COOKIE_BROWSER:-chrome:Profile 2}"
SOURCE_JAR=""

usage() {
  sed -n '2,20p' "$0" | sed 's/^# \{0,1\}//'
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --source-jar) SOURCE_JAR="${2:-}"; shift 2 ;;
    --browser) BROWSER="${2:-}"; shift 2 ;;
    --dest) DEST="${2:-}"; shift 2 ;;
    -h|--help) usage; exit 0 ;;
    *) echo "refresh-youtube-cookies: unknown argument: $1" >&2; exit 64 ;;
  esac
done

TMP="$(mktemp "${TMPDIR:-/tmp}/youtube-cookies.XXXXXX.txt")"
trap 'rm -f "$TMP"' EXIT

if [[ -n "$SOURCE_JAR" ]]; then
  [[ -r "$SOURCE_JAR" ]] || { echo "refresh-youtube-cookies: cannot read $SOURCE_JAR" >&2; exit 66; }
  cp -- "$SOURCE_JAR" "$TMP"
else
  command -v yt-dlp >/dev/null 2>&1 || { echo "refresh-youtube-cookies: yt-dlp not found" >&2; exit 69; }
  # A real (authenticated or anonymous) request makes yt-dlp write the jar
  # after importing the browser cookies. Best-effort: the validation below is
  # the authority on whether the export is usable.
  yt-dlp --ignore-config --cookies-from-browser "$BROWSER" \
    --cookies "$TMP" --simulate --skip-download --no-warnings \
    "https://www.youtube.com/watch?v=BaW_jenozKc" >/dev/null 2>&1 || true
fi

if [[ ! -s "$TMP" ]]; then
  echo "refresh-youtube-cookies: empty cookie export (is the browser profile logged in?)" >&2
  exit 2
fi

# Netscape jar columns: domain, flag, path, secure, expiry, name, value.
names="$(awk -F '\t' '!/^#/ && $1 ~ /(^|\.)youtube\.com$/ {print $6}' "$TMP" | sort -u)"
for required in SID LOGIN_INFO; do
  if ! grep -qx "$required" <<<"$names"; then
    echo "refresh-youtube-cookies: export is missing $required; refusing to install an anonymous jar" >&2
    echo "refresh-youtube-cookies: found $(wc -l <<<"$names") cookie names on youtube.com" >&2
    exit 3
  fi
done

if [[ -e "$DEST" ]]; then
  backup="${DEST}.bak-$(date +%Y%m%d%H%M%S)"
  cp -p -- "$DEST" "$backup"
  echo "refresh-youtube-cookies: backup $backup"
fi
install -m 0600 -- "$TMP" "$DEST"
echo "refresh-youtube-cookies: installed verified jar at $DEST ($(wc -l <<<"$names") youtube cookie names)"
