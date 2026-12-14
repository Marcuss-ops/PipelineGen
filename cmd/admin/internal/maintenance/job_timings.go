package maintenance

// job-timings answers "how long did the last N videos actually take?" from the
// same persisted run metrics that /api/jobs/:id/full reads. Before this command
// the answer was produced by grepping a chat transcript, which fabricated a
// multi-hour estimate while the real runs were ~4 minutes each (2026-12-09).

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/cmd/admin/internal/cli"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/performance"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	perfstore "github.com/Marcuss-ops/PipelineGen/internal/platform/sqlite/performance"
)

// RunJobTimings projects the phase durations of the most recent script jobs,
// optionally filtered by project, as an aggregate with median and p95 per phase.
//
//	admin job-timings --project albano-romina --last 10
//	admin job-timings --job-ids job_a,job_b --format json
func RunJobTimings(args []string) error {
	fs := flag.NewFlagSet("job-timings", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	project := fs.String("project", "", "Only script jobs whose jobs.project matches")
	last := fs.Int("last", 10, "How many of the most recent matching jobs to include (1-500)")
	jobIDs := fs.String("job-ids", "", "Comma-separated job IDs (overrides --project/--last)")
	format := fs.String("format", "text", "Output format: text (default) or json")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *last < 1 || *last > 500 {
		return fmt.Errorf("--last must be between 1 and 500")
	}
	switch *format {
	case "text", "json":
	default:
		return fmt.Errorf("--format must be \"text\" or \"json\"")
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

	// The performance source resolves the job type from the jobs database, so
	// it must receive that handle: passing the primary (media) database made
	// every lookup fail with `no job for id` even when the job existed. The
	// choice lives in cli.JobsDBForReport so every caller makes it the same way.
	jobsDB := cli.JobsDBForReport(dbSet)
	ids := cli.SplitBackfillCSV(*jobIDs)
	if len(ids) == 0 {
		ids, err = recentScriptJobIDs(context.Background(), jobsDB, *project, *last)
		if err != nil {
			return err
		}
	}
	if len(ids) == 0 {
		return errors.New("no script jobs matched; nothing to report")
	}

	src, err := perfstore.NewSource(jobsDB, dbSet.Observability.DB)
	if err != nil {
		return err
	}
	agg := performance.NewAggregator(src, performance.DefaultPhaseResolver{})
	report, err := agg.Compare(context.Background(), ids)
	if err != nil {
		return err
	}
	if *format == "text" {
		_, err = fmt.Fprint(os.Stdout, performance.RenderText(report))
		return err
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(report)
}

// recentScriptJobIDs selects the newest script.generate rows. The project
// column is authoritative: it is resolved at ingress and never re-derived from
// the payload, so a filter on it cannot drift from what the operator named.
func recentScriptJobIDs(ctx context.Context, db *sql.DB, project string, limit int) ([]string, error) {
	if db == nil {
		return nil, errors.New("jobs database is not open")
	}
	query := `SELECT id FROM jobs WHERE type = ?`
	args := []any{scriptpkg.TypeGenerate}
	if trimmed := strings.TrimSpace(project); trimmed != "" {
		query += ` AND project = ?`
		args = append(args, trimmed)
	}
	query += ` ORDER BY created_at DESC LIMIT ?`
	args = append(args, limit)
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list recent script jobs: %w", err)
	}
	defer func() { _ = rows.Close() }()
	ids := make([]string, 0, limit)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan recent script job: %w", err)
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}
