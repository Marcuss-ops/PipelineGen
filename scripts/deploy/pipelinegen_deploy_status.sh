#!/usr/bin/env bash
# scripts/deploy/pipelinegen_deploy_status.sh — the single command that answers
# "is the running pipelinegen the binary on disk, and is it healthy?".
#
# Before this existed the answer was assembled by hand from `systemctl status`,
# a sha1sum of the file, and `strings /proc/<pid>/exe | grep failure_code` —
# which is precisely how a stale binary was mistaken for a deployed one.
#
# It prints, in one block, the checkout/runtime commits, server binary
# identity, and BrainRust manifest/checkout identity alongside health.
#
# Usage:
#   scripts/deploy/pipelinegen_deploy_status.sh
#   scripts/deploy/pipelinegen_deploy_status.sh --json
#
# Exit codes: 0 when MATCH and /health is OK, 1 otherwise, 2 usage.
set -Eeuo pipefail

SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
ROOT_DIR="$(cd -- "$SCRIPT_DIR/../.." && pwd)"

SERVICE="${DEPLOY_SERVICE:-pipelinegen.service}"
BASE_URL="${VELOX_BASE_URL:-http://127.0.0.1:8000}"
BIN_PATH="${DEPLOY_BIN_PATH:-$ROOT_DIR/bin/pipelinegen}"

SYSTEMCTL_BIN="${DEPLOY_SYSTEMCTL_BIN:-systemctl}"
CURL_BIN="${DEPLOY_CURL_BIN:-curl}"
SHA256_BIN="${DEPLOY_SHA256_BIN:-sha256sum}"
PS_BIN="${DEPLOY_PS_BIN:-ps}"
PROC_ROOT="${DEPLOY_PROC_ROOT:-/proc}"

JSON=0
for arg in "$@"; do
  case "$arg" in
    --json) JSON=1 ;;
    -h|--help) sed -n '2,30p' "${BASH_SOURCE[0]}"; exit 0 ;;
    *) printf 'unknown argument: %s\n' "$arg" >&2; exit 2 ;;
  esac
done

sha256_of() { "$SHA256_BIN" "$1" 2>/dev/null | cut -d' ' -f1; }

DISK_SHA=""
DISK_MTIME=""
CHECKOUT_COMMIT=""
if command -v git >/dev/null 2>&1; then
  CHECKOUT_COMMIT="$(git -C "$ROOT_DIR" rev-parse --short=12 HEAD 2>/dev/null || true)"
fi
if [ -f "$BIN_PATH" ]; then
  DISK_SHA="$(sha256_of "$BIN_PATH")"
  if command -v stat >/dev/null 2>&1; then
    DISK_MTIME="$(stat -c '%y' "$BIN_PATH" 2>/dev/null || stat -f '%Sm' "$BIN_PATH" 2>/dev/null || echo '')"
  fi
fi

MAIN_PID=""
if command -v "$SYSTEMCTL_BIN" >/dev/null 2>&1; then
  MAIN_PID="$("$SYSTEMCTL_BIN" show -p MainPID --value "$SERVICE" 2>/dev/null | tr -d '[:space:]' || true)"
fi
[ "$MAIN_PID" = "0" ] && MAIN_PID=""

RUN_SHA=""
UPTIME=""
if [ -n "$MAIN_PID" ] && [ -e "$PROC_ROOT/$MAIN_PID/exe" ]; then
  RUN_SHA="$(sha256_of "$PROC_ROOT/$MAIN_PID/exe")"
  if command -v "$PS_BIN" >/dev/null 2>&1; then
    UPTIME="$("$PS_BIN" -o etime= -p "$MAIN_PID" 2>/dev/null | tr -d '[:space:]' || true)"
  fi
fi

VERDICT="UNKNOWN"
if [ -n "$DISK_SHA" ] && [ -n "$RUN_SHA" ]; then
  if [ "$DISK_SHA" = "$RUN_SHA" ]; then VERDICT="MATCH"; else VERDICT="MISMATCH"; fi
elif [ -z "$RUN_SHA" ]; then
  VERDICT="NOT_RUNNING"
fi

HEALTH_CODE="000"
HEALTH_BODY=""
RUNTIME_COMMIT=""
if command -v "$CURL_BIN" >/dev/null 2>&1; then
  HEALTH_BODY="$("$CURL_BIN" -s --max-time 3 "$BASE_URL/health" 2>/dev/null || true)"
  HEALTH_CODE="$("$CURL_BIN" -s -o /dev/null -w '%{http_code}' --max-time 3 "$BASE_URL/health" 2>/dev/null || true)"
  if command -v jq >/dev/null 2>&1; then
    RUNTIME_COMMIT="$(printf '%s' "$HEALTH_BODY" | jq -r '.build.git_commit // empty' 2>/dev/null || true)"
  elif command -v python3 >/dev/null 2>&1; then
    RUNTIME_COMMIT="$(printf '%s' "$HEALTH_BODY" | python3 -c 'import json,sys; print(json.load(sys.stdin).get("build", {}).get("git_commit", ""))' 2>/dev/null || true)"
  fi
fi

COMMIT_VERDICT="UNKNOWN"
if [ -n "$CHECKOUT_COMMIT" ] && [ -n "$RUNTIME_COMMIT" ]; then
  if [[ "$CHECKOUT_COMMIT" == "$RUNTIME_COMMIT"* || "$RUNTIME_COMMIT" == "$CHECKOUT_COMMIT"* ]]; then
    COMMIT_VERDICT="MATCH"
  else
    COMMIT_VERDICT="MISMATCH"
  fi
fi

RUST_MANIFEST_COMMIT=""
RUST_MANIFEST_SOURCE=""
RUST_CHECKOUT_COMMIT=""
RUST_VERDICT="UNKNOWN"
if [ -s "$ROOT_DIR/bin/BRAINRUST_RELEASE.json" ] && command -v python3 >/dev/null 2>&1; then
  read -r RUST_MANIFEST_COMMIT RUST_MANIFEST_SOURCE < <(python3 - "$ROOT_DIR/bin/BRAINRUST_RELEASE.json" <<'PY'
import json, sys
try:
    with open(sys.argv[1], encoding="utf-8") as f:
        data = json.load(f)
    print(data.get("git_sha", ""), data.get("source", ""))
except (OSError, ValueError):
    print(" ")
PY
  )
fi
if [ -d "$ROOT_DIR/../BrainRust" ] && command -v git >/dev/null 2>&1; then
  RUST_CHECKOUT_COMMIT="$(git -C "$ROOT_DIR/../BrainRust" rev-parse --short=12 HEAD 2>/dev/null || true)"
fi
if [ -n "$RUST_MANIFEST_COMMIT" ]; then
  if [ "$RUST_MANIFEST_SOURCE" != "worktree" ]; then
    RUST_VERDICT="RELEASE_PINNED"
  elif [[ -n "$RUST_CHECKOUT_COMMIT" && ( "$RUST_MANIFEST_COMMIT" == "$RUST_CHECKOUT_COMMIT"* || "$RUST_CHECKOUT_COMMIT" == "$RUST_MANIFEST_COMMIT"* ) ]]; then
    RUST_VERDICT="MATCH"
  else
    RUST_VERDICT="MISMATCH"
  fi
fi

READY_CODE="000"
if command -v "$CURL_BIN" >/dev/null 2>&1; then
  # /ready is a DEEP probe: it walks every canonical sub-system, so a short
  # timeout reports a misleading 000 for a service that is merely busy. Use a
  # generous probe timeout. NOTE: do NOT add `|| echo 000` — curl already
  # prints 000 on a timeout, and the fallback would append a SECOND one
  # (`HTTP 000000`, observed against the live service).
  READY_CODE="$("$CURL_BIN" -s -o /dev/null -w '%{http_code}' --max-time 15 "$BASE_URL/ready" 2>/dev/null || true)"
fi

# Normalise an empty capture (curl produced nothing at all) to the canonical
# unknown-code sentinel, once.
health_code_normalized="${HEALTH_CODE:-000}"
ready_code_normalized="${READY_CODE:-000}"
HEALTH_CODE="$health_code_normalized"
READY_CODE="$ready_code_normalized"

if [ "$JSON" = "1" ]; then
  printf '{"service":"%s","checkout_commit":"%s","runtime_commit":"%s","commit_verdict":"%s","bin_path":"%s","disk_sha256":"%s","disk_mtime":"%s","main_pid":"%s","running_sha256":"%s","verdict":"%s","uptime":"%s","health_code":"%s","ready_code":"%s","brainrust_manifest_commit":"%s","brainrust_manifest_source":"%s","brainrust_checkout_commit":"%s","brainrust_verdict":"%s"}\n' \
    "$SERVICE" "$CHECKOUT_COMMIT" "$RUNTIME_COMMIT" "$COMMIT_VERDICT" "$BIN_PATH" "$DISK_SHA" "$DISK_MTIME" "$MAIN_PID" "$RUN_SHA" "$VERDICT" "$UPTIME" "$HEALTH_CODE" "$READY_CODE" "$RUST_MANIFEST_COMMIT" "$RUST_MANIFEST_SOURCE" "$RUST_CHECKOUT_COMMIT" "$RUST_VERDICT"
else
  printf 'service        : %s\n' "$SERVICE"
  printf 'checkout commit: %s\n' "${CHECKOUT_COMMIT:-<unknown>}"
  printf 'runtime commit : %s\n' "${RUNTIME_COMMIT:-<unavailable>}"
  printf 'commit verdict : %s\n' "$COMMIT_VERDICT"
  printf 'binary on disk : %s\n' "${BIN_PATH:-<missing>}"
  printf '  sha256       : %s\n' "${DISK_SHA:-<missing>}"
  printf '  mtime        : %s\n' "${DISK_MTIME:-<unknown>}"
  printf 'running pid    : %s\n' "${MAIN_PID:-<none>}"
  printf '  sha256       : %s\n' "${RUN_SHA:-<unavailable>}"
  printf '  uptime       : %s\n' "${UPTIME:-<unknown>}"
  printf 'verdict        : %s\n' "$VERDICT"
  printf 'health         : HTTP %s %s\n' "$HEALTH_CODE" "$HEALTH_BODY"
  printf 'ready          : HTTP %s\n' "$READY_CODE"
  printf 'BrainRust manifest: %s (source=%s)\n' "${RUST_MANIFEST_COMMIT:-<missing>}" "${RUST_MANIFEST_SOURCE:-<unknown>}"
  printf 'BrainRust checkout: %s\n' "${RUST_CHECKOUT_COMMIT:-<unavailable>}"
  printf 'BrainRust verdict : %s\n' "$RUST_VERDICT"
  printf 'drift remedy      : scripts/deploy/pipelinegen_deploy.sh (stale local Rust: --refresh-rust)\n'
fi

if [ "$VERDICT" = "MATCH" ] && [ "$COMMIT_VERDICT" != "MISMATCH" ] && [ "$RUST_VERDICT" != "MISMATCH" ] && [ "$HEALTH_CODE" = "200" ]; then
  exit 0
fi
exit 1
