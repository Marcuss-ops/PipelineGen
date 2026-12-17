package media_test

import (
	"context"
	"strings"
	"testing"

	pgmedia "github.com/Marcuss-ops/PipelineGen/internal/platform/postgres/media"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/postgres/media/pgtest"
)

func TestFolderHierarchyEdgesAndSubtreeLive(t *testing.T) {
	db := pgtest.NewTruncatedDB(t)
	ctx := context.Background()
	// root -> child -> grandchild, plus an unrelated sibling branch
	for _, edge := range []pgmedia.FolderEdge{
		{FolderID: "root", ParentID: "", Path: "Clips"},
		{FolderID: "child", ParentID: "root", Path: "Clips/Tema"},
		{FolderID: "grandchild", ParentID: "child", Path: "Clips/Tema/batch"},
		{FolderID: "other", ParentID: "elsewhere", Path: "Other"},
	} {
		if err := pgmedia.UpsertFolderEdge(ctx, db, edge); err != nil {
			t.Fatalf("upsert %+v: %v", edge, err)
		}
	}
	// re-upserting with empty parent/path keeps the known ancestor
	if err := pgmedia.UpsertFolderEdge(ctx, db, pgmedia.FolderEdge{FolderID: "child", ParentID: "", Path: ""}); err != nil {
		t.Fatal(err)
	}
	ids, err := pgmedia.FolderSubtreeIDs(ctx, db, "root")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"child", "grandchild", "root"}
	if strings.Join(ids, ",") != strings.Join(want, ",") {
		t.Fatalf("subtree = %v, want %v", ids, want)
	}

	// UpsertClipDriveEdgesTx records authorized parent + leaf in one call
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := pgmedia.UpsertClipDriveEdgesTx(ctx, tx, "batch-2", "root", "20261217-clips-vid"); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	ids, err = pgmedia.FolderSubtreeIDs(ctx, db, "root")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, id := range ids {
		if id == "batch-2" {
			found = true
		}
	}
	if !found {
		t.Fatalf("batch-2 leaf not in root subtree: %v", ids)
	}
	edges, err := pgmedia.ListFolderEdges(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	if len(edges) < 5 {
		t.Fatalf("edges = %+v", edges)
	}
}
