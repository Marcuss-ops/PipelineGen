// Package media — embedding_prune.go (ticket 05, 2026-12-07): the maintenance
// reads/writes on media_embeddings that operator tooling needs.
//
// Deletion is soft (lifecycle_state/index_state=DELETED), so the FK cascade
// from media_assets never fires and a retired asset keeps its pgvector rows.
// Measured 2026-12-07: 12.810 of 38.085 media_embeddings rows (33,6%) pointed
// at assets whose index_state is DELETED. The ANN query filters them out, but
// HNSW still walks those nodes on every search.
//
// Why the SQL lives here instead of in cmd/admin: media_assets and
// media_embeddings are PostgreSQL-owned, and percheck_sqlite_media_reader_ban
// forbids a NEW reader of media_assets outside this package. The COUNT below
// binds no parameter, so it has no $N placeholder for the gate's dialect
// discriminator to see — keeping the statement in the PostgreSQL media package
// is what makes the engine part of the path instead of a guess.
package media

import (
	"context"
	"database/sql"
	"fmt"
)

// CountEmbeddingsOnDeletedAssets returns how many vectors still point at an
// asset whose index_state is DELETED. It is the dry-run number the operator
// sees before deleting anything.
func CountEmbeddingsOnDeletedAssets(ctx context.Context, db *sql.DB) (int, error) {
	if db == nil {
		return 0, fmt.Errorf("media embeddings prune: nil PostgreSQL handle")
	}
	var count int
	if err := db.QueryRowContext(ctx, `
		SELECT count(*)
		FROM media_embeddings e
		JOIN media_assets a ON a.id = e.asset_id
		WHERE a.index_state = 'DELETED'
	`).Scan(&count); err != nil {
		return 0, fmt.Errorf("count embeddings on DELETED assets: %w", err)
	}
	return count, nil
}

// PruneEmbeddingsOnDeletedAssets deletes one bounded batch and returns how many
// rows it removed. Re-running after a crash simply picks up whatever is still
// joined to a DELETED asset, so no cursor or checkpoint is needed.
func PruneEmbeddingsOnDeletedAssets(ctx context.Context, db *sql.DB, batch int) (int, error) {
	if db == nil {
		return 0, fmt.Errorf("media embeddings prune: nil PostgreSQL handle")
	}
	if batch < 1 {
		return 0, fmt.Errorf("media embeddings prune: batch must be >= 1 (got %d)", batch)
	}
	result, err := db.ExecContext(ctx, `
		WITH doomed AS (
			SELECT e.asset_id
			FROM media_embeddings e
			JOIN media_assets a ON a.id = e.asset_id
			WHERE a.index_state = 'DELETED'
			LIMIT $1
		)
		DELETE FROM media_embeddings e
		USING doomed d
		WHERE e.asset_id = d.asset_id
	`, batch)
	if err != nil {
		return 0, fmt.Errorf("prune embeddings on DELETED assets: %w", err)
	}
	removed, err := result.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("prune embeddings on DELETED assets: rows affected: %w", err)
	}
	return int(removed), nil
}
