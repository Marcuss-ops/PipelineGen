package stocksourcecache

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

// RepairStockSourceCacheSchema finishes the cache-plane repair migration
// 311 after its `ADD COLUMN content_sha256` has run (or been soft-skipped).
//
// The backfill cannot live in the SQL file: an old 160-era table has
// file_hash, a 269-era table has legacy_file_md5, and a 282-era table has
// content_sha256 already. A single UPDATE naming file_hash fails on the last
// two, so the epoch is resolved from PRAGMA table_info here.
//
// It is idempotent: running it twice leaves valid hashes untouched.
//
// schemaDB is the subset of *sql.DB / *sql.Tx the repair needs. The migration
// runner passes its own queryable handle so the backfill runs in production,
// not only in the test that used to call this function by hand.
type schemaDB interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

func RepairStockSourceCacheSchema(ctx context.Context, db schemaDB) error {
	if db == nil {
		return fmt.Errorf("stocksourcecache.RepairStockSourceCacheSchema: nil db")
	}
	cols, err := stockSourceColumns(ctx, db)
	if err != nil {
		return err
	}
	if len(cols) == 0 {
		// The table does not exist yet; the cache-plane DDL creates it with
		// the current shape. Nothing to repair.
		return nil
	}
	if !cols["content_sha256"] {
		return ErrSchemaStale
	}

	var source string
	switch {
	case cols["legacy_file_md5"]:
		source = "legacy_file_md5"
	case cols["file_hash"]:
		source = "file_hash"
	}
	if source != "" {
		// Only copy values that look like a canonical SHA-256; anything else
		// is a legacy digest and must not masquerade as a content address.
		query := fmt.Sprintf(`UPDATE stock_source_cache
			SET content_sha256 = %s
			WHERE content_sha256 = ''
			  AND length(%s) = 64
			  AND %s NOT GLOB '*[^0-9A-Fa-f]*'`, source, source, source)
		if _, err := db.ExecContext(ctx, query); err != nil {
			return fmt.Errorf("stocksourcecache.RepairStockSourceCacheSchema: backfill from %s: %w", source, err)
		}
	}

	// Clear non-canonical values so the rows are invalidated at first use.
	if _, err := db.ExecContext(ctx, `UPDATE stock_source_cache
		SET content_sha256 = ''
		WHERE content_sha256 != ''
		  AND NOT (length(content_sha256) = 64 AND content_sha256 NOT GLOB '*[^0-9A-Fa-f]*')`); err != nil {
		return fmt.Errorf("stocksourcecache.RepairStockSourceCacheSchema: clear legacy hashes: %w", err)
	}
	return nil
}

func stockSourceColumns(ctx context.Context, db schemaDB) (map[string]bool, error) {
	rows, err := db.QueryContext(ctx, `PRAGMA table_info(stock_source_cache)`)
	if err != nil {
		if strings.Contains(err.Error(), "no such table") {
			return map[string]bool{}, nil
		}
		return nil, fmt.Errorf("stocksourcecache: read table info: %w", err)
	}
	defer func() { _ = rows.Close() }()
	cols := map[string]bool{}
	for rows.Next() {
		var (
			cid       int
			name      string
			typeName  string
			notNull   int
			dfltValue sql.NullString
			pk        int
		)
		if err := rows.Scan(&cid, &name, &typeName, &notNull, &dfltValue, &pk); err != nil {
			return nil, fmt.Errorf("stocksourcecache: scan table info: %w", err)
		}
		cols[name] = true
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("stocksourcecache: read table info: %w", err)
	}
	return cols, nil
}
