#!/usr/bin/env bash
# Fail-closed dead-code ratchet with a PER-SYMBOL baseline.
#
# The guard used to freeze one integer. That could not say WHICH functions were
# new, and two opposite changes (one deletion, one addition) kept the total and
# passed. The authority is now scripts/ci/deadcode-baseline.txt: one
# `path<TAB>symbol` line per accepted entry. The count is a derived diagnostic
# and a maximum, never the only gate.
#
# Rules:
# - A new entry fails the guard and is printed by name.
# - A entry that disappeared also fails: update the baseline in the SAME commit,
#   otherwise the file drifts from the code.
# - DEADCODE_BASELINE_WRITE=1 regenerates the file (only after a deliberate
#   sweep). MAX may only go DOWN; never raise it to make a red tree green.
#
# History of the ratchet (each re-baseline is downward):
# 2026-11-26 (P2-08): test-support packages are test oracles, not production
#   code; excluded from the guard. 229 -> 219.
# 2026-11-27 (audit residue): orphaned verbatimcheck package (8 unreachable
#   functions, zero importers) and two definition-only helpers. 219 -> 214.
# 2026-12-05 (audit wave): tracked-only measurement was 212 at the commit that
#   set 211; the wave's sweeps bring it to 211. 214 -> 211.
# 2026-12-10 (waste-audit/16): the 15 documented offenders are removed and the
#   backfill of migration 311 is wired into migrateAll, so 226 -> 211 again,
#   now with a symbolic baseline instead of an integer.
set -euo pipefail

MAX=211
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$ROOT"

BASELINE="$ROOT/scripts/ci/deadcode-baseline.txt"

BIN="${DEADCODE_BIN:-}"
if [[ -z "$BIN" ]]; then
	if command -v deadcode >/dev/null 2>&1; then
		BIN="$(command -v deadcode)"
	elif [[ -x "$(go env GOPATH)/bin/deadcode" ]]; then
		BIN="$(go env GOPATH)/bin/deadcode"
	else
		echo "dead-code guard: deadcode not found." >&2
		echo "install it with: go install golang.org/x/tools/cmd/deadcode@latest" >&2
		exit 2
	fi
fi

OUT="$(mktemp)"
ERR="$(mktemp)"
CURRENT="$(mktemp)"
trap 'rm -f "$OUT" "$ERR" "$CURRENT"' EXIT

# Production roots only. The excluded packages are explicitly test support:
# PostgreSQL/SQLite test databases, shared test doubles and the mutation probe.
TEST_SUPPORT_EXCLUDE='/(pgtest|sqltest|testsupport|mutationprobe)$'
mapfile -t PACKAGES < <(go list ./... | grep -vE "$TEST_SUPPORT_EXCLUDE")
if (( ${#PACKAGES[@]} == 0 )); then
	echo "dead-code guard: no production packages resolved" >&2
	exit 2
fi

if ! "$BIN" -test=false "${PACKAGES[@]}" >"$OUT" 2>"$ERR"; then
	echo "dead-code guard: deadcode failed" >&2
	cat "$ERR" >&2
	exit 1
fi

# The ratchet covers TRACKED production code. An untracked file can be
# mid-write, or simply not part of the change yet; it is reported below but
# does not set the baseline until it is staged. This keeps a shared worktree
# from turning the guard red on code the sweep does not own.
TOTAL="$(grep -c 'unreachable func' "$OUT" || true)"
awk 'NR==FNR { tracked[$0]=1; next }
	/unreachable func/ { p=$0; sub(/:.*/, "", p); if (p in tracked) print }' \
	<(git ls-files -- '*.go') "$OUT" |
	sed -E 's|^([^:]+):[0-9]+:[0-9]+: unreachable func: (.+)$|\1\t\2|' |
	LC_ALL=C sort -u >"$CURRENT"
COUNT="$(wc -l <"$CURRENT")"
COUNT="$((COUNT + 0))"
EXCLUDED=$((TOTAL - COUNT))
if (( EXCLUDED > 0 )); then
	echo "dead-code guard: $EXCLUDED untracked entries not counted (pending work)" >&2
fi

if [[ "${DEADCODE_BASELINE_WRITE:-}" == "1" ]]; then
	cp "$CURRENT" "$BASELINE"
	echo "wrote scripts/ci/deadcode-baseline.txt ($COUNT entries)"
	exit 0
fi

if [[ ! -f "$BASELINE" ]]; then
	echo "dead-code guard: missing scripts/ci/deadcode-baseline.txt" >&2
	echo "regenerate it after a deliberate sweep with: DEADCODE_BASELINE_WRITE=1 $0" >&2
	exit 2
fi

# comm works on sorted input; the baseline and $CURRENT are sorted with
# LC_ALL=C, so comm must read them with the SAME collation. Without this the
# gate fails with "comm: file 1 is not in sorted order" in any UTF-8 locale.
NEW="$(LC_ALL=C comm -13 "$BASELINE" "$CURRENT")"
GONE="$(LC_ALL=C comm -23 "$BASELINE" "$CURRENT")"

if [[ -n "$NEW" ]]; then
	echo "❌ dead-code regression: new unreachable production function(s)" >&2
	printf '%s\n' "$NEW" | sed -n '1,20p' >&2
	echo "The first 20 are shown. Remove the wrapper, wire the caller, or own the entry in the baseline." >&2
	exit 1
fi

if [[ -n "$GONE" ]]; then
	echo "❌ dead-code baseline is stale: measured entries that the baseline still lists" >&2
	printf '%s\n' "$GONE" | sed -n '1,20p' >&2
	echo "Update scripts/ci/deadcode-baseline.txt in the same change (DEADCODE_BASELINE_WRITE=1 after a deliberate sweep)." >&2
	exit 1
fi

if (( COUNT > MAX )); then
	echo "❌ dead-code regression: $COUNT > $MAX" >&2
	exit 1
fi

echo "dead-code guard: $COUNT unreachable production functions, all in the frozen baseline (max $MAX)"
echo "✅ dead-code guard passed"
