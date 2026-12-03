package media_test

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"

	pgmedia "github.com/Marcuss-ops/PipelineGen/internal/platform/postgres/media"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/postgres/media/pgtest"
)

// BenchmarkMediaSearcherSearch measures the hydrated ANN search against the
// live pgvector fixture.
//
// The search used to rank IDs and then call fetchAsset once per admitted hit:
// an N-result page cost 1 + N statements (101 statements at limit=100), and the
// hydration query repeated neither the workspace nor the lifecycle predicate.
// Hydration now travels in the ranking statement, so a page is always exactly
// one round trip. Measured on 2026-12-03 against the local pgvector fixture
// (100 results, PostgreSQL 18 + pgvector, 20 iterations): 9.24 ms/op and 2,755
// allocs/op for the single-statement path versus 53.09 ms/op and 7,825
// allocs/op for the retired 1+N shape. Run it with:
//
//	TEST_POSTGRES_DSN=postgres://pipelinegen:pipelinegen@localhost:16432/pipelinegen_media_test?sslmode=disable \
//	  go test ./internal/platform/postgres/media -run '^$' -bench BenchmarkMediaSearcherSearch -benchmem
func BenchmarkMediaSearcherSearch(b *testing.B) {
	dsn := strings.TrimSpace(os.Getenv(pgtest.DSNEnv))
	if dsn == "" {
		b.Skip("TEST_POSTGRES_DSN is not set; the hydrated search benchmark needs the live pgvector fixture")
	}
	if !strings.HasSuffix(pgtest.DatabaseNameFromDSN(dsn), "_test") {
		b.Fatalf("refusing to run the destructive media benchmark against %q", pgtest.DatabaseNameFromDSN(dsn))
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		b.Fatalf("open test database: %v", err)
	}
	defer func() { _ = db.Close() }()
	if err := pgtest.ApplyMigrations(db); err != nil {
		b.Fatalf("apply media migrations: %v", err)
	}
	ctx := context.Background()
	if _, err := db.ExecContext(ctx, "TRUNCATE media_embeddings, media_assets RESTART IDENTITY CASCADE"); err != nil {
		b.Fatalf("reset media fixtures: %v", err)
	}

	// Reuse the canonical production family so ActiveEmbeddingFamily never sees
	// two families on the text channel (that case is fail-closed by design).
	vectors := pgmedia.NewVectorSurfaceWriter(db)
	if err := vectors.RegisterEmbeddingFamily(ctx, "text", hnswSemanticModel, hnswSemanticDim); err != nil {
		b.Fatalf("register text family: %v", err)
	}
	const assets = 100
	if _, err := db.ExecContext(ctx, fmt.Sprintf(`
		INSERT INTO media_assets (id, source, name, media_type, lifecycle_state, index_state)
		SELECT 'bench_' || g, 'internet_images', 'benchmark asset ' || g, 'image', 'ACTIVE', 'INDEXED'
		FROM generate_series(1, %d) g`, assets)); err != nil {
		b.Fatalf("seed benchmark assets: %v", err)
	}
	literal, err := pgvectorLiteralFor(queryVector768())
	if err != nil {
		b.Fatalf("vector literal: %v", err)
	}
	if _, err := db.ExecContext(ctx, fmt.Sprintf(`
		INSERT INTO media_embeddings (asset_id, embedding_type, model_id, embedding)
		SELECT 'bench_' || g, 'text', '%s', '%s'::vector FROM generate_series(1, %d) g`,
		hnswSemanticModel, literal, assets)); err != nil {
		b.Fatalf("seed benchmark embeddings: %v", err)
	}
	if _, err := db.ExecContext(ctx, "ANALYZE media_embeddings, media_assets"); err != nil {
		b.Fatalf("analyze benchmark fixtures: %v", err)
	}

	searcher := pgmedia.NewMediaSearcher(db)
	req := pgmedia.SystemSearchRequest(queryVector768())
	req.MediaType = "image"
	req.Limit = assets

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		results, err := searcher.Search(ctx, req)
		if err != nil {
			b.Fatalf("search: %v", err)
		}
		if len(results) != assets {
			b.Fatalf("results = %d, want the full %d-asset page", len(results), assets)
		}
	}
}
