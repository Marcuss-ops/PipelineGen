#!/usr/bin/env bash
# VS-24 synthetic self-test for scripts/validate-goal-manifest.py.
# No network, no repository fixture: the payload and manifest are generated
# in a temporary directory and removed on exit.
set -Eeuo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

printf 'canonical payload\n' > "$TMP/payload.json"
SHA="$(python3 -c 'import hashlib,sys; print(hashlib.sha256(open(sys.argv[1],"rb").read()).hexdigest())' "$TMP/payload.json")"

write_manifest() {
  python3 - "$1" "$2" <<'PY'
import json, sys
path, sha = sys.argv[1], sys.argv[2]
doc = {
    "updated_at": "2026-12-22T00:00:00Z",
    "goal_status": "COMPLETED_1_OF_1",
    "delivered": [{
        "group": "synthetic",
        "slug": "synthetic-episode-v1",
        "active_revision": "v1",
        "payload": "payload.json",
        "payload_sha256": sha,
    }],
    "queue_ready_preflight_ok_1p1x": [],
}
with open(path, "w", encoding="utf-8") as fh:
    json.dump(doc, fh)
PY
}

expect() {
  local want="$1" label="$2"
  shift 2
  if "$@" > "$TMP/out" 2>&1; then got=0; else got=$?; fi
  if [[ "$got" -ne "$want" ]]; then
    printf 'FAIL %s: want exit %s, got %s\n%s\n' "$label" "$want" "$got" "$(cat "$TMP/out")" >&2
    exit 1
  fi
  printf 'PASS %s (exit %s)\n' "$label" "$got"
}

write_manifest "$TMP/GOAL-MANIFEST.json" "$SHA"
expect 0 "clean manifest" python3 "$ROOT/validate-goal-manifest.py" "$TMP/GOAL-MANIFEST.json"

BAD_SHA="$(printf '0%.0s' {1..64})"
write_manifest "$TMP/GOAL-MANIFEST.json" "$BAD_SHA"
expect 1 "delivered payload_sha256 mismatch" python3 "$ROOT/validate-goal-manifest.py" "$TMP/GOAL-MANIFEST.json"

python3 - "$TMP/GOAL-MANIFEST.json" <<'PY'
import json, sys
path = sys.argv[1]
doc = json.load(open(path, encoding="utf-8"))
doc["delivered"].append(dict(doc["delivered"][0], slug="synthetic-episode-v2", active_revision="v2"))
json.dump(doc, open(path, "w", encoding="utf-8"))
PY
expect 1 "two active revisions for one episode" python3 "$ROOT/validate-goal-manifest.py" "$TMP/GOAL-MANIFEST.json"

printf 'validate-goal-manifest selftest: 3 checks passed\n'
