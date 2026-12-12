#!/usr/bin/env bash
set -euo pipefail
KIT=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
REPO=$(cd "$KIT/../../../.." && pwd)
ENGINE=${1:-./bin/semantic-engine}
OUT=${2:-"$KIT/results/brainrust-$(date -u +%Y%m%dT%H%M%SZ)"}
# --score runs the gold scorer after the contract pass and reports it as a
# separate word: CONTRACT_PASS alone never means the semantics are right.
SCORE=0
for arg in "$@"; do
  [[ "$arg" == "--score" ]] && SCORE=1
done
[[ -x "$ENGINE" ]] || { echo "Missing semantic-engine: $ENGINE" >&2; exit 2; }
command -v jq >/dev/null
mkdir -p "$OUT"
sha256sum "$ENGINE" > "$OUT/engine.sha256"
fail=0
for req in "$KIT"/requests/*.json; do
  id=$(basename "$req" .json)
  n=$(jq '.scenes|length' "$req")
  # Compact request + newline matches the existing NDJSON protocol.
  if jq -c . "$req" | timeout 120 "$ENGINE" > "$OUT/$id.json" 2> "$OUT/$id.stderr" &&
     jq -e --argjson n "$n" '.ok == true and .manifest.schema_version == "semantic_manifest.v3" and ((.manifest.scenes|length)==$n) and all(.manifest.scenes[]; .status=="valid")' "$OUT/$id.json" >/dev/null; then
     echo "CONTRACT_PASS (not semantic gold): $id"
  else
     echo "CONTRACT_FAIL: $id" >&2; fail=1
  fi
done

if [[ "$SCORE" == "1" ]]; then
  echo ""
  # The scorer prints SEMANTIC_PASS on its own; a non-zero exit is a fail.
  python3 "$REPO/semantic_acceptance/benchmark_gold_score.py" \
    --corpus "$KIT" \
    --results "$OUT" \
    --thresholds "$REPO/semantic_acceptance/benchmark_thresholds.json" \
    --out "$OUT/score.json" || exit 1
fi
exit "$fail"
