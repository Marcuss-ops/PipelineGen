package sqlite

import (
	"testing"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

func TestWarnOnGapsAggregatesAndLogsOncePerDirectory(t *testing.T) {
	dir := t.TempDir()
	migrations := []migrationFile{
		{version: 1, filename: "001_first.sql"},
		{version: 3, filename: "003_third.sql"},
		{version: 6, filename: "006_sixth.sql"},
	}
	core, logs := observer.New(zapcore.WarnLevel)
	logger := zap.New(core)

	warnOnGaps(dir, migrations, logger)
	warnOnGaps(dir, migrations, logger)

	entries := logs.FilterMessage("migration version gap detected").All()
	if len(entries) != 1 {
		t.Fatalf("gap warnings = %d, want 1 (deduped per directory, aggregated gaps)", len(entries))
	}
	fields := entries[0].ContextMap()
	if fields["gap_count"] != int64(2) {
		t.Fatalf("gap_count = %v, want 2", fields["gap_count"])
	}
}
