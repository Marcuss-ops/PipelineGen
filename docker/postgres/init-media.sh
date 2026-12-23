#!/bin/bash
# Production PostgreSQL bootstrap (first container start on an empty volume).
# Creates the non-superuser application role `pipelinegen`, makes it owner of
# pipelinegen_media, and installs the observability extensions.
set -euo pipefail

APP_USER="pipelinegen"
APP_DB="${POSTGRES_DB:-pipelinegen_media}"
: "${PIPELINEGEN_APP_PASSWORD:?PIPELINEGEN_APP_PASSWORD is required}"

psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname "$APP_DB" \
  -v app_pw="$PIPELINEGEN_APP_PASSWORD" <<'EOSQL'
CREATE EXTENSION IF NOT EXISTS vector;
CREATE EXTENSION IF NOT EXISTS pgstattuple;
CREATE EXTENSION IF NOT EXISTS pg_stat_statements;
EOSQL

if ! psql -tAc "SELECT 1 FROM pg_roles WHERE rolname='pipelinegen'" --username "$POSTGRES_USER" --dbname "$APP_DB" | grep -q 1; then
  psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname "$APP_DB" \
    -v app_pw="$PIPELINEGEN_APP_PASSWORD" <<'EOSQL'
CREATE ROLE pipelinegen LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION PASSWORD :'app_pw';
EOSQL
fi

psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname "$APP_DB" <<'EOSQL'
ALTER DATABASE pipelinegen_media OWNER TO pipelinegen;
REVOKE ALL ON DATABASE pipelinegen_media FROM PUBLIC;
GRANT CONNECT, TEMPORARY ON DATABASE pipelinegen_media TO pipelinegen;
EOSQL
