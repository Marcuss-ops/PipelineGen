#!/usr/bin/env bash
# PostgreSQL performance snapshot for the media SSOT.
# Uses the production container (local trust inside the container); no
# password is passed on the command line.
set -Eeuo pipefail

CONTAINER="${PIPELINEGEN_PG_CONTAINER:-pipelinegen-postgres}"
if ! docker inspect "$CONTAINER" >/dev/null 2>&1; then
  CONTAINER="pipelinegen-postgres-test"
fi
PGUSER="${PIPELINEGEN_PG_ADMIN_USER:-pipelinegen_admin}"
DB="${PIPELINEGEN_PG_DB:-pipelinegen_media}"

psqlq() { docker exec -i "$CONTAINER" psql -U "$PGUSER" -d "$DB" -P pager=off "$@"; }

echo "=== top 20 query per tempo totale ==="
psqlq <<'SQL'
SELECT calls, round(total_exec_time::numeric,1) AS total_ms,
       round(mean_exec_time::numeric,2) AS mean_ms, rows, left(query,120) AS query
FROM pg_stat_statements
ORDER BY total_exec_time DESC
LIMIT 20;
SQL

echo
echo "=== top 20 query per I/O (shared blocks read) ==="
psqlq <<'SQL'
SELECT calls, shared_blks_read, shared_blks_hit,
       round(100.0*shared_blks_hit/NULLIF(shared_blks_hit+shared_blks_read,0),1) AS hit_pct,
       left(query,120) AS query
FROM pg_stat_statements
ORDER BY shared_blks_read DESC
LIMIT 20;
SQL

echo
echo "=== tabelle per dimensione ==="
psqlq <<'SQL'
SELECT relname, pg_size_pretty(pg_total_relation_size(relid)) AS total,
       n_dead_tup, last_autovacuum
FROM pg_stat_user_tables
ORDER BY pg_total_relation_size(relid) DESC
LIMIT 15;
SQL
