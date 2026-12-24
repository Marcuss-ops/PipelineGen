package folderhierarchy

import (
	"context"
	"database/sql"

	pgmedia "github.com/Marcuss-ops/PipelineGen/internal/platform/postgres/media"
)

// PGCatalog adapts the PostgreSQL media catalog to the Catalog port.
type PGCatalog struct{ DB *sql.DB }

// Leaves implements Catalog.
func (c PGCatalog) Leaves(ctx context.Context) ([]CatalogLeaf, error) {
	leaves, err := pgmedia.LoadFolderCatalogLeaves(ctx, c.DB)
	if err != nil {
		return nil, err
	}
	out := make([]CatalogLeaf, 0, len(leaves))
	for _, l := range leaves {
		out = append(out, CatalogLeaf{FolderID: l.FolderID, FolderPath: l.FolderPath})
	}
	return out, nil
}

// SubtreeIDs implements Catalog.
func (c PGCatalog) SubtreeIDs(ctx context.Context, root string) ([]string, error) {
	return pgmedia.FolderSubtreeIDs(ctx, c.DB, root)
}

// PGWriter adapts UpsertFolderEdge to the Writer port.
type PGWriter struct{ DB *sql.DB }

// UpsertEdge implements Writer.
func (w PGWriter) UpsertEdge(ctx context.Context, e EdgePreview, n ResolvedNode) error {
	return pgmedia.UpsertFolderEdge(ctx, w.DB, pgmedia.FolderEdge{
		FolderID: e.FolderID, ParentID: e.ParentID, Name: n.Name,
		Path: e.Path, Trashed: n.Trashed,
	})
}
