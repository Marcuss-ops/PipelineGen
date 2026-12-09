// Package media_test — media_repository_batch_test.go: the N→1 regression
// guard for the two multi-id hydration reads.
//
// GetAssetsByIDs and GetMany both used to be a `for id := range ids` loop over a
// single-id query, so a 40-asset hydration cost 40 round trips even though every
// row shares the same projection. The other live-PostgreSQL tests assert the
// RESULT; a regression back to the loop still returns the same rows, so only a
// statement count catches it.
//
// The guard requires the statement count to be independent of the batch size and
// pins the two behaviours that survive the rewrite: the caller's (deduped) order
// is rebuilt in memory, and the workspace/lifecycle predicates stay on the
// query. It is gated behind TEST_POSTGRES_DSN like the rest of this package and
// therefore SKIPS on a hermetic `go test ./...`.
package media_test

import (
	"context"
	"fmt"
	"testing"

	appsearch "github.com/Marcuss-ops/PipelineGen/internal/capabilities/assets/search"
	pgmedia "github.com/Marcuss-ops/PipelineGen/internal/platform/postgres/media"
)

// TestGetAssetsByIDsIsOneStatementAndKeepsOrder is the batch-read gate for the
// canonical record projection.
func TestGetAssetsByIDsIsOneStatementAndKeepsOrder(t *testing.T) {
	dsn, ok := requirePostgresDSN(t)
	if !ok {
		return
	}
	requireDestructiveTestDatabase(t)
	newMediaTestDB(t)

	counter := &statementCounter{}
	db := openCountingDB(t, dsn, counter)
	ctx := context.Background()

	const seeded = 40
	if _, err := db.ExecContext(ctx, fmt.Sprintf(`
		INSERT INTO media_assets (id, source, name, media_type, lifecycle_state, index_state)
		SELECT 'batch_' || g, 'internet_images', 'batch asset ' || g, 'image', 'ACTIVE', 'INDEXED'
		FROM generate_series(1, %d) g`, seeded)); err != nil {
		t.Fatalf("seed assets: %v", err)
	}

	searcher := pgmedia.NewMediaSearcher(db)

	// A scrambled request with a duplicate and a missing id is the shape the
	// hydration callers actually produce (ranked hits plus an unknown asset).
	requested := []string{
		"batch_7", "batch_3", "batch_39", "batch_3",
		"missing_asset", "batch_1", "batch_40", "batch_17",
	}

	counter.reset()
	records, err := searcher.GetAssetsByIDs(ctx, requested)
	if err != nil {
		t.Fatalf("GetAssetsByIDs: %v", err)
	}
	if got := counter.load(); got != 1 {
		t.Fatalf("GetAssetsByIDs issued %d statements for %d ids, want 1: the batch read must not fan out per id", got, len(requested))
	}

	wantOrder := []string{"batch_7", "batch_3", "batch_39", "batch_1", "batch_40", "batch_17"}
	if len(records) != len(wantOrder) {
		t.Fatalf("GetAssetsByIDs returned %d records, want %d", len(records), len(wantOrder))
	}
	for index, want := range wantOrder {
		if records[index].ID != want {
			t.Fatalf("record %d is %q, want %q: the result must follow the deduped request order", index, records[index].ID, want)
		}
		if records[index].Name == "" {
			t.Fatalf("record %q lost its name in the batch read", want)
		}
	}

	// One round trip is only useful if it also stays one round trip for a tiny
	// batch: assert the small case explicitly so a future "optimisation" cannot
	// reintroduce the loop for short lists.
	counter.reset()
	if _, err := searcher.GetAssetsByIDs(ctx, []string{"batch_1", "batch_2"}); err != nil {
		t.Fatalf("GetAssetsByIDs small batch: %v", err)
	}
	if got := counter.load(); got != 1 {
		t.Fatalf("GetAssetsByIDs issued %d statements for 2 ids, want 1", got)
	}
}

// TestGetManyIsOneStatementAndKeepsAuthorization pins the same N→1 contract on
// the workspace-scoped hydration used by the semantic backend, including the
// predicates that must NOT be lost in the rewrite.
func TestGetManyIsOneStatementAndKeepsAuthorization(t *testing.T) {
	dsn, ok := requirePostgresDSN(t)
	if !ok {
		return
	}
	requireDestructiveTestDatabase(t)
	newMediaTestDB(t)

	counter := &statementCounter{}
	db := openCountingDB(t, dsn, counter)
	ctx := context.Background()

	if _, err := db.ExecContext(ctx, `
		INSERT INTO media_assets (id, source, name, media_type, lifecycle_state, index_state, workspace_id, duration_ms, search_text) VALUES
			('ws_a_1', 'internet_images', 'a1', 'image', 'ACTIVE',    'INDEXED', 'ws-a', 1000, 'alpha one'),
			('ws_a_2', 'internet_images', 'a2', 'image', 'PUBLISHED', 'INDEXED', 'ws-a', 2000, 'alpha two'),
			('ws_a_3', 'internet_images', 'a3', 'image', 'ACTIVE',    'INDEXED', 'ws-a', 3000, 'alpha three'),
			('ws_a_hidden', 'internet_images', 'hidden', 'image', 'ARCHIVED', 'INDEXED', 'ws-a', 4000, 'alpha hidden'),
			('ws_b_1', 'internet_images', 'b1', 'image', 'ACTIVE',    'INDEXED', 'ws-b', 5000, 'beta one'),
			('ws_b_2', 'internet_images', 'b2', 'image', 'ACTIVE',    'INDEXED', 'ws-b', 6000, 'beta two')`); err != nil {
		t.Fatalf("seed assets: %v", err)
	}

	searcher := pgmedia.NewMediaSearcher(db)
	requested := []string{"ws_b_1", "ws_a_3", "ws_a_hidden", "ws_a_1", "missing", "ws_a_3", "ws_a_2"}

	counter.reset()
	assets, err := searcher.GetMany(ctx, appsearch.Actor{WorkspaceID: "ws-a"}, requested)
	if err != nil {
		t.Fatalf("GetMany: %v", err)
	}
	if got := counter.load(); got != 1 {
		t.Fatalf("GetMany issued %d statements for %d ids, want 1: hydration must not fan out per id", got, len(requested))
	}

	wantOrder := []string{"ws_a_3", "ws_a_1", "ws_a_2"}
	if len(assets) != len(wantOrder) {
		t.Fatalf("GetMany returned %d assets, want %d (%+v)", len(assets), len(wantOrder), assets)
	}
	for index, want := range wantOrder {
		if assets[index].ID != want {
			t.Fatalf("asset %d is %q, want %q: workspace, lifecycle and request order must be preserved", index, assets[index].ID, want)
		}
	}
	if assets[0].DurationMs != 3000 {
		t.Fatalf("asset ws_a_3 duration is %d ms, want 3000: the batch projection must scan every column", assets[0].DurationMs)
	}

	// The system scope has no workspace predicate and must still see ws-b.
	counter.reset()
	systemAssets, err := searcher.GetMany(ctx, appsearch.Actor{IsSystem: true}, []string{"ws_a_1", "ws_b_1"})
	if err != nil {
		t.Fatalf("GetMany system: %v", err)
	}
	if got := counter.load(); got != 1 {
		t.Fatalf("system GetMany issued %d statements for 2 ids, want 1", got)
	}
	if len(systemAssets) != 2 || systemAssets[0].ID != "ws_a_1" || systemAssets[1].ID != "ws_b_1" {
		t.Fatalf("system GetMany = %+v, want [ws_a_1 ws_b_1] in request order", systemAssets)
	}
}
