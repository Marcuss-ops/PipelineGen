#!/usr/bin/env bash
# Daily database backup: durable SQLite planes + PostgreSQL media dump.
# Installed via ops/systemd/pipelinegen-db-backup.{service,timer}.
set -Eeuo pipefail

REPO_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$REPO_DIR"
# shellcheck source=scripts/lib/dotenv.sh
source "$REPO_DIR/scripts/lib/dotenv.sh"
load_dotenv_missing "$REPO_DIR/.env"

STAMP="$(date -u +%Y%m%dT%H%M%SZ)"
SQLITE_ROOT="${PIPELINEGEN_BACKUP_SQLITE_DIR:-/var/backups/pipelinegen/sqlite}"
PG_DIR="${PIPELINEGEN_BACKUP_POSTGRES_DIR:-/var/backups/pipelinegen/postgres}"
SQLITE_DIR="$SQLITE_ROOT/$STAMP"
mkdir -p "$SQLITE_DIR" "$PG_DIR"

log() { printf '%s db-backup: %s\n' "$(date -u +%FT%TZ)" "$*"; }

# 1) SQLite: coherent snapshot of the durable planes (media, jobs,
#    observability) plus a manifest. Cache is rebuildable and excluded.
log "sqlite planes -> $SQLITE_DIR"
./bin/admin db backup --plane all --data-dir ./data --out "$SQLITE_DIR"

# 2) PostgreSQL: custom-format dump + pg_restore --list verification.
log "postgres -> $PG_DIR"
./bin/admin db backup-postgres --dir "$PG_DIR"

# 2b) Data-quality/freshness gate (ticket 11). Non-blocking for the backup:
#     a failing check is logged so the daily backup still completes.
if ! ./bin/admin db quality; then
  log "WARNING: db quality gate failed"
fi

# 3) Optional off-host copy. Local backups are the source of truth until the
#    copy succeeds; set VELOX_BACKUP_OFFHOST_DIR (a different filesystem/host
#    mount) to activate. Never delete the local copy from here.
OFFHOST="${VELOX_BACKUP_OFFHOST_DIR:-}"
if [[ -n "$OFFHOST" ]]; then
  mkdir -p "$OFFHOST/sqlite" "$OFFHOST/postgres"
  cp -a "$SQLITE_DIR" "$OFFHOST/sqlite/$STAMP"
  find "$PG_DIR" -maxdepth 1 -type f -name '*.dump' -mmin -60 -exec cp -a {} "$OFFHOST/postgres/" \;
  log "off-host copy -> $OFFHOST"
else
  log "off-host copy skipped (VELOX_BACKUP_OFFHOST_DIR not set)"
fi

# 4) Local retention: 14 days for SQLite backup directories. PostgreSQL dumps
#    are pruned by `db backup-postgres -keep`.
find "$SQLITE_ROOT" -mindepth 1 -maxdepth 1 -type d -mtime +14 -exec rm -rf {} +
# WAL archive retention (ticket 10): 2 days bounds disk usage; a PITR base
# backup is a manual operator step documented in database-failover-runbook.md.
find "$PG_DIR/archive" -mindepth 1 -maxdepth 1 -type f -mtime +2 -delete 2>/dev/null || true
log "done"
