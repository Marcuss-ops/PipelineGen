package mediareindex

import (
	"context"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"os"
	"time"

	"go.uber.org/zap"

	pgmedia "github.com/Marcuss-ops/PipelineGen/internal/platform/postgres/media"
)

// RunSearchText is the canonical search-text rebuild command.
func RunSearchText(args []string) int {
	fs := flag.NewFlagSet("search-text", flag.ContinueOnError)
	assetIDs := fs.String("asset-ids", "", "comma-separated media_assets.id values (required)")
	languages := fs.String("languages", DefaultIndexLanguages, "comma-separated index languages")
	dsnFlag := fs.String("dsn", "", "media PostgreSQL DSN (default: PIPELINEGEN_MEDIA_POSTGRES_DSN or --env-file)")
	envFile := fs.String("env-file", ".env", "env file to read the DSN from when the environment is unset")
	apply := fs.Bool("apply", false, "write the rebuilt search_text and enqueue the reindex")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	ids := SplitIDs(*assetIDs)
	if len(ids) == 0 {
		Fatal("--asset-ids is required")
	}

	dsn := ResolveDSN(*dsnFlag, *envFile)
	if dsn == "" {
		Fatal("media PostgreSQL DSN not found (use --dsn or PIPELINEGEN_MEDIA_POSTGRES_DSN)")
	}

	ctx, cancel := TimeoutContext(10 * time.Minute)
	defer cancel()
	db, err := OpenDB(ctx, dsn)
	if err != nil {
		Fatal("%v", err)
	}
	defer func() { _ = db.Close() }()

	rebuilder := pgmedia.NewSearchTextRebuilder(db, *languages).WithLogger(zap.NewNop())
	requester := pgmedia.NewReindexRequester(db)
	if requester == nil {
		Fatal("media reindex requester is not wired")
	}

	fmt.Printf("selected %d assets (apply=%v, languages=%s)\n", len(ids), *apply, *languages)
	changedCount, queuedCount, failed := 0, 0, 0
	for _, id := range ids {
		before, err := searchTextLen(ctx, db, id)
		if err != nil {
			failed++
			fmt.Fprintf(os.Stderr, "  %s: %v\n", id, err)
			continue
		}
		if !*apply {
			tracks, trackErr := currentTranscriptCount(ctx, db, id)
			if trackErr != nil {
				failed++
				fmt.Fprintf(os.Stderr, "  %s: %v\n", id, trackErr)
				continue
			}
			fmt.Printf("  %s search_text=%d current_transcripts=%d\n", id, before, tracks)
			continue
		}
		changed, err := rebuilder.Rebuild(ctx, id)
		if err != nil {
			failed++
			fmt.Fprintf(os.Stderr, "  %s: rebuild: %v\n", id, err)
			continue
		}
		after, err := searchTextLen(ctx, db, id)
		if err != nil {
			failed++
			fmt.Fprintf(os.Stderr, "  %s: %v\n", id, err)
			continue
		}
		queued := false
		if changed {
			changedCount++
			if err := requester.RequestIndex(ctx, id); err != nil {
				failed++
				fmt.Fprintf(os.Stderr, "  %s: reindex: %v\n", id, err)
				continue
			}
			queued = true
			queuedCount++
		}
		fmt.Printf("  %s changed=%v before=%d after=%d reindex_queued=%v\n", id, changed, before, after, queued)
	}
	return 0
}

func searchTextLen(ctx context.Context, db *sql.DB, id string) (int, error) {
	var n int
	if err := db.QueryRowContext(ctx, `SELECT length(COALESCE(search_text, '')) FROM media_assets WHERE id = $1`, id).Scan(&n); err != nil {
		if err == sql.ErrNoRows {
			return 0, fmt.Errorf("asset not found")
		}
		return 0, fmt.Errorf("read search_text: %w", err)
	}
	return n, nil
}

func currentTranscriptCount(ctx context.Context, db *sql.DB, id string) (int, error) {
	var n int
	if err := db.QueryRowContext(ctx, `
		SELECT count(*) FROM asset_text_tracks
		WHERE asset_id = $1 AND text_kind = 'transcript' AND status = 'READY' AND is_current = 1
	`, id).Scan(&n); err != nil {
		return 0, fmt.Errorf("count current transcripts: %w", err)
	}
	return n, nil
}

var _ = errors.New
var _ = os.Stdout
