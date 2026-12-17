package media

import (
	"context"
	"database/sql"
	"fmt"
)

// FolderCatalogLeaf is one distinct folder_id observed in the media catalog
// with its best-known stored folder_path label.
type FolderCatalogLeaf struct {
	FolderID   string
	FolderPath string
}

// LoadFolderCatalogLeaves returns every folder_id referenced by media_assets
// with its stored folder_path label. Backfill commands use it to seed the
// authoritative media_folder_edges hierarchy without reading media_assets
// outside the Postgres media authority.
func LoadFolderCatalogLeaves(ctx context.Context, db *sql.DB) ([]FolderCatalogLeaf, error) {
	if db == nil {
		return nil, fmt.Errorf("postgres media: folder catalog reader not wired")
	}
	rows, err := db.QueryContext(ctx, `
		SELECT DISTINCT folder_id, COALESCE(MAX(folder_path), '')
		FROM media_assets WHERE folder_id <> '' GROUP BY folder_id ORDER BY folder_id`)
	if err != nil {
		return nil, fmt.Errorf("postgres media: catalog folder query: %w", err)
	}
	defer rows.Close()
	var out []FolderCatalogLeaf
	for rows.Next() {
		var leaf FolderCatalogLeaf
		if err := rows.Scan(&leaf.FolderID, &leaf.FolderPath); err != nil {
			return nil, fmt.Errorf("postgres media: scan catalog folder: %w", err)
		}
		out = append(out, leaf)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres media: read catalog folders: %w", err)
	}
	return out, nil
}
