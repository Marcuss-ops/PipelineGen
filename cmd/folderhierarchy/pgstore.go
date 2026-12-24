package main

import (
	"context"
	"database/sql"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/adminmedia/folderhierarchy"
	pgmedia "github.com/Marcuss-ops/PipelineGen/internal/platform/postgres/media"
)

// pgCatalog adapts the PostgreSQL media catalog to the folderhierarchy.Catalog port.
type pgCatalog struct{ DB *sql.DB }

// Leaves implements Catalog.
func (c pgCatalog) Leaves(ctx context.Context) ([]folderhierarchy.CatalogLeaf, error) {
	leaves, err := pgmedia.LoadFolderCatalogLeaves(ctx, c.DB)
	if err != nil {
		return nil, err
	}
	out := make([]folderhierarchy.CatalogLeaf, 0, len(leaves))
	for _, l := range leaves {
		out = append(out, folderhierarchy.CatalogLeaf{FolderID: l.FolderID, FolderPath: l.FolderPath})
	}
	return out, nil
}

// SubtreeIDs implements Catalog.
func (c pgCatalog) SubtreeIDs(ctx context.Context, root string) ([]string, error) {
	return pgmedia.FolderSubtreeIDs(ctx, c.DB, root)
}

// pgWriter adapts UpsertFolderEdge to the folderhierarchy.Writer port.
type pgWriter struct{ DB *sql.DB }

// UpsertEdge implements Writer.
func (w pgWriter) UpsertEdge(ctx context.Context, e folderhierarchy.EdgePreview, n folderhierarchy.ResolvedNode) error {
	return pgmedia.UpsertFolderEdge(ctx, w.DB, pgmedia.FolderEdge{
		FolderID: e.FolderID, ParentID: e.ParentID, Name: n.Name,
		Path: e.Path, Trashed: n.Trashed,
	})
}
