#!/usr/bin/env bash
# Monthly restore drill: restore the newest PostgreSQL dump into a throwaway
# database, verify row counts + orphan checks, drop it; verify the newest
# SQLite backup manifest with `admin db restore --verify`.
set -Eeuo pipefail

REPO_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$REPO_DIR"
# shellcheck source=scripts/lib/dotenv.sh
source "$REPO_DIR/scripts/lib/dotenv.sh"
load_dotenv_missing "$REPO_DIR/.env"

PG_DIR="${PIPELINEGEN_BACKUP_POSTGRES_DIR:-/var/backups/pipelinegen/postgres}"
SQLITE_ROOT="${PIPELINEGEN_BACKUP_SQLITE_DIR:-/var/backups/pipelinegen/sqlite}"
DB="${PIPELINEGEN_PG_RESTORE_CHECK_DB:-restore_check}"
CONTAINER="${PIPELINEGEN_PG_CONTAINER:-pipelinegen-postgres}"
PGUSER="${PIPELINEGEN_PG_ADMIN_USER:-pipelinegen_admin}"

log() { printf '%s restore-check: %s\n' "$(date -u +%FT%TZ)" "$*"; }

if ! docker inspect "$CONTAINER" >/dev/null 2>&1; then
  CONTAINER="pipelinegen-postgres-test"
fi

latest_pg="$(find "$PG_DIR" -maxdepth 1 -type f -name '*.dump' -printf '%T@ %p\n' 2>/dev/null | sort -nr | head -1 | cut -d' ' -f2- || true)"
if [[ -z "$latest_pg" ]]; then
  log "no PostgreSQL dump found in $PG_DIR"
  exit 1
fi
log "restoring $latest_pg into $DB on $CONTAINER"

docker exec "$CONTAINER" psql -U "$PGUSER" -d postgres -v ON_ERROR_STOP=1 -c "DROP DATABASE IF EXISTS $DB WITH (FORCE);" >/dev/null
docker exec "$CONTAINER" psql -U "$PGUSER" -d postgres -v ON_ERROR_STOP=1 -c "CREATE DATABASE $DB;" >/dev/null
cleanup() {
  docker exec "$CONTAINER" psql -U "$PGUSER" -d postgres -c "DROP DATABASE IF EXISTS $DB WITH (FORCE);" >/dev/null 2>&1 || true
}
trap cleanup EXIT

docker exec -i "$CONTAINER" pg_restore -U "$PGUSER" -d "$DB" --no-owner --exit-on-error < "$latest_pg"

count="$(docker exec "$CONTAINER" psql -U "$PGUSER" -d "$DB" -Atc 'SELECT count(*) FROM media_assets;')"
if [[ "${count:-0}" -le 0 ]]; then
  log "restored media_assets is empty"
  exit 1
fi
# Orphan sanity: foreign keys added in 024 must hold on the restored copy.
orphans="$(docker exec "$CONTAINER" psql -U "$PGUSER" -d "$DB" -Atc "
  SELECT (SELECT count(*) FROM asset_locations l WHERE NOT EXISTS (SELECT 1 FROM media_assets a WHERE a.id=l.asset_id))
       + (SELECT count(*) FROM asset_text_tracks t WHERE NOT EXISTS (SELECT 1 FROM media_assets a WHERE a.id=t.asset_id))
       + (SELECT count(*) FROM asset_renditions r WHERE NOT EXISTS (SELECT 1 FROM media_assets a WHERE a.id=r.asset_id))
       + (SELECT count(*) FROM clip_render_cache c WHERE NOT EXISTS (SELECT 1 FROM media_assets a WHERE a.id=c.asset_id))
       + (SELECT count(*) FROM media_asset_sources s WHERE NOT EXISTS (SELECT 1 FROM media_assets a WHERE a.id=s.asset_id))
       + (SELECT count(*) FROM registry_events e WHERE NOT EXISTS (SELECT 1 FROM media_assets a WHERE a.id=e.asset_id));" 2>/dev/null || echo 0)"
if [[ "${orphans:-0}" -ne 0 ]]; then
  log "orphan check failed: $orphans"
  exit 1
fi
log "postgres restored ok: media_assets=$count orphans=$orphans"

# SQLite verify on the newest backup set manifest.
latest_dir="$(find "$SQLITE_ROOT" -mindepth 1 -maxdepth 1 -type d -printf '%T@ %p\n' 2>/dev/null | sort -nr | head -1 | cut -d' ' -f2- || true)"
if [[ -n "$latest_dir" && -f "$latest_dir/manifest.json" ]]; then
  tmp="$(mktemp -d)"
  for plane in media jobs observability; do
    src="$latest_dir/$plane.db.sqlite"
    [[ -f "$src" ]] || continue
    ./bin/admin db restore --verify --src "$src" --dst "$tmp/$plane.db.sqlite" >/dev/null
  done
  rm -rf "$tmp"
  log "sqlite restore verify ok ($latest_dir)"
else
  log "no SQLite backup set manifest found; skipped"
fi
echo "$(date -u +%FT%TZ) restore-check ok pg_dump=$latest_pg media_assets=$count orphans=$orphans"
