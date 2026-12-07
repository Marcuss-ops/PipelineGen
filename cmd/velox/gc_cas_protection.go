package main

// gc_cas_protection.go — the unarchived-image gate of `velox gc --include-cas`.
//
// Why (ticket 01, 2026-12-07): the Google Drive copy of a reusable entity image
// is now written by the media outbox worker, AFTER script.generate has already
// finished. Between the image being committed and its archive event completing,
// the CAS object is the only copy of those bytes. `velox gc --include-cas`
// deletes CAS objects by age alone, so a sweep in that window would destroy the
// very images the archive is about to upload — the failure mode this ticket
// exists to prevent.
//
// The set comes from the media SSOT (internal/platform/postgres/media), the
// same database the archive worker writes its projection to. There is no marker
// file and no second store: one authority decides what "not archived yet" means.
//
// A missing or unreachable media database is NOT treated as "nothing to
// protect": the caller disables the CAS sweep and reports why. Deleting bytes
// that could not be inspected is worse than a delayed cleanup.

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"strings"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib" // register the "pgx" database/sql driver

	"github.com/Marcuss-ops/PipelineGen/internal/platform/postgres/mediaops"
)

// gcProtectionDSNEnv is the canonical media-PostgreSQL DSN variable
// (config.Storage.MediaPostgres). `--media-dsn` overrides it for one run.
const gcProtectionDSNEnv = "PIPELINEGEN_MEDIA_POSTGRES_DSN"

// protectedCASContentAddresses loads the content addresses the CAS sweep must
// keep. It returns an error — never an empty set — when protection cannot be
// established, so the caller fails closed.
func protectedCASContentAddresses(fs *flagSet) (map[string]bool, error) {
	dsn := strings.TrimSpace(fs.get("media-dsn", ""))
	if dsn == "" {
		dsn = strings.TrimSpace(os.Getenv(gcProtectionDSNEnv))
	}
	if dsn == "" {
		return nil, fmt.Errorf("media PostgreSQL DSN is not configured (set %s or --media-dsn); refusing to sweep the CAS while images may be unarchived", gcProtectionDSNEnv)
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, fmt.Errorf("open media PostgreSQL: %w", err)
	}
	defer func() { _ = db.Close() }()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		return nil, fmt.Errorf("reach media PostgreSQL: %w", err)
	}
	return mediaops.ProtectedImageContentAddresses(ctx, db)
}
