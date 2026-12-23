// cmd/admin/db.go (June 2026 codex/db-doctor-restore):
//
// Dispatcher for the admin db {status,check,migrations,migrate,backup,restore,rotate,retention}
// subsystem. Each subcommand is implemented in its own file:
//   - cmd/admin/db_status.go     → db status
//   - cmd/admin/db_check.go      → db check  (SQLite integrity only)
//   - cmd/admin/db_migrations.go → db migrations (read-only status)
//   - cmd/admin/db_migrate.go    → db migrate (apply the ledger)
//   - cmd/admin/db_backup.go     → db backup
//   - cmd/admin/db_backup_postgres.go → db backup-postgres
//   - cmd/admin/db_restore.go    → db restore --verify
//   - cmd/admin/db_rotate.go     → db rotate (observability retention, branch 2)
//   - cmd/admin/db_retention.go  → db retention (jobs/observability/media telemetry + history)
//   - cmd/admin/db_move_telemetry.go → db move-telemetry
//
// All subcommands route through `internal/platform/sqlite.OpenSet`
// and call helpers in `internal/platform/sqlite/doctor.go` and
// `backup.go`. The admin command itself NEVER calls sql.Open directly —
// the only place in the repo where sql.Open is allowed is
// `internal/platform/sqlite/`.
package database

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func RunDB(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: admin db <subcmd> [args]\n  subcommands: status, check, doctor, migrations, migrate, backup, backup-postgres, restore, rotate, retention, move-telemetry, verify-clip-folders, quality")
	}

	// AGENTS.md §7 post-write save ctx — admin `db` composition root;
	// parent Background ctx + signal notify — the admin binary is a
	// one-shot CLI and never has a parent request ctx to inherit.
	// 30m covers `db retention`, whose per-database VACUUM rewrites
	// multi-GB files; faster subcommands still return immediately.
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()

	sub := args[0]
	rest := args[1:]

	switch sub {
	case "status":
		return RunDBStatus(ctx, rest)
	case "check":
		return RunDBCheck(ctx, rest)
	case "doctor":
		return RunDBDoctor(ctx, rest)
	case "migrations":
		return RunDBMigrations(ctx, rest)
	case "migrate":
		return RunDBMigrate(ctx, rest)
	case "backup":
		return RunDBBackup(ctx, rest)
	case "backup-postgres":
		return RunDBBackupPostgres(ctx, rest)
	case "restore":
		return RunDBRestore(ctx, rest)
	case "rotate":
		return RunDBRotate(ctx, rest)
	case "retention":
		return RunDBRetention(ctx, rest)
	case "move-telemetry":
		return RunDBMoveTelemetry(ctx, rest)
	case "verify-clip-folders":
		return RunDBVerifyClipFolders(ctx, rest)
	case "quality":
		return RunDBQuality(ctx, rest)
	default:
		return fmt.Errorf("unknown db subcommand: %s (expected: status, check, doctor, migrations, migrate, backup, backup-postgres, restore, rotate, retention, move-telemetry, verify-clip-folders, quality)", sub)
	}
}
