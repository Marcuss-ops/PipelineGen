#!/usr/bin/env bash
# Invia un payload /api/clips/process e stampa il job_id.
# Uso: ./submit.sh payloads/gerry-s-PvGKWskQI.json [chiave-idempotenza]
set -euo pipefail
payload="$1"
key="${2:-}"
base="${VELOX_BASE_URL:-http://127.0.0.1:8000}"
args=(-sS -X POST "$base/api/clips/process"
      -H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN"
      -H "Content-Type: application/json"
      --data-binary @"$payload")
[ -n "$key" ] && args+=(-H "Idempotency-Key: $key")
curl "${args[@]}"
echo
