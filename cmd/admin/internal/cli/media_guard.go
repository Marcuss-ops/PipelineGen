package cli

import (
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/platform/config"
)

var (
	ErrMediaPostgresDisabled = errors.New("media PostgreSQL is disabled; maintenance commands refuse to run")
	ErrMediaPostgresDSNEmpty = errors.New("media PostgreSQL DSN is empty")
)

// RequireMediaPostgres is the application-level companion to
// scripts/with-velox-media-env. It prevents a caller who invokes bin/admin
// directly from silently reading the SQLite mirror while the server writes
// the PostgreSQL media SSOT.
func RequireMediaPostgres(cfg *config.Config) error {
	if cfg == nil {
		return ErrMediaPostgresDisabled
	}
	if !cfg.MediaPostgreSQL.Enabled {
		return ErrMediaPostgresDisabled
	}
	if strings.TrimSpace(cfg.MediaPostgreSQL.DSN) == "" {
		return ErrMediaPostgresDSNEmpty
	}
	return nil
}

// MediaBackendStatusLine prints the selected backend without credentials.
// Only the DSN host is exposed; passwords, query strings and paths are hidden.
func MediaBackendStatusLine(cfg *config.Config) string {
	if cfg == nil || !cfg.MediaPostgreSQL.Enabled {
		return "media backend: sqlite — maintenance refuses to run"
	}
	if strings.TrimSpace(cfg.MediaPostgreSQL.DSN) == "" {
		return "media backend: postgres (DSN missing) — maintenance refuses to run"
	}
	host := "configured"
	if parsed, err := url.Parse(cfg.MediaPostgreSQL.DSN); err == nil && parsed.Host != "" {
		host = parsed.Host
	}
	return fmt.Sprintf("media backend: postgres\nDSN host: %s\nenabled: true\ncanonical writer: postgres.MediaCommitter", host)
}
