#!/usr/bin/env bash
# scripts/check-asset-identity.sh — fail when one Drive locator still has more
# than one content identity.
#
# Ticket belen-stefano-postmortem/03 + 14: after a re-index, three jobs still
# saw a legacy row with the old SHA/size because only the new row had been
# checked. This command runs the canonical reconciler in READ-ONLY mode for one
# locator (or every AMBIGUOUS locator) and exits 1 when it finds a conflict.
#
# Usage:
#   scripts/check-asset-identity.sh <drive_file_id>
#   scripts/check-asset-identity.sh --all
#
# Requires the media PostgreSQL SSOT; on a host that cannot reach it the command
# fails closed (exit 2), never reporting a false "clean".
set -Eeuo pipefail

ROOT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT_DIR"

if [ "$#" -ne 1 ]; then
    echo "usage: $0 <drive_file_id>|--all" >&2
    exit 2
fi

args=()
if [ "$1" != "--all" ]; then
    args+=(-locator "$1")
fi

report="$(mktemp "${TMPDIR:-/tmp}/asset-identity.XXXXXX.json")"
trap 'rm -f "$report"' EXIT

if ! go run ./cmd/admin reconcile-drive-identities "${args[@]}" -report "$report"; then
    echo "identity check: reconciler failed (media PostgreSQL unreachable or query error)" >&2
    exit 2
fi

python3 - "$report" <<'PY'
import json
import sys

with open(sys.argv[1], encoding="utf-8") as handle:
    report = json.load(handle)
results = report.get("results") or []
ambiguous = []
for result in results:
    status = str(result.get("status") or "").upper()
    if status in ("AMBIGUOUS", "EMPTY_IDENTITY") or result.get("error"):
        ambiguous.append(result)
if ambiguous:
    for result in ambiguous:
        print(
            "AMBIGUOUS locator={locator} status={status} rows={rows} sha={sha} size={size} error={error}".format(
                locator=result.get("locator", "?"),
                status=result.get("status", "?"),
                rows=result.get("rows", 0),
                sha=result.get("current_sha256", ""),
                size=result.get("current_size_bytes", 0),
                error=result.get("error", ""),
            ),
            file=sys.stderr,
        )
    print(f"identity check: {len(ambiguous)} conflicting locator(s)", file=sys.stderr)
    raise SystemExit(1)
print(f"identity check: {len(results)} locator(s), 0 conflicts")
PY
