#!/usr/bin/env bash
# Weekly database version / support-window check (ticket 10).
set -Eeuo pipefail

CONTAINER="${PIPELINEGEN_PG_CONTAINER:-pipelinegen-postgres}"
if ! docker inspect "$CONTAINER" >/dev/null 2>&1; then
  CONTAINER="pipelinegen-postgres-test"
fi

echo "PostgreSQL:"
docker exec "$CONTAINER" postgres --version
docker exec "$CONTAINER" psql -U "${PIPELINEGEN_PG_ADMIN_USER:-pipelinegen_admin}" \
  -d "${PIPELINEGEN_PG_DB:-pipelinegen_media}" -Atc \
  "SELECT extname || ' ' || extversion FROM pg_extension WHERE extname IN ('vector','pg_stat_statements','pgstattuple') ORDER BY 1;"
echo "Host:"
. /etc/os-release && echo "$PRETTY_NAME"
echo "Image digest:"
docker inspect "$CONTAINER" --format '{{.Config.Image}}' 2>/dev/null || true

# Support window warning: Ubuntu 22.04 standard support ends 2027-04.
if [ -f /etc/os-release ]; then
  if grep -q 'VERSION_ID="22.04"' /etc/os-release; then
    now=$(date +%s)
    eol=$(date -d '2027-04-30' +%s)
    days=$(( (eol - now) / 86400 ))
    echo "Ubuntu 22.04 support ends in ${days} days (plan the 24.04 upgrade)."
    if [ "$days" -lt 180 ] 2>/dev/null; then
      echo "WARNING: less than 180 days of Ubuntu support left" >&2
    fi
  fi
fi
