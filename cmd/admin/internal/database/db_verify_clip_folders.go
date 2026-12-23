// cmd/admin/internal/database/db_verify_clip_folders.go
//
// `admin db verify-clip-folders [--apply] [--prune-pg]` compares the SQLite
// clip_folders write-through owner with its PostgreSQL projection (audit
// 2026-12-23, ticket 12). SQLite is the owner; PostgreSQL is the mirror read
// by catalog sync. --apply upserts SQLite-only/mismatched rows into PG,
// --prune-pg deletes PG-only rows (after a verified backup).
package database

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"sort"
	"strings"

	"database/sql"

	"github.com/Marcuss-ops/PipelineGen/internal/platform/config"
	storage "github.com/Marcuss-ops/PipelineGen/internal/platform/sqlite"
	_ "github.com/jackc/pgx/v5/stdlib"
	"go.uber.org/zap"
)

type clipFoldersDrift struct {
	SQLiteCount   int      `json:"sqlite_count"`
	PostgresCount int      `json:"postgres_count"`
	SQLiteOnly    []string `json:"sqlite_only"`
	PostgresOnly  []string `json:"postgres_only"`
	Mismatch      []string `json:"mismatch"`
}

func RunDBVerifyClipFolders(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("db verify-clip-folders", flag.ExitOnError)
	dataDir := fs.String("data-dir", "./data", "root data directory")
	apply := fs.Bool("apply", false, "upsert SQLite-only/mismatched folders into PostgreSQL")
	prunePG := fs.Bool("prune-pg", false, "delete PostgreSQL-only folders (requires a verified backup)")
	if err := fs.Parse(args); err != nil {
		return err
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
	ds, err := storage.OpenSet(storage.StorageConfig{
		DataDir:             fullCfg.Storage.AbsDataDir(),
		ObservabilityDBPath: fullCfg.Storage.ObservabilityDBFullPath(),
		CacheDBPath:         fullCfg.Storage.CacheDBFullPath(),
		JobsDBPath:          fullCfg.Storage.JobsDBFullPath(),
	}, log)
	if err != nil {
		return fmt.Errorf("open set: %w", err)
	}
	defer func() { _ = ds.Close() }()

	pgDSN := strings.TrimSpace(os.Getenv("PIPELINEGEN_MEDIA_POSTGRES_DSN"))
	if pgDSN == "" {
		return fmt.Errorf("PIPELINEGEN_MEDIA_POSTGRES_DSN is required")
	}
	pg, err := sql.Open("pgx", pgDSN)
	if err != nil {
		return fmt.Errorf("open postgres: %w", err)
	}
	defer func() { _ = pg.Close() }()
	if err := pg.PingContext(ctx); err != nil {
		return fmt.Errorf("ping postgres: %w", err)
	}

	drift, err := diffClipFolders(ctx, ds.Primary.DB, pg)
	if err != nil {
		return err
	}
	sort.Strings(drift.SQLiteOnly)
	sort.Strings(drift.PostgresOnly)
	sort.Strings(drift.Mismatch)
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(drift); err != nil {
		return err
	}

	if *apply && len(drift.SQLiteOnly)+len(drift.Mismatch) > 0 {
		if err := upsertFoldersIntoPostgres(ctx, ds.Primary.DB, pg); err != nil {
			return err
		}
	}
	if *prunePG && len(drift.PostgresOnly) > 0 {
		if _, err := pg.ExecContext(ctx, `DELETE FROM clip_folders WHERE id = ANY($1::text[])`, drift.PostgresOnly); err != nil {
			return fmt.Errorf("prune postgres-only folders: %w", err)
		}
	}
	if len(drift.SQLiteOnly)+len(drift.PostgresOnly)+len(drift.Mismatch) > 0 && !*apply && !*prunePG {
		return fmt.Errorf("clip_folders drift: sqlite_only=%d postgres_only=%d mismatch=%d",
			len(drift.SQLiteOnly), len(drift.PostgresOnly), len(drift.Mismatch))
	}
	return nil
}

func diffClipFolders(ctx context.Context, sqliteDB, pg *sql.DB) (*clipFoldersDrift, error) {
	load := func(db *sql.DB, query string) (map[string]string, error) {
		rows, err := db.QueryContext(ctx, query)
		if err != nil {
			return nil, err
		}
		defer func() { _ = rows.Close() }()
		m := make(map[string]string)
		for rows.Next() {
			var id, upd string
			if err := rows.Scan(&id, &upd); err != nil {
				return nil, err
			}
			m[id] = strings.TrimSpace(upd)
		}
		return m, rows.Err()
	}
	sq, err := load(sqliteDB, `SELECT id, COALESCE(updated_at, '') FROM clip_folders`)
	if err != nil {
		return nil, fmt.Errorf("load sqlite clip_folders: %w", err)
	}
	// PostgreSQL stores the timestamp as TIMESTAMPTZ (migration 026); scan it
	// as the RFC3339 text form SQLite carries so the comparison stays exact.
	pgm, err := load(pg, `SELECT id, to_char(updated_at_ts AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"') FROM clip_folders`)
	if err != nil {
		return nil, fmt.Errorf("load postgres clip_folders: %w", err)
	}
	d := &clipFoldersDrift{SQLiteCount: len(sq), PostgresCount: len(pgm)}
	for id, upd := range sq {
		pgUpd, ok := pgm[id]
		if !ok {
			d.SQLiteOnly = append(d.SQLiteOnly, id)
			continue
		}
		if pgUpd != upd {
			d.Mismatch = append(d.Mismatch, id)
		}
	}
	for id := range pgm {
		if _, ok := sq[id]; !ok {
			d.PostgresOnly = append(d.PostgresOnly, id)
		}
	}
	return d, nil
}

// upsertFoldersIntoPostgres copies every SQLite clip_folders row into the
// PostgreSQL projection with the same UPSERT semantics as
// internal/platform/postgres/media.FolderRepository.UpsertFolder.
func upsertFoldersIntoPostgres(ctx context.Context, sqliteDB, pg *sql.DB) error {
	const selectQ = `SELECT
		id, COALESCE(source,''), COALESCE(source_url,''), COALESCE(video_id,''),
		COALESCE(folder_id,''), COALESCE(folder_path,''), COALESCE(local_folder_path,''),
		COALESCE(group_name,''), COALESCE(manifest_txt_path,''), COALESCE(manifest_json_path,''),
		COALESCE(clip_count,0), COALESCE(processed_count,0), COALESCE(failed_count,0),
		COALESCE(skipped_count,0), COALESCE(last_error,''), COALESCE(metadata,''),
		COALESCE(created_at,''), COALESCE(updated_at,''), COALESCE(search_key,'')
		FROM clip_folders`
	rows, err := sqliteDB.QueryContext(ctx, selectQ)
	if err != nil {
		return fmt.Errorf("read sqlite clip_folders: %w", err)
	}
	defer func() { _ = rows.Close() }()

	tx, err := pg.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	const upsertQ = `
		INSERT INTO clip_folders (
			id, source, source_url, video_id, folder_id, folder_path,
			local_folder_path, group_name, manifest_txt_path, manifest_json_path,
			clip_count, processed_count, failed_count, skipped_count,
			last_error, metadata, created_at_ts, updated_at_ts, search_key
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,
			NULLIF($17,'')::timestamptz, NULLIF($18,'')::timestamptz, $19)
		ON CONFLICT (id) DO UPDATE SET
			source = EXCLUDED.source, source_url = EXCLUDED.source_url,
			video_id = EXCLUDED.video_id, folder_id = EXCLUDED.folder_id,
			folder_path = EXCLUDED.folder_path, local_folder_path = EXCLUDED.local_folder_path,
			group_name = EXCLUDED.group_name, manifest_txt_path = EXCLUDED.manifest_txt_path,
			manifest_json_path = EXCLUDED.manifest_json_path, clip_count = EXCLUDED.clip_count,
			processed_count = EXCLUDED.processed_count, failed_count = EXCLUDED.failed_count,
			skipped_count = EXCLUDED.skipped_count, last_error = EXCLUDED.last_error,
			metadata = EXCLUDED.metadata, search_key = EXCLUDED.search_key,
			created_at_ts = EXCLUDED.created_at_ts, updated_at_ts = EXCLUDED.updated_at_ts`
	var count int
	for rows.Next() {
		var id, source, sourceURL, videoID, folderID, folderPath, localFolder, groupName string
		var manifestTxt, manifestJSON, lastError, metadata, createdAt, updatedAt, searchKey string
		var clipCount, processedCount, failedCount, skippedCount int64
		if err := rows.Scan(&id, &source, &sourceURL, &videoID, &folderID, &folderPath, &localFolder,
			&groupName, &manifestTxt, &manifestJSON, &clipCount, &processedCount, &failedCount,
			&skippedCount, &lastError, &metadata, &createdAt, &updatedAt, &searchKey); err != nil {
			return fmt.Errorf("scan sqlite clip_folder: %w", err)
		}
		if _, err := tx.ExecContext(ctx, upsertQ,
			id, source, sourceURL, videoID, folderID, folderPath, localFolder, groupName,
			manifestTxt, manifestJSON, clipCount, processedCount, failedCount, skippedCount,
			lastError, metadata, createdAt, updatedAt, searchKey); err != nil {
			return fmt.Errorf("upsert clip_folder %q: %w", id, err)
		}
		count++
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "verify-clip-folders: upserted %d folders into postgres\n", count)
	return nil
}
