// prune_dead_embeddings.go — remove pgvector rows that belong to retired assets.
//
// Deletion is soft (lifecycle_state/index_state=DELETED), so the FK cascade
// from media_assets never fires. Measured 2026-12-07: 12.810 of 38.085
// media_embeddings rows (33,6%) pointed at assets whose index_state is DELETED.
// The search filters them out, but HNSW still walks those nodes on every query.
//
// This is derived data with a one-way action, so the command is dry-run by
// default and batches the delete.
package maintenance

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"

	"go.uber.org/zap"

	"github.com/Marcuss-ops/PipelineGen/cmd/admin/internal/cli"
	"github.com/Marcuss-ops/PipelineGen/internal/app/wiring"
)

type pruneEmbeddingsDeps struct {
	Apply bool
	JSON  bool
	Batch int
}

func parsePruneEmbeddingsArgs(args []string) (pruneEmbeddingsDeps, error) {
	deps := pruneEmbeddingsDeps{Batch: 5000}
	for _, a := range args {
		a = strings.TrimSpace(a)
		switch {
		case a == "--apply":
			deps.Apply = true
		case a == "--json":
			deps.JSON = true
		case strings.HasPrefix(a, "--batch="):
			n, err := cli.ParsePositiveFlag(a, "--batch")
			if err != nil {
				return deps, err
			}
			if n < 1 {
				return deps, fmt.Errorf("--batch must be >= 1 (got %d)", n)
			}
			deps.Batch = n
		default:
			if strings.HasPrefix(a, "-") {
				return deps, fmt.Errorf("unknown flag: %s", a)
			}
		}
	}
	if deps.Batch > 50000 {
		return deps, fmt.Errorf("--batch must be <= 50000 (got %d)", deps.Batch)
	}
	return deps, nil
}

type pruneEmbeddingsReport struct {
	Mode           string `json:"mode"`
	DeadVectors    int    `json:"dead_vectors"`
	DeletedVectors int    `json:"deleted_vectors"`
	Batches        int    `json:"batches"`
}

// RunPruneDeadEmbeddings is the entry point registered in
// cmd/admin/subcommands.go.
func RunPruneDeadEmbeddings(args []string) error {
	cfg, log, cleanup, err := cli.AppLogger()
	if err != nil {
		return err
	}
	defer cleanup()

	deps, err := parsePruneEmbeddingsArgs(args)
	if err != nil {
		return err
	}

	ctx := cli.CmdContext()
	root, _, rootCleanup, err := wiring.InitComposition(cfg, log)
	if err != nil {
		return fmt.Errorf("init composition: %w", err)
	}
	defer rootCleanup()
	if root == nil || root.MediaPostgres == nil {
		return fmt.Errorf("media PostgreSQL SSOT is not wired")
	}
	db := root.MediaPostgres

	report := pruneEmbeddingsReport{Mode: "dry-run"}
	if deps.Apply {
		report.Mode = "apply"
	}

	if err := db.QueryRowContext(ctx, `
		SELECT count(*)
		FROM media_embeddings e
		JOIN media_assets a ON a.id = e.asset_id
		WHERE a.index_state = 'DELETED'
	`).Scan(&report.DeadVectors); err != nil {
		return fmt.Errorf("count dead embeddings: %w", err)
	}

	if deps.Apply {
		for report.DeadVectors > report.DeletedVectors {
			batch, err := pruneDeadEmbeddingBatch(ctx, db, deps.Batch)
			if err != nil {
				return err
			}
			if batch == 0 {
				break
			}
			report.DeletedVectors += batch
			report.Batches++
		}
	}

	log.Info("media embeddings prune finished",
		zap.Bool("apply", deps.Apply),
		zap.Int("dead_vectors", report.DeadVectors),
		zap.Int("deleted_vectors", report.DeletedVectors))

	if deps.JSON {
		b, _ := json.MarshalIndent(report, "", "  ")
		fmt.Println(string(b))
		return nil
	}
	fmt.Printf("=== media-embeddings-prune (%s) ===\n", report.Mode)
	fmt.Printf("  vectors on DELETED assets: %d\n", report.DeadVectors)
	if deps.Apply {
		fmt.Printf("  deleted: %d in %d batch(es)\n", report.DeletedVectors, report.Batches)
	} else {
		fmt.Println("\nRe-run with --apply to delete the derived vectors.")
	}
	return nil
}

// pruneDeadEmbeddingBatch deletes one bounded batch. Re-running after a crash
// simply picks up whatever is still joined to a DELETED asset, so no cursor is
// needed.
func pruneDeadEmbeddingBatch(ctx context.Context, db *sql.DB, batch int) (int, error) {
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
		return 0, fmt.Errorf("prune dead embeddings batch: %w", err)
	}
	n, err := result.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("prune dead embeddings batch: rows affected: %w", err)
	}
	return int(n), nil
}
