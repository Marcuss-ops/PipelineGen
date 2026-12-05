// Command rebuild_search_text recomposes media_assets.search_text for a list
// of asset ids through the canonical pgmedia.SearchTextRebuilder, then
// enqueues the canonical asset.index.requested event so PostgresIndexWorker
// re-embeds the new document.
//
// It exists for the repair case the materializer cannot serve: an asset whose
// source transcript is quarantined (is_current = 0) has no materializable
// source, so Materialize fails before its search-text rebuild step and the
// stale text stays in the column and in the pgvector embedding. The rebuilder
// composes from the CURRENT READY tracks only, so the quarantined transcript
// is dropped while title/summary/hook/topics are preserved.
//
// The write goes through the canonical rebuilder (sole owner of the column),
// never through ad-hoc SQL, and the reindex uses the same ReindexRequester as
// scripts/ops/reindex_media_assets.
package main

import (
	"bufio"
	"context"
	"database/sql"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"go.uber.org/zap"

	pgmedia "github.com/Marcuss-ops/PipelineGen/internal/platform/postgres/media"
)

// defaultIndexLanguages mirrors the enabled multilingual set in config.yaml.
// With no current transcript tracks the filter is inert; it is passed so the
// composition matches the indexing path when tracks do exist.
const defaultIndexLanguages = "it,en,pl,ru,de,es,pt-BR,fr,tr,id"

func main() {
	assetIDs := flag.String("asset-ids", "", "comma-separated media_assets.id values (required)")
	languages := flag.String("languages", defaultIndexLanguages, "comma-separated index languages")
	dsnFlag := flag.String("dsn", "", "media PostgreSQL DSN (default: PIPELINEGEN_MEDIA_POSTGRES_DSN or --env-file)")
	envFile := flag.String("env-file", ".env", "env file to read the DSN from when the environment is unset")
	apply := flag.Bool("apply", false, "write the rebuilt search_text and enqueue the reindex")
	flag.Parse()

	ids := splitIDs(*assetIDs)
	if len(ids) == 0 {
		fatal("--asset-ids is required")
	}

	dsn := strings.TrimSpace(*dsnFlag)
	if dsn == "" {
		dsn = strings.TrimSpace(os.Getenv("PIPELINEGEN_MEDIA_POSTGRES_DSN"))
	}
	if dsn == "" {
		dsn = readEnvValue(*envFile, "PIPELINEGEN_MEDIA_POSTGRES_DSN")
	}
	if dsn == "" {
		fatal("media PostgreSQL DSN not found (use --dsn or PIPELINEGEN_MEDIA_POSTGRES_DSN)")
	}

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		fatal("open media postgres: %v", err)
	}
	defer func() { _ = db.Close() }()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		fatal("ping media postgres: %v", err)
	}

	rebuilder := pgmedia.NewSearchTextRebuilder(db, *languages).WithLogger(zap.NewNop())
	requester := pgmedia.NewReindexRequester(db)
	if requester == nil {
		fatal("media reindex requester is not wired")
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
	fmt.Printf("done: changed=%d reindex_queued=%d failed=%d\n", changedCount, queuedCount, failed)
	if failed > 0 {
		os.Exit(1)
	}
}

func splitIDs(raw string) []string {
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

func readEnvValue(path, key string) string {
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

func fatal(format string, args ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
	os.Exit(2)
}
