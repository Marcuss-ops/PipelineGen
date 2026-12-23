#!/usr/bin/env bash
# Lightweight CI check for docs/operations/database-inventory.md (ticket 15).
set -Eeuo pipefail
REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
DOC="$REPO_ROOT/docs/operations/database-inventory.md"

if [[ ! -f "$DOC" ]]; then
  echo "missing $DOC" >&2
  exit 1
fi

required=("## Istanze" "## Ruoli e accessi" "## Backup e retention" "## Versioni e supporto" "## Manutenzione schedulata")
for section in "${required[@]}"; do
  if ! grep -qF "$section" "$DOC"; then
    echo "database-inventory.md: missing required section '$section'" >&2
    exit 1
  fi
done

updated="$(grep -oE 'aggiornato [0-9]{4}-[0-9]{2}-[0-9]{2}' "$DOC" | head -1 | awk '{print $2}')"
if [[ -z "$updated" ]]; then
  echo "database-inventory.md: missing 'aggiornato YYYY-MM-DD' header" >&2
  exit 1
fi
updated_epoch="$(date -u -d "$updated" +%s)"
now_epoch="$(date -u +%s)"
age_days=$(( (now_epoch - updated_epoch) / 86400 ))
if (( age_days > 90 )); then
  echo "database-inventory.md: stale (updated $updated, $age_days days ago; max 90)" >&2
  exit 1
fi
echo "database-inventory.md OK (updated $updated, ${age_days}d ago)"
