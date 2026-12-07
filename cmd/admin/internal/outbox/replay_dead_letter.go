// replay_dead_letter.go — requeue terminal media outbox events whose cause has
// been repaired.
//
// The media index worker deliberately treats `search_text is empty` as a
// TERMINAL error (retrying the embedding provider cannot create text), so the
// event lands in `dead_letter`. Nothing ever re-emits it after
// `repair-stock-metadata --apply` rebuilds the text: RequeueExpiredLeases only
// recovers expired leases, never terminal rows. The result measured on
// 2026-12-07 was 450 dead-letter `asset.index.requested` events over 441
// assets, 155 of which were still DISCOVERED.
//
// This command is the missing recovery step. It is deliberately narrow:
//   - only `dead_letter` rows are touched;
//   - only events whose asset NOW has a non-empty search_text are requeued;
//   - the rest stay dead_letter, so the pile keeps its operator signal instead
//     of being silently reset;
//   - requeue is idempotent (status/attempt_count/lease are reset, and a second
//     run finds zero eligible rows).
package outbox

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"go.uber.org/zap"

	"github.com/Marcuss-ops/PipelineGen/cmd/admin/internal/cli"
	"github.com/Marcuss-ops/PipelineGen/internal/app/wiring"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/event"
	pgmedia "github.com/Marcuss-ops/PipelineGen/internal/platform/postgres/media"
	timeutil "github.com/Marcuss-ops/PipelineGen/pkg/timeutil"
)

// replayDeps holds the parsed flags.
type replayDeps struct {
	Apply                   bool
	JSON                    bool
	EventType               string
	Limit                   int
	EnqueueDiscoveredImages bool
}

// parseReplayArgs parses the CLI flags. Only the canonical index-request event
// is supported today: the 6 clip.render delivery dead letters have a different
// owner and must not be blindly retried.
func parseReplayArgs(args []string) (replayDeps, error) {
	deps := replayDeps{EventType: event.AssetIndexRequested, Limit: 500}
	for _, a := range args {
		a = strings.TrimSpace(a)
		switch {
		case a == "--apply":
			deps.Apply = true
		case a == "--json":
			deps.JSON = true
		case a == "--enqueue-discovered-images":
			deps.EnqueueDiscoveredImages = true
		case strings.HasPrefix(a, "--event-type="):
			deps.EventType = strings.TrimSpace(strings.TrimPrefix(a, "--event-type="))
		case strings.HasPrefix(a, "--limit="):
			n, err := cli.ParsePositiveFlag(a, "--limit")
			if err != nil {
				return deps, err
			}
			if n < 1 {
				return deps, fmt.Errorf("--limit must be >= 1 (got %d)", n)
			}
			deps.Limit = n
		default:
			if strings.HasPrefix(a, "-") {
				return deps, fmt.Errorf("unknown flag: %s", a)
			}
		}
	}
	if deps.EventType != event.AssetIndexRequested {
		return deps, fmt.Errorf("--event-type=%s is not replayable here; only %s has a verified recovery path",
			deps.EventType, event.AssetIndexRequested)
	}
	if deps.Limit > 10000 {
		return deps, fmt.Errorf("--limit must be <= 10000 (got %d)", deps.Limit)
	}
	return deps, nil
}

// replayReport is the machine-readable outcome.
type replayReport struct {
	Mode                   string `json:"mode"`
	EventType              string `json:"event_type"`
	Candidates             int    `json:"candidates"`
	BlockedEmptyText       int    `json:"blocked_empty_search_text"`
	Requeued               int    `json:"requeued"`
	SkippedByClaim         int    `json:"skipped_by_concurrent_claim"`
	DiscoveredImages       int    `json:"discovered_images"`
	DiscoveredImagesQueued int    `json:"discovered_images_queued"`
	DiscoveredImagesFailed int    `json:"discovered_images_failed"`
}

// RunReplayDeadLetter is the entry point registered in cmd/admin/subcommands.go.
func RunReplayDeadLetter(args []string) error {
	cfg, log, cleanup, err := cli.AppLogger()
	if err != nil {
		return err
	}
	defer cleanup()

	deps, err := parseReplayArgs(args)
	if err != nil {
		return err
	}

	ctx := cli.CmdContext()
	root, _, rootCleanup, err := wiring.InitComposition(cfg, log)
	if err != nil {
		return fmt.Errorf("init composition: %w", err)
	}
	defer rootCleanup()
	if root == nil || root.MediaPostgres == nil {
		return fmt.Errorf("media PostgreSQL SSOT is not wired")
	}
	db := root.MediaPostgres

	report := replayReport{Mode: "dry-run", EventType: deps.EventType}
	if deps.Apply {
		report.Mode = "apply"
	}

	if err := countReplayCandidates(ctx, db, deps.EventType, &report); err != nil {
		return err
	}
	if deps.Apply && report.Candidates > 0 {
		requeued, err := requeueReplayCandidates(ctx, db, deps.EventType, deps.Limit)
		if err != nil {
			return err
		}
		report.Requeued = requeued
		report.SkippedByClaim = report.Candidates - requeued
	}
	if deps.EnqueueDiscoveredImages {
		total, queued, failed, err := enqueueDiscoveredImages(ctx, db, deps.Apply, deps.Limit)
		if err != nil {
			return err
		}
		report.DiscoveredImages = total
		report.DiscoveredImagesQueued = queued
		report.DiscoveredImagesFailed = failed
	}

	log.Info("outbox dead-letter replay finished",
		zap.Bool("apply", deps.Apply),
		zap.Int("candidates", report.Candidates),
		zap.Int("blocked_empty_search_text", report.BlockedEmptyText),
		zap.Int("requeued", report.Requeued))

	if deps.JSON {
		b, _ := json.MarshalIndent(report, "", "  ")
		fmt.Println(string(b))
		return nil
	}
	fmt.Printf("=== outbox-replay (%s): %s ===\n", report.Mode, report.EventType)
	fmt.Printf("  dead_letter eligible (search_text non-empty): %d\n", report.Candidates)
	fmt.Printf("  dead_letter blocked (asset missing or search_text empty): %d\n", report.BlockedEmptyText)
	if deps.EnqueueDiscoveredImages {
		fmt.Printf("  discovered images with text: %d (queued %d, failed %d)\n",
			report.DiscoveredImages, report.DiscoveredImagesQueued, report.DiscoveredImagesFailed)
	}
	if deps.Apply {
		fmt.Printf("  requeued: %d\n", report.Requeued)
		if report.SkippedByClaim > 0 {
			fmt.Printf("  skipped (claimed concurrently): %d\n", report.SkippedByClaim)
		}
	} else {
		fmt.Println("\nRe-run with --apply to requeue the eligible events.")
	}
	return nil
}

// countReplayCandidates measures both halves in one pass: recoverable events
// (asset text now present) and the ones that must stay terminal.
func countReplayCandidates(ctx context.Context, db *sql.DB, eventType string, report *replayReport) error {
	var eligible, blocked int
	err := db.QueryRowContext(ctx, `
		SELECT
		  count(*) FILTER (WHERE NULLIF(btrim(a.search_text), '') IS NOT NULL),
		  count(*) FILTER (WHERE NULLIF(btrim(a.search_text), '') IS NULL)
		FROM outbox_events o
		LEFT JOIN media_assets a ON a.id = o.aggregate_id
		WHERE o.status = 'dead_letter' AND o.event_type = $1
	`, eventType).Scan(&eligible, &blocked)
	if err != nil {
		return fmt.Errorf("count dead-letter replay candidates: %w", err)
	}
	report.Candidates = eligible
	report.BlockedEmptyText = blocked
	return nil
}

// enqueueDiscoveredImages emits a canonical asset.index.requested event for
// every image that was committed with a search surface but never indexed.
//
// These rows have no dead-letter row to replay (the legacy internet_images path
// never emitted an index event at all), so the repair would otherwise leave
// them permanently DISCOVERED. The enqueue goes through the canonical
// PostgreSQL ReindexRequester, which owns the envelope, the source-version
// fingerprint and the already-terminal re-key rule.
func enqueueDiscoveredImages(ctx context.Context, db *sql.DB, apply bool, limit int) (total, queued, failed int, err error) {
	rows, err := db.QueryContext(ctx, `
		SELECT id FROM media_assets
		WHERE index_state = 'DISCOVERED'
		  AND media_type = 'image'
		  AND NULLIF(btrim(search_text), '') IS NOT NULL
		  AND COALESCE(lifecycle_state, '') NOT IN ('DELETED', 'DELETE_PENDING', 'DRIVE_DELETE_PENDING')
		ORDER BY id
		LIMIT $1
	`, limit)
	if err != nil {
		return 0, 0, 0, fmt.Errorf("query discovered images: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return 0, 0, 0, fmt.Errorf("scan discovered image: %w", err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return 0, 0, 0, fmt.Errorf("iterate discovered images: %w", err)
	}
	total = len(ids)
	if !apply {
		return total, 0, 0, nil
	}
	requester := pgmedia.NewReindexRequester(db)
	if requester == nil {
		return total, 0, 0, fmt.Errorf("media reindex requester is not wired")
	}
	for _, id := range ids {
		if err := requester.RequestIndex(ctx, id); err != nil {
			failed++
			continue
		}
		queued++
	}
	return total, queued, failed, nil
}

// requeueReplayCandidates flips eligible dead letters back to pending under a
// single statement, so two concurrent replays cannot double-requeue: the
// second finds them already `pending`, outside the `dead_letter` predicate.
func requeueReplayCandidates(ctx context.Context, db *sql.DB, eventType string, limit int) (int, error) {
	now := timeutil.FormatRFC3339(time.Now())
	result, err := db.ExecContext(ctx, `
		WITH candidates AS (
			SELECT o.id
			FROM outbox_events o
			JOIN media_assets a ON a.id = o.aggregate_id
			WHERE o.status = 'dead_letter'
			  AND o.event_type = $1
			  AND NULLIF(btrim(a.search_text), '') IS NOT NULL
			ORDER BY o.id
			LIMIT $2
		)
		UPDATE outbox_events o
		SET status = 'pending',
		    attempt_count = 0,
		    last_error = '',
		    next_attempt_at = $3,
		    next_attempt_at_ts = NULLIF($3, '')::timestamptz,
		    worker_id = '',
		    lease_id = '',
		    lease_expiry = NULL,
		    lease_expiry_ts = NULL,
		    updated_at = $3,
		    updated_at_ts = NULLIF($3, '')::timestamptz
		FROM candidates c
		WHERE o.id = c.id
	`, eventType, limit, now)
	if err != nil {
		return 0, fmt.Errorf("requeue dead-letter events: %w", err)
	}
	n, err := result.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("requeue dead-letter events: rows affected: %w", err)
	}
	return int(n), nil
}
