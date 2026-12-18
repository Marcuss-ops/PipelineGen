package maintenance

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/Marcuss-ops/PipelineGen/cmd/admin/internal/cli"
	perfstore "github.com/Marcuss-ops/PipelineGen/internal/platform/sqlite/performance"
)

// RunFailureDenominators prints the read-only #145 failure, EN-only cost, and
// measured GPU-bandwidth report from canonical job-attempt/observability rows.
func RunFailureDenominators(args []string) error {
	fs := flag.NewFlagSet("failure-denominators", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	jobType := fs.String("job-type", "", "Optional exact job type filter")
	sinceRaw := fs.String("since", "", "Optional inclusive RFC3339 timestamp")
	untilRaw := fs.String("until", "", "Optional inclusive RFC3339 timestamp")
	limit := fs.Int("limit", 0, "Optional maximum attempt rows (0 means all)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *limit < 0 {
		return fmt.Errorf("--limit must be >= 0")
	}
	parseTime := func(name, raw string) (time.Time, error) {
		if raw == "" {
			return time.Time{}, nil
		}
		value, err := time.Parse(time.RFC3339Nano, raw)
		if err != nil {
			return time.Time{}, fmt.Errorf("--%s must be RFC3339: %w", name, err)
		}
		return value.UTC(), nil
	}
	since, err := parseTime("since", *sinceRaw)
	if err != nil {
		return err
	}
	until, err := parseTime("until", *untilRaw)
	if err != nil {
		return err
	}
	if !since.IsZero() && !until.IsZero() && until.Before(since) {
		return fmt.Errorf("--until must be >= --since")
	}
	cfg, log, cleanup, err := cli.AppLogger()
	if err != nil {
		return err
	}
	defer cleanup()
	dbSet, err := cli.OpenDatabaseSet(cfg, log)
	if err != nil {
		return fmt.Errorf("open database set: %w", err)
	}
	defer func() { _ = dbSet.Close() }()
	source, err := perfstore.NewSource(cli.JobsDBForReport(dbSet), dbSet.Observability.DB)
	if err != nil {
		return err
	}
	report, err := source.FailureDenominators(context.Background(), perfstore.FailureDenominatorFilter{
		JobType: *jobType, Since: since, Until: until, Limit: *limit,
	})
	if err != nil {
		return err
	}
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	return encoder.Encode(report)
}
