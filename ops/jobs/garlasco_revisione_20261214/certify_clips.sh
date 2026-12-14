#!/usr/bin/env bash
# Re-index (measure + certify) every clip bound by the two payloads.
# `index-drive-clip --asset-id` refreshes the measured bitstream facts in place,
# which is what the final-job preflight reads. Log: certify.log
set -uo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../../.." && pwd)"
cd "$REPO_ROOT"

LOG="ops/jobs/garlasco_revisione_20261214/certify.log"
: > "$LOG"

ok=0
fail=0
while read -r clip; do
  [[ -z "$clip" ]] && continue
  out="$(printf '%s\n' "${SUDO_PW:-ciao}" | sudo -S bash scripts/admin-service-env bin/admin index-drive-clip --asset-id "$clip" 2>&1 | grep -v '^\[sudo\]')"
  if grep -q '^Drive clip indexed' <<<"$out"; then
    ok=$((ok + 1))
    printf 'OK   %s %s\n' "$clip" "$(grep '^Drive clip indexed' <<<"$out" | sed 's/^Drive clip indexed: //')" >> "$LOG"
  else
    fail=$((fail + 1))
    printf 'FAIL %s %s\n' "$clip" "$(tail -2 <<<"$out" | tr '\n' ' ')" >> "$LOG"
  fi
done < /tmp/cert_clips.txt

printf 'certify: ok=%d fail=%d\n' "$ok" "$fail" | tee -a "$LOG"
