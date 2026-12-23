// cmd/admin/db_backup.go (June 2026 codex/db-doctor-restore):
//
// `admin db backup` runs the canonical Backup helper against the
// specified source DB and writes a JSON-line result containing
// path + size + sha256 + duration. The output is consumable by CI
// scripts that grep the sha256 into a manifest.
//
// `--plane all` backs up every durable SQLite plane (media, jobs,
// observability) through DatabaseSet.BackupSet and writes a manifest.
// Cache is deliberately excluded: it is rebuildable state.
package database

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/Marcuss-ops/PipelineGen/internal/platform/config"
	storage "github.com/Marcuss-ops/PipelineGen/internal/platform/sqlite"
	"go.uber.org/zap"
)

func RunDBBackup(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("db backup", flag.ExitOnError)
	dataDir := fs.String("data-dir", "./data", "root data directory")
	out := fs.String("out", "", "output backup path (file), or destination directory with --plane all (required)")
	plane := fs.String("plane", "media", "sqlite plane: media|jobs|observability|cache|all")
	if err := fs.Parse(args); err != nil {
		return fmt.Errorf("parse flags: %w", err)
	}

	if *out == "" {
		return fmt.Errorf("-out is required")
	}

	fullCfg, err := config.Get()
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}
	if *dataDir != "" && *dataDir != "./data" {
		fullCfg.Storage.DataDir = *dataDir
	}

	log, _ := zap.NewProduction()
	defer func() { _ = log.Sync() }()

	if *plane == "all" {
		sqliteCfg := storage.StorageConfig{
			DataDir:             fullCfg.Storage.AbsDataDir(),
			ObservabilityDBPath: fullCfg.Storage.ObservabilityDBFullPath(),
			CacheDBPath:         fullCfg.Storage.CacheDBFullPath(),
			JobsDBPath:          fullCfg.Storage.JobsDBFullPath(),
		}
		ds, err := storage.OpenSet(sqliteCfg, log)
		if err != nil {
			return fmt.Errorf("open set: %w", err)
		}
		defer func() { _ = ds.Close() }()
		manifest, err := ds.BackupSet(ctx, *out)
		if err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(manifest)
	}

	var srcPath string
	switch *plane {
	case "media":
		srcPath = fullCfg.Storage.PrimaryDBFullPath()
	case "jobs":
		srcPath = fullCfg.Storage.JobsDBFullPath()
	case "observability":
		srcPath = fullCfg.Storage.ObservabilityDBFullPath()
	case "cache":
		srcPath = fullCfg.Storage.CacheDBFullPath()
	default:
		return fmt.Errorf("unknown -plane %q (expected media|jobs|observability|cache|all)", *plane)
	}

	r, err := storage.Backup(srcPath, *out)
	if err != nil {
		return err
	}

	payload := map[string]any{
		"path":         r.Path,
		"src":          srcPath,
		"plane":        *plane,
		"size_bytes":   r.SizeBytes,
		"sha256":       r.SHA256,
		"duration_ms":  r.DurationMs,
		"completed_at": r.CompletedAt.Format(time.RFC3339),
	}
	enc := json.NewEncoder(os.Stdout)
	return enc.Encode(payload)
}
