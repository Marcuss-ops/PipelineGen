// Package media — media_searcher_statement_count_test.go: the N+1 regression
// guard for the hydrated media search.
//
// The production searcher used to rank with one statement and then call
// fetchAsset once per admitted hit, so a page of N results cost 1 + N
// statements and the per-hit query repeated neither the workspace nor the
// lifecycle predicate. The other live-PostgreSQL tests assert that the RESULT is
// correct; a regression back to per-hit hydration would still return the same
// page, so only a statement count catches it.
//
// This guard counts every statement the pgx connection issues during one search
// and requires the count to be INDEPENDENT of the page size: a two-hit page and
// a hundred-hit page must cost the same number of round trips. A page that
// grows by one statement per hit (the retired 1 + N shape) fails here even
// though every row is correct.
//
// It is gated behind TEST_POSTGRES_DSN (see pgtest) and therefore SKIPS — never
// fakes availability — on a hermetic `go test ./...`. The CI job
// `postgres-media` in .github/workflows/ci.yml runs it against
// pgvector/pgvector:pg18, the same image pin as
// docker-compose.test-postgres.yml. See
// docs/tickets/2026-12-03-baseline-audit-closure/05-POSTGRES-GUARD.md.
package media_test

import (
	"context"
	"database/sql"
	"fmt"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"

	pgmedia "github.com/Marcuss-ops/PipelineGen/internal/platform/postgres/media"
)

// mediaStatementsPerPageMax is the ceiling for one search page: the family
// resolution, the vector-type registration, the HNSW window SET LOCAL and the
// hydrated ranking statement. It is a sanity bound, not the regression
// assertion: the assertion below is that the count does not grow with the page.
const mediaStatementsPerPageMax = 6

// statementCounter counts every statement pgx sends on a connection handle.
// TraceQueryStart fires once per Query, QueryRow and Exec, including a cached
// prepared statement's execution, so the count is the real number of round
// trips and not an inference from the SQL text.
type statementCounter struct {
	mu    sync.Mutex
	count int
}

// Compile-time assertion: the counter is a pgx QueryTracer.
var _ pgx.QueryTracer = (*statementCounter)(nil)

func (c *statementCounter) TraceQueryStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryStartData) context.Context {
	c.mu.Lock()
	c.count++
	c.mu.Unlock()
	return ctx
}

func (c *statementCounter) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

func (c *statementCounter) reset() {
	c.mu.Lock()
	c.count = 0
	c.mu.Unlock()
}

func (c *statementCounter) load() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.count
}

// openCountingDB opens the test DSN with a pgx tracer attached, so every
// statement issued through this handle is counted exactly once. It is a
// test-only seam: the production searcher keeps taking a plain *sql.DB.
func openCountingDB(t *testing.T, dsn string, counter *statementCounter) *sql.DB {
	t.Helper()
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		t.Fatalf("parse pgx config: %v", err)
	}
	cfg.Tracer = counter
	db := stdlib.OpenDB(*cfg)
	t.Cleanup(func() { _ = db.Close() })
	return db
}

// TestMediaSearcherStatementsDoNotScaleWithPageSize is the N+1 gate: the
// statement count of a search must be the same for every page size, because the
// hydration travels in the ranking statement.
func TestMediaSearcherStatementsDoNotScaleWithPageSize(t *testing.T) {
	dsn, ok := requirePostgresDSN(t)
	if !ok {
		return
	}
	requireDestructiveTestDatabase(t)
	// applyMigrations and truncate through the shared fixture, then open the
	// counting handle on the same already-migrated test database.
	newMediaTestDB(t)

	counter := &statementCounter{}
	db := openCountingDB(t, dsn, counter)
	ctx := context.Background()

	const seededAssets = 100
	if _, err := db.ExecContext(ctx, fmt.Sprintf(`
		INSERT INTO media_assets (id, source, name, media_type, lifecycle_state, index_state)
		SELECT 'nplus1_' || g, 'internet_images', 'statement-count asset ' || g, 'image', 'ACTIVE', 'INDEXED'
		FROM generate_series(1, %d) g`, seededAssets)); err != nil {
		t.Fatalf("seed assets: %v", err)
	}
	vectors := pgmedia.NewVectorSurfaceWriter(db)
	if err := vectors.RegisterEmbeddingFamily(ctx, "text", hnswSemanticModel, hnswSemanticDim); err != nil {
		t.Fatalf("register text family: %v", err)
	}
	literal, err := pgvectorLiteralFor(queryVector768())
	if err != nil {
		t.Fatalf("vector literal: %v", err)
	}
	if _, err := db.ExecContext(ctx, fmt.Sprintf(`
		INSERT INTO media_embeddings (asset_id, embedding_type, model_id, embedding)
		SELECT 'nplus1_' || g, 'text', '%s', '%s'::vector FROM generate_series(1, %d) g`,
		hnswSemanticModel, literal, seededAssets)); err != nil {
		t.Fatalf("seed embeddings: %v", err)
	}
	if _, err := db.ExecContext(ctx, "ANALYZE media_embeddings, media_assets"); err != nil {
		t.Fatalf("analyze fixtures: %v", err)
	}

	searcher := pgmedia.NewMediaSearcher(db)
	statementsFor := func(pageSize int) int {
		t.Helper()
		req := pgmedia.SystemSearchRequest(queryVector768())
		req.MediaType = "image"
		req.Limit = pageSize
		counter.reset()
		results, err := searcher.Search(ctx, req)
		if err != nil {
			t.Fatalf("search with limit=%d: %v", pageSize, err)
		}
		if len(results) != pageSize {
			t.Fatalf("limit=%d returned %d results, want the full page", pageSize, len(results))
		}
		return counter.load()
	}

	smallPage := statementsFor(2)
	largePage := statementsFor(seededAssets)

	if largePage != smallPage {
		t.Fatalf("a search page costs %d statements at limit=2 but %d at limit=%d: "+
			"hydration is fanning out per hit (1 + N) instead of travelling in the ranking statement",
			smallPage, largePage, seededAssets)
	}
	if largePage > mediaStatementsPerPageMax {
		t.Fatalf("a %d-result search page costs %d statements, want at most %d: "+
			"the search must resolve the family and rank the page in a single round trip",
			seededAssets, largePage, mediaStatementsPerPageMax)
	}
}
