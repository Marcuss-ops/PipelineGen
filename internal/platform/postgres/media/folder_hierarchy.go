package media

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

// FolderEdge is one Drive folder node in the stable ID->parent-ID hierarchy
// (migration 022). Path/Name are readable labels only; membership queries
// follow folder_id edges.
type FolderEdge struct {
	FolderID string
	ParentID string
	Name     string
	Path     string
	Trashed  bool
}

type sqlExecer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// upsertFolderEdgeSQL is idempotent and never erases a known parent/path with
// an empty write (a clip commit knows the leaf's authorized parent but not the
// grandparent; the backfill owns ancestors).
const upsertFolderEdgeSQL = `
	INSERT INTO media_folder_edges (folder_id, parent_id, name, path, trashed, updated_at_ts)
	VALUES ($1, $2, $3, $4, $5, now())
	ON CONFLICT (folder_id) DO UPDATE SET
		parent_id = CASE WHEN EXCLUDED.parent_id <> '' THEN EXCLUDED.parent_id ELSE media_folder_edges.parent_id END,
		name = CASE WHEN EXCLUDED.name <> '' THEN EXCLUDED.name ELSE media_folder_edges.name END,
		path = CASE WHEN EXCLUDED.path <> '' THEN EXCLUDED.path ELSE media_folder_edges.path END,
		trashed = EXCLUDED.trashed,
		updated_at_ts = now()`

// UpsertFolderEdgeTx writes one hierarchy edge inside the caller transaction.
func UpsertFolderEdgeTx(ctx context.Context, exec sqlExecer, edge FolderEdge) error {
	if exec == nil {
		return errors.New("postgres media: folder edge writer not wired")
	}
	edge.FolderID = strings.TrimSpace(edge.FolderID)
	edge.ParentID = strings.TrimSpace(edge.ParentID)
	if edge.FolderID == "" {
		return errors.New("postgres media: folder_id is required")
	}
	if _, err := exec.ExecContext(ctx, upsertFolderEdgeSQL,
		edge.FolderID, edge.ParentID, edge.Name, edge.Path, edge.Trashed); err != nil {
		return fmt.Errorf("postgres media: upsert folder edge %q: %w", edge.FolderID, err)
	}
	return nil
}

// UpsertFolderEdge writes one hierarchy edge through the canonical DB writer.
func UpsertFolderEdge(ctx context.Context, db *sql.DB, edge FolderEdge) error {
	if db == nil {
		return errors.New("postgres media: folder edge writer not wired")
	}
	return UpsertFolderEdgeTx(ctx, db, edge)
}

// UpsertFolderEdgeTx is the committer-bound method used by clip commits.
func (c *PostgresMediaCommitter) UpsertFolderEdgeTx(ctx context.Context, tx sqlExecer, edge FolderEdge) error {
	return UpsertFolderEdgeTx(ctx, tx, edge)
}

// UpsertClipDriveEdges records the materialized leaf and its authorized parent
// from the clip commit. The parent row keeps any already-known ancestor.
func UpsertClipDriveEdgesTx(ctx context.Context, exec sqlExecer, leafID, parentID, path string) error {
	leafID = strings.TrimSpace(leafID)
	parentID = strings.TrimSpace(parentID)
	if leafID == "" {
		return nil
	}
	if parentID != "" && parentID != leafID {
		if err := UpsertFolderEdgeTx(ctx, exec, FolderEdge{
			FolderID: parentID, ParentID: "", Path: parentNameFromPath(path),
		}); err != nil {
			return err
		}
	}
	return UpsertFolderEdgeTx(ctx, exec, FolderEdge{
		FolderID: leafID, ParentID: parentID, Path: strings.TrimSpace(path),
	})
}

func parentNameFromPath(path string) string {
	p := strings.Trim(strings.TrimSpace(path), "/")
	if p == "" || !strings.Contains(p, "/") {
		return ""
	}
	parts := strings.Split(p, "/")
	return parts[len(parts)-2]
}

// ListFolderEdges returns every stored hierarchy edge ordered by folder id.
func ListFolderEdges(ctx context.Context, db *sql.DB) ([]FolderEdge, error) {
	if db == nil {
		return nil, errors.New("postgres media: folder edge reader not wired")
	}
	rows, err := db.QueryContext(ctx, `
		SELECT folder_id, parent_id, name, path, trashed
		FROM media_folder_edges ORDER BY folder_id`)
	if err != nil {
		return nil, fmt.Errorf("postgres media: list folder edges: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []FolderEdge
	for rows.Next() {
		var e FolderEdge
		if err := rows.Scan(&e.FolderID, &e.ParentID, &e.Name, &e.Path, &e.Trashed); err != nil {
			return nil, fmt.Errorf("postgres media: scan folder edge: %w", err)
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// FolderSubtreeIDs returns the root plus every descendant folder id following
// parent_id edges. The recursive CTE uses UNION (deduplicating) plus an
// explicit cycle guard so a malformed cyclic hierarchy terminates.
func FolderSubtreeIDs(ctx context.Context, db *sql.DB, rootID string) ([]string, error) {
	if db == nil {
		return nil, errors.New("postgres media: folder edge reader not wired")
	}
	rootID = strings.TrimSpace(rootID)
	if rootID == "" {
		return nil, errors.New("postgres media: root folder id is required")
	}
	rows, err := db.QueryContext(ctx, `
		WITH RECURSIVE folder_tree(folder_id) AS (
			SELECT $1::text
			UNION
			SELECT e.folder_id
			FROM media_folder_edges e
			JOIN folder_tree t ON e.parent_id = t.folder_id
			WHERE e.trashed = FALSE
			  AND e.folder_id <> t.folder_id
			  AND e.folder_id <> e.parent_id
		)
		SELECT folder_id FROM folder_tree ORDER BY folder_id`, rootID)
	if err != nil {
		return nil, fmt.Errorf("postgres media: folder subtree %q: %w", rootID, err)
	}
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}
