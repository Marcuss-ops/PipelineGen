#!/usr/bin/env bash
# QS-01: fail when a longform payload or builder reintroduces the historical
# fixed opener/closer phrases. Clean payloads start with a story beat, not with
# a numbered "chapter/clip/segment" announcement.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
PATTERN='Nel capitolo [0-9]|Nel passaggio numero [0-9]|La sequenza [0-9]|Passando alla seconda parte|Ascoltiamo ora la clip|Lasciamo spazio alla registrazione|Nel blocco [0-9]|Avanziamo al tassello'

found=0
while IFS= read -r file; do
  if grep -nE "$PATTERN" "$file" >/tmp/velox-qs01-match 2>/dev/null; then
    echo "FAIL QS-01: $file" >&2
    head -3 /tmp/velox-qs01-match >&2
    found=1
  fi
done < <(for d in mafia_magistrati_pentiti_5ep_20261225 malanga_5ep_20261225 king_azoulay_downfall_20261225; do
  find "$ROOT/ops/jobs/$d/payloads" -name '*.generate.json' -type f -print 2>/dev/null || true
done)

for builder in \
  "$ROOT/ops/jobs/mafia_magistrati_pentiti_5ep_20261225/build_payloads.py" \
  "$ROOT/ops/jobs/malanga_5ep_20261225/build_payloads.py"; do
  if grep -nE 'OPENERS|CLOSERS|ANGLE_FRAMES_20' "$builder" >/tmp/velox-qs01-match 2>/dev/null; then
    echo "FAIL QS-01: $builder still declares fixed phrases" >&2
    head -3 /tmp/velox-qs01-match >&2
    found=1
  fi
done

if [[ $found -ne 0 ]]; then
  exit 1
fi
echo "✅ check-payload-templates: no fixed opener/closer phrases"
