#!/usr/bin/env bash
# Thin batch driver; all submissions and checks remain in PipelineGen's real runner.
set -euo pipefail
KIT=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
ROOT=${PIPELINEGEN_ROOT:-$PWD}
ROOT=$(cd "$ROOT" && pwd)
CERT="$ROOT/tests/operational/editorial_runtime_cert.sh"
AUTH="$ROOT/scripts/with-velox-auth"
[[ -f "$CERT" && -f "$AUTH" ]] || { echo 'Run from PipelineGen checkout or set PIPELINEGEN_ROOT' >&2; exit 2; }
RUN=0; MODES=(); CASES=()
while (($#)); do
  case "$1" in
    --run) RUN=1 ;;
    --warm|--cold) MODES+=("$1") ;;
    --help) echo 'run-runtime.sh [--run] [--cold|--warm] [case-id ...]; default: --dry only. With no IDs all 25 runtime payloads.'; exit 0 ;;
    --*) echo "unknown option: $1" >&2; exit 2 ;;
    *) CASES+=("$1") ;;
  esac
  shift
done
if ((${#CASES[@]}==0)); then
  for path in "$KIT"/payloads/*.generate.json; do CASES+=("$(basename "$path" .generate.json)"); done
fi
OUT=${RESULTS_DIR:-"$KIT/results/runtime-$(date -u +%Y%m%dT%H%M%SZ)-$$"}
mkdir -p "$OUT"
OUT=$(cd "$OUT" && pwd)
printf 'case\texit\tstatus\n' > "$OUT/summary.tsv"
cd "$ROOT"
any_fail=0
for id in "${CASES[@]}"; do
  [[ "$id" =~ ^[0-9]{2}-[a-z0-9-]+$ && -f "$KIT/payloads/$id.generate.json" && -f "$KIT/expect/$id.expect.json" ]] || { echo "No runtime case: $id" >&2; exit 2; }
  args=(--payload "$KIT/payloads/$id.generate.json" --expect "$KIT/expect/$id.expect.json" --label "$id" "${MODES[@]}")
  mkdir -p "$OUT/$id"
  rc=0
  if ((RUN)); then
    RESULTS_DIR="$OUT/$id" "$AUTH" bash "$CERT" "${args[@]}" > "$OUT/$id/console.log" 2>&1 || rc=$?
  else
    # The canonical runner may require an auth environment even in --dry mode.
    RESULTS_DIR="$OUT/$id" "$AUTH" bash "$CERT" "${args[@]}" --dry > "$OUT/$id/console.log" 2>&1 || rc=$?
  fi
  case "$rc" in
    0) if ((RUN)); then status=RUNNER_PASS_REVIEW_PENDING; else status=DRY_OK; fi ;;
    1) status=FAIL; any_fail=1 ;;
    2) status=SETUP_OR_PREFLIGHT_FAIL; any_fail=1 ;;
    3) status=NOT_RUN_REMAINS; any_fail=1 ;;
    124) status=TIMEOUT; any_fail=1 ;;
    *) status=ERROR; any_fail=1 ;;
  esac
  printf '%s\t%s\t%s\n' "$id" "$rc" "$status" | tee -a "$OUT/summary.tsv"
  # Stop a live wave if setup/auth fails; avoid blasting an unavailable service.
  if ((RUN)) && [[ "$rc" == 2 || "$rc" == 124 ]]; then echo "Wave stopped; inspect $OUT/$id/console.log" >&2; break; fi
done
printf 'Evidence: %s\n' "$OUT"
exit "$any_fail"
