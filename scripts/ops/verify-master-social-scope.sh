#!/usr/bin/env bash
# verify-master-social-scope.sh — prove that the Producer's M2M key can read
# the Master's social catalog (scope social.channels.read).
#
# Why a dedicated probe: the final-job preflight resolves a channel name
# (@Gossipando) against GET /api/v1/social/channels. A key without the scope
# gets 403 m2m_scope_rejected and every payload with publishing_targets answers
# 422 without verifying anything. `ops/jobs/remote/verify-remote.sh` covers
# jobs.submit/media.read; this covers the other half of the same key.
#
# The check is a NEGATIVE CONTROL plus the real call:
#   1. no Authorization header must be rejected (401/403) — proves auth is on;
#   2. the key must answer 200 with a JSON `channels` array.
# A 200 on (1) means the Master has security.enable_m2m=false: the probe fails
# instead of reporting a green on an unauthenticated surface.
#
# Credentials resolve like verify-remote.sh: $VELOX_M2M_ENV, else
# ~/creator-77-master.env, else the ambient environment.
#   VELOX_MASTER_URL=http://host:port
#   VELOX_M2M_SECRET=...            (required)
#   VELOX_CLIENT_ID=creator-77-master-01  (printed, not required)
#   VELOX_SOCIAL_WORKSPACE_ID=5     (default 5)
#   VELOX_SOCIAL_PLATFORM=youtube   (default youtube)
#
# Exit codes: 0 ok · 1 usage · 2 transport/unready · 3 auth or scope rejected
#             · 4 social routes not mounted on the running build
set -euo pipefail

usage() { sed -n '2,30p' "${BASH_SOURCE[0]}"; }

command -v curl >/dev/null 2>&1 || { echo "verify-master-social-scope: FAIL — curl is required" >&2; exit 1; }

creds="${VELOX_M2M_ENV:-$HOME/creator-77-master.env}"
if [[ -f "$creds" ]]; then
  set -a
  # shellcheck disable=SC1090
  . "$creds"
  set +a
fi

TARGET="${VELOX_MASTER_URL:-${MASTER_URL:-}}"
TARGET="${TARGET%/}"
SECRET="${VELOX_M2M_SECRET:-}"
CLIENT_ID="${VELOX_CLIENT_ID:-unknown}"
WORKSPACE="${VELOX_SOCIAL_WORKSPACE_ID:-5}"
PLATFORM="${VELOX_SOCIAL_PLATFORM:-youtube}"

if [[ -z "$TARGET" ]]; then
  echo "verify-master-social-scope: FAIL — no Master URL (set VELOX_MASTER_URL or use $creds)" >&2
  exit 1
fi
if [[ -z "$SECRET" ]]; then
  echo "verify-master-social-scope: FAIL — no M2M secret (VELOX_M2M_SECRET)" >&2
  exit 1
fi

url="$TARGET/api/v1/social/channels?workspace_id=$WORKSPACE&platform=$PLATFORM"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

# probe <label> <auth-header|""> → prints "code<TAB>body-file"
probe() {
  local label="$1" auth="$2"
  local out="$tmp/$label.json"
  local -a args=(-sS -o "$out" -w '%{http_code}' --max-time 15 "$url")
  [[ -n "$auth" ]] && args+=(-H "$auth")
  local code
  if ! code="$(curl "${args[@]}" 2>"$tmp/$label.err")"; then
    printf '000\t%s\n' "$out"
    return 0
  fi
  printf '%s\t%s\n' "$code" "$out"
}

echo "verify-master-social-scope: $TARGET  client_id=$CLIENT_ID  workspace=$WORKSPACE  platform=$PLATFORM"

anon="$(probe anon "")"
anon_code="${anon%%$'\t'*}"; anon_body="${anon#*$'\t'}"
case "$anon_code" in
  401|403) echo "  no-token   → $anon_code rejected (auth enforced)" ;;
  000)     echo "verify-master-social-scope: FAIL — transport error ($(cat "$tmp/anon.err" 2>/dev/null || echo unreachable))" >&2; exit 2 ;;
  404)     echo "verify-master-social-scope: FAIL — GET /api/v1/social/channels is not mounted on this build (404)" >&2; exit 4 ;;
  *)       echo "verify-master-social-scope: FAIL — unauthenticated catalog read answered $anon_code;" \
                "security.enable_m2m is likely off. Do not expose this host." >&2; exit 3 ;;
esac
: "$anon_body"

authed="$(probe authed "Authorization: Bearer $SECRET")"
code="${authed%%$'\t'*}"; body="${authed#*$'\t'}"
case "$code" in
  200)
    if ! grep -q '"channels"' "$body"; then
      echo "verify-master-social-scope: FAIL — 200 without a channels array ($(head -c 200 "$body"))" >&2
      exit 2
    fi
    if command -v jq >/dev/null 2>&1; then
      count="$(jq -r '(.channels // []) | length' "$body" 2>/dev/null || echo '?')"
      echo "  key        → 200 ok — channels=$count"
      jq -r '(.channels // [])[:10][] | "               - \(.name // .channel_name // .id // "?")  status=\(.status // "?")"' "$body" 2>/dev/null || true
    else
      echo "  key        → 200 ok (install jq to list channels)"
    fi
    ;;
  000) echo "verify-master-social-scope: FAIL — transport error ($(cat "$tmp/authed.err" 2>/dev/null || echo unreachable))" >&2; exit 2 ;;
  401) echo "verify-master-social-scope: FAIL — key rejected (401): wrong/revoked VELOX_M2M_SECRET" >&2; exit 3 ;;
  403)
    if grep -q 'm2m_scope_rejected' "$body"; then
      echo "verify-master-social-scope: FAIL — 403 m2m_scope_rejected: the key lacks social.channels.read" >&2
      sed -n '1p' "$body" >&2 || true
    else
      echo "verify-master-social-scope: FAIL — 403 ($(head -c 200 "$body"))" >&2
    fi
    exit 3
    ;;
  404) echo "verify-master-social-scope: FAIL — GET /api/v1/social/channels is not mounted on this build (404); check the path alias /api/v1/velox/* vs /internal/v1/*" >&2; exit 4 ;;
  *)   echo "verify-master-social-scope: FAIL — unexpected HTTP $code ($(head -c 200 "$body"))" >&2; exit 2 ;;
esac

echo "verify-master-social-scope: PASS — social.channels.read is granted"
