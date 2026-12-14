package stockbatches_test

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	_ "github.com/mattn/go-sqlite3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/assets/providers/stock/stockpipeline"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/sqlite"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/sqlite/stockbatches"
)

// TestRepository_MarkArtifactPublishedRetriesBusy is the ticket
// stock-db-locked-20261213 regression: a second writer holds the SQLite write
// lock when the publish write runs. The UPDATE must retry and succeed, leaving
// exactly one PUBLISHED row.
func TestRepository_MarkArtifactPublishedRetriesBusy(t *testing.T) {
	path := filepath.Join(t.TempDir(), "stock.db")
	owner, err := sql.Open("sqlite3", path+"?_busy_timeout=0&_journal_mode=WAL")
	require.NoError(t, err)
	t.Cleanup(func() { _ = owner.Close() })
	_, err = owner.Exec(migration162Schema)
	require.NoError(t, err)

	repo := stockbatches.NewRepository(owner)
	ctx := context.Background()
	require.NoError(t, repo.CreateBatch(ctx, &stockpipeline.StockBatch{ID: "batch-1", Status: stockpipeline.BatchStatePlanned}))
	require.NoError(t, repo.CreateGroup(ctx, &stockpipeline.StockBatchGroup{ID: "group-1", BatchID: "batch-1", Status: stockpipeline.GroupStatePlanned}))
	require.NoError(t, repo.CreateArtifact(ctx, &stockpipeline.StockArtifact{
		ID: "artifact-1", BatchID: "batch-1", GroupID: "group-1", Ordinal: 1,
		ArtifactKey: "clip_001", SourceURL: "https://example.com/source",
		StartSec: 1, EndSec: 5, ExpectedDurationMs: 4000, ActualDurationMs: 4000,
		LocalPath: "/tmp/clip_001.mp4", SHA256: "deadbeef",
		Status: stockpipeline.ArtifactStatePlanned,
	}))
	require.NoError(t, repo.MarkArtifactExtracting(ctx, "artifact-1"))
	require.NoError(t, repo.MarkArtifactExtracted(ctx, "artifact-1", "/tmp/clip_001.mp4", "deadbeef", 4000))

	// A second handle takes the write lock and keeps it for 150 ms: the first
	// MarkArtifactPublished attempt is refused, the retry after 100 ms wins.
	holder, err := sql.Open("sqlite3", path+"?_busy_timeout=0&_journal_mode=WAL")
	require.NoError(t, err)
	t.Cleanup(func() { _ = holder.Close() })
	tx, err := holder.Begin()
	require.NoError(t, err)
	_, err = tx.Exec(`INSERT INTO stock_batches (id, status) VALUES ('locker', 'PLANNED')`)
	require.NoError(t, err)
	go func() {
		time.Sleep(150 * time.Millisecond)
		_ = tx.Commit()
	}()

	start := time.Now()
	err = repo.MarkArtifactPublished(ctx, "artifact-1", "drive-1", "folder-1", "https://drive.example/1")
	require.NoError(t, err, "the publish write must survive a transient lock")
	if elapsed := time.Since(start); elapsed < 90*time.Millisecond {
		t.Fatalf("publish returned after %s: no retry happened", elapsed)
	}

	got, err := repo.GetArtifact(ctx, "artifact-1")
	require.NoError(t, err)
	assert.Equal(t, stockpipeline.ArtifactStatePublished, got.Status)
	assert.Equal(t, "drive-1", got.DriveFileID)
}

// TestIsBusyPredicate pins the predicate: only lock contention is retryable.
func TestIsBusyPredicate(t *testing.T) {
	assert.True(t, sqlite.IsBusy(errString("database is locked")))
	assert.True(t, sqlite.IsBusy(errString("SQLITE_BUSY (5)")))
	assert.False(t, sqlite.IsBusy(nil))
	assert.False(t, sqlite.IsBusy(errString("no such table: stock_artifacts")))
}

type errString string

func (e errString) Error() string { return string(e) }
