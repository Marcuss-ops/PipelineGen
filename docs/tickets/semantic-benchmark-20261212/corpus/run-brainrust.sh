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
languages_json=$(printf '%s\n' "$KIT"/requests/*.json | while IFS= read -r req; do jq -r '.language' "$req"; done | sort -u | jq -R . | jq -s .)
health=$(printf '%s\n' '{"operation":"health"}' | timeout 120 "$ENGINE") || {
  echo "MODEL_CONFIG_FAIL: semantic-engine health request failed" >&2
  exit 2
}
printf '%s\n' "$health" > "$OUT/health.json"
if ! jq -e --argjson expected "$languages_json" '
  .ok == true
  and .ner.model_installed == true
  and (.udpipe.failed_languages | length == 0)
  and ([.udpipe.installed_languages[]] as $installed
       | all($expected[]; . as $lang | $installed | index($lang) != null))
' <<<"$health" >/dev/null; then
  missing=$(jq -nr --argjson expected "$languages_json" --argjson health "$health" '
    [$expected[] as $lang | select(($health.udpipe.installed_languages | index($lang)) == null) | $lang] | join(",")
  ')
  ner_installed=$(jq -r '.ner.model_installed // false' <<<"$health")
  echo "MODEL_CONFIG_FAIL: GLiNER installed=$ner_installed missing_UDPipe_languages=${missing:-none}; see $OUT/health.json" >&2
  exit 2
fi
echo "MODEL_CONFIG_PASS: GLiNER installed; UDPipe languages $(jq -r 'join(",")' <<<"$languages_json")"
fail=0
requests=("$KIT"/requests/*.json)
request_ndjson="$OUT/requests.ndjson"
response_ndjson="$OUT/responses.ndjson"
engine_stderr="$OUT/engine.stderr"
: > "$request_ndjson"
for req in "${requests[@]}"; do
  jq -c . "$req" >> "$request_ndjson"
done

# Use the engine's persistent NDJSON worker so the six language models and
# GLiNER initialize once for the whole corpus, not once per topic.
worker_status=0
timeout "${BRAINRUST_BENCHMARK_TIMEOUT_SECONDS:-600}" "$ENGINE" \
  < "$request_ndjson" > "$response_ndjson" 2> "$engine_stderr" || worker_status=$?
mapfile -t responses < "$response_ndjson"
if [[ "$worker_status" != "0" ]]; then
  echo "ENGINE_WORKER_FAIL: exit=$worker_status; see $engine_stderr" >&2
fi

for index in "${!requests[@]}"; do
  req=${requests[$index]}
  id=$(basename "$req" .json)
  n=$(jq '.scenes|length' "$req")
  if [[ "$index" -lt "${#responses[@]}" ]]; then
    printf '%s\n' "${responses[$index]}" > "$OUT/$id.json"
  fi
  if [[ "$index" -lt "${#responses[@]}" ]] &&
     jq -e --argjson n "$n" '.ok == true and .manifest.schema_version == "semantic_manifest.v3" and ((.manifest.scenes|length)==$n) and all(.manifest.scenes[]; .status=="valid")' "$OUT/$id.json" >/dev/null; then
     echo "CONTRACT_PASS (not semantic gold): $id"
  else
     echo "CONTRACT_FAIL: $id (worker response missing or invalid)" >&2; fail=1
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
