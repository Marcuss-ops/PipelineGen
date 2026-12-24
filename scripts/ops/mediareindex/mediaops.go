// Package mediareindex holds the shared implementation of the canonical
// media-index maintenance commands (AC-09, 2026-12-24): search-text rebuild
// and index-request enqueue. The two historical entry points are thin
// wrappers around this package.
package mediareindex

import (
	"bufio"
	"context"
	"database/sql"
	"fmt"
	"os"
	"strings"
	"time"
)

// DefaultIndexLanguages mirrors the enabled multilingual set in config.yaml.
const DefaultIndexLanguages = "it,en,pl,ru,de,es,pt-BR,fr,tr,id"

// ReadEnvValue reads KEY=value from an env file, returning "" when absent.
func ReadEnvValue(path, key string) string {
	file, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer func() { _ = file.Close() }()
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if !strings.HasPrefix(line, key+"=") {
			continue
		}
		value := strings.TrimPrefix(line, key+"=")
		value = strings.Trim(value, `"'`)
		return strings.TrimSpace(value)
	}
	return ""
}

// ResolveDSN resolves the media DSN from the flag, then the environment, then
// the env file.
func ResolveDSN(flagValue, envFile string) string {
	dsn := strings.TrimSpace(flagValue)
	if dsn == "" {
		dsn = strings.TrimSpace(os.Getenv("PIPELINEGEN_MEDIA_POSTGRES_DSN"))
	}
	if dsn == "" {
		dsn = ReadEnvValue(envFile, "PIPELINEGEN_MEDIA_POSTGRES_DSN")
	}
	return dsn
}

// OpenDB opens and pings the media PostgreSQL handle with a bounded timeout.
func OpenDB(ctx context.Context, dsn string) (*sql.DB, error) {
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, fmt.Errorf("open media postgres: %w", err)
	}
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ping media postgres: %w", err)
	}
	return db, nil
}

// SplitIDs splits a comma-separated id list, trimming and de-duplicating.
func SplitIDs(raw string) []string {
	seen := map[string]struct{}{}
	out := make([]string, 0, 16)
	for _, p := range strings.Split(raw, ",") {
		id := strings.TrimSpace(p)
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

// Fatal writes to stderr and exits with the historical exit code 2.
func Fatal(format string, args ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
	os.Exit(2)
}

// TimeoutContext returns a context bounded by the historical per-command
// timeout.
func TimeoutContext(d time.Duration) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), d)
}
