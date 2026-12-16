package maintenance

import (
	"context"
	"errors"
	"testing"
	"time"

	"go.uber.org/zap"

	assets "github.com/Marcuss-ops/PipelineGen/internal/capabilities/assets"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/assets/ports"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/config"
	storage "github.com/Marcuss-ops/PipelineGen/internal/platform/sqlite"
	imagesregistry "github.com/Marcuss-ops/PipelineGen/internal/platform/sqlite/assets/imagesregistry"
)

type vacuumFakeRepo struct {
	apiDeleted      int64
	incrementalErr  error
	incrementalCall int
	fullVacuumCall  int
	checkpointCall  int
}

func (f *vacuumFakeRepo) DeleteOldAPIRequests(context.Context, int) (int64, error) {
	return f.apiDeleted, nil
}
func (f *vacuumFakeRepo) WALCheckpoint(context.Context, string) error {
	f.checkpointCall++
	return nil
}
func (f *vacuumFakeRepo) IncrementalVacuum(context.Context, int) error {
	f.incrementalCall++
	return f.incrementalErr
}
func (f *vacuumFakeRepo) FullVacuum(context.Context) error {
	f.fullVacuumCall++
	return nil
}
func (f *vacuumFakeRepo) ScanLocalOrphans(context.Context, int) ([]ports.LocalOrphanCandidate, error) {
	return nil, nil
}
func (f *vacuumFakeRepo) ScanDriveOrphans(context.Context, int) ([]ports.DriveOrphanCandidate, error) {
	return nil, nil
}
func (f *vacuumFakeRepo) MarkLocalOrphan(context.Context, string, time.Time) error { return nil }
func (f *vacuumFakeRepo) MarkDriveOrphan(context.Context, string, time.Time) error { return nil }

var _ assets.MaintenanceRepository = (*vacuumFakeRepo)(nil)

func newVacuumTestService() *Service {
	return &Service{
		cfg: &config.Config{Jobs: config.JobsConfig{RetentionDays: 30}},
		log: zap.NewNop(),
	}
}

// Ticket 09 (risoluzione-20261216): with auto_vacuum=0 the repository returns
// ErrIncrementalVacuumUnsupported and the cleanup path must fall back to a
// full VACUUM instead of logging a no-op incremental vacuum.
func TestRunDBOptimizeFallsBackToFullVacuum(t *testing.T) {
	repo := &vacuumFakeRepo{incrementalErr: imagesregistry.ErrIncrementalVacuumUnsupported}
	svc := newVacuumTestService()
	results := map[string]any{}

	svc.runDBOptimize(context.Background(), 0, repo, results)

	if repo.incrementalCall != 1 {
		t.Fatalf("IncrementalVacuum calls = %d, want 1", repo.incrementalCall)
	}
	if repo.fullVacuumCall != 1 {
		t.Fatalf("FullVacuum calls = %d, want 1 fallback", repo.fullVacuumCall)
	}
	if repo.checkpointCall != 1 {
		t.Fatalf("WALCheckpoint calls = %d, want 1", repo.checkpointCall)
	}
}

// Ticket 09 follow-up: ApplyRetentionPlan already vacuumed the DB and no new
// api_requests rows were deleted, so the second full VACUUM must be skipped.
func TestRunDBOptimizeSkipsSecondVacuumAfterRetention(t *testing.T) {
	repo := &vacuumFakeRepo{incrementalErr: errors.New("must not be called")}
	svc := newVacuumTestService()
	results := map[string]any{
		"retention_db_0": &storage.RetentionResult{Name: "system.cleanup", Vacuumed: true},
	}

	svc.runDBOptimize(context.Background(), 0, repo, results)

	if repo.incrementalCall != 0 {
		t.Fatalf("IncrementalVacuum calls = %d, want 0 when retention already vacuumed", repo.incrementalCall)
	}
	if repo.fullVacuumCall != 0 {
		t.Fatalf("FullVacuum calls = %d, want 0 when retention already vacuumed", repo.fullVacuumCall)
	}
	_ = assets.MaintenanceRepository(repo)
}
