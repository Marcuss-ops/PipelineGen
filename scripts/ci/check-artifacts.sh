#!/usr/bin/env bash
# check-artifacts.sh — fail-closed hygiene for artifacts that must not live in
# the repository root (ticket 11): test binaries larger than 1 MB and orphan
# SQLite databases. Build directories and /var/tmp remain an operator decision
# because they may hold work that is not committed yet.
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
fail=0

while IFS= read -r -d '' file; do
    echo "❌ check-artifacts: oversized test binary in repo root: ${file#"$root"/}" >&2
    fail=1
done < <(find "$root" -maxdepth 1 -type f -name '*.test' -size +1M -print0)

while IFS= read -r -d '' file; do
    echo "❌ check-artifacts: orphan SQLite database in repo root: ${file#"$root"/}" >&2
    fail=1
done < <(find "$root" -maxdepth 1 -type f \( -name '*.db' -o -name '*.db.sqlite' -o -name '*.db.sqlite-wal' -o -name '*.db.sqlite-shm' \) -print0)

if [ "$fail" -ne 0 ]; then
    exit 1
fi

echo "✅ check-artifacts: no oversized test binaries or orphan SQLite databases in repo root"
