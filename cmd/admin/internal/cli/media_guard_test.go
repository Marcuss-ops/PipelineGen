package cli

import (
	"errors"
	"strings"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/platform/config"
)

func TestRequireMediaPostgresFailClosed(t *testing.T) {
	if !errors.Is(RequireMediaPostgres(nil), ErrMediaPostgresDisabled) {
		t.Fatal("nil config must be rejected")
	}
	if !errors.Is(RequireMediaPostgres(&config.Config{}), ErrMediaPostgresDisabled) {
		t.Fatal("disabled media postgres must be rejected")
	}
	enabledNoDSN := &config.Config{MediaPostgreSQL: config.PostgreSQLMediaConfig{Enabled: true}}
	if !errors.Is(RequireMediaPostgres(enabledNoDSN), ErrMediaPostgresDSNEmpty) {
		t.Fatal("enabled postgres without DSN must be rejected")
	}
	valid := &config.Config{MediaPostgreSQL: config.PostgreSQLMediaConfig{
		Enabled: true, DSN: "postgres://db.internal:5432/media",
	}}
	if err := RequireMediaPostgres(valid); err != nil {
		t.Fatalf("valid config rejected: %v", err)
	}
}

func TestMediaBackendStatusLineRedactsCredentials(t *testing.T) {
	cfg := &config.Config{MediaPostgreSQL: config.PostgreSQLMediaConfig{
		Enabled: true, DSN: "postgres://db.internal:5432/media?sslmode=disable",
	}}
	line := MediaBackendStatusLine(cfg)
	if strings.Contains(line, "sslmode") || strings.Contains(line, "/media") {
		t.Fatalf("status line leaked DSN details: %s", line)
	}
	if !strings.Contains(line, "db.internal:5432") {
		t.Fatalf("host missing: %s", line)
	}
}

func TestMediaBackendStatusLineDisabled(t *testing.T) {
	line := MediaBackendStatusLine(&config.Config{})
	if !strings.Contains(line, "sqlite") || !strings.Contains(line, "refuses") {
		t.Fatalf("unexpected disabled status: %s", line)
	}
}
