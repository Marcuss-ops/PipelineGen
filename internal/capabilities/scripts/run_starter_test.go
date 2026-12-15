package scriptgeneration

import (
	"context"
	"strings"
	"sync"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func TestGenerationRunStarterFailRunOnPanic(t *testing.T) {
	repo := newInMemRunRepository()
	run := &GenerationRun{
		ID:           "run_panic",
		Status:       RunStatusRunning,
		CurrentStage: StageGeneratingSceneText,
	}
	if err := repo.Create(context.Background(), run); err != nil {
		t.Fatalf("create run: %v", err)
	}

	starter := &GenerationRunStarter{repo: repo}
	if err := starter.failRunOnPanic(run.ID, "boom"); err != nil {
		t.Fatalf("persist panic failure: %v", err)
	}

	got, err := repo.Get(context.Background(), run.ID)
	if err != nil {
		t.Fatalf("read run: %v", err)
	}
	if got.Status != RunStatusFailed {
		t.Fatalf("status = %q, want %q", got.Status, RunStatusFailed)
	}
	if got.FailedStage != StageGeneratingSceneText {
		t.Fatalf("failed stage = %q, want %q", got.FailedStage, StageGeneratingSceneText)
	}
	if got.ErrorCode != "RUNNER_PANIC" {
		t.Fatalf("error code = %q, want RUNNER_PANIC", got.ErrorCode)
	}
	if got.AttemptCount != 1 {
		t.Fatalf("attempt count = %d, want 1", got.AttemptCount)
	}
}

// episodeRunRepo is a minimal RunRepository that also answers
// GetByIdempotencyKey, so the starter's replay branch is exercised.
type episodeRunRepo struct {
	mu   sync.Mutex
	runs map[string]*GenerationRun
}

func (r *episodeRunRepo) Create(_ context.Context, run *GenerationRun) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	cp := *run
	r.runs[run.ID] = &cp
	return nil
}
func (r *episodeRunRepo) Get(_ context.Context, runID string) (*GenerationRun, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if run, ok := r.runs[runID]; ok {
		cp := *run
		return &cp, nil
	}
	return nil, nil
}
func (r *episodeRunRepo) GetByJobID(_ context.Context, _ string) (*GenerationRun, error) {
	return nil, nil
}
func (r *episodeRunRepo) UpdateStage(context.Context, string, RunStatus, Stage) error { return nil }
func (r *episodeRunRepo) FailRun(context.Context, FailRunInput) error                 { return nil }
func (r *episodeRunRepo) SavePartialResult(context.Context, string, *contract.GenerateResult) error {
	return nil
}
func (r *episodeRunRepo) GetByIdempotencyKey(_ context.Context, key string) (*GenerationRun, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, run := range r.runs {
		if run.Request.IdempotencyKey == key {
			cp := *run
			return &cp, nil
		}
	}
	return nil, nil
}

// Ticket 14: Start stamps the episode identity fields on the run, and a
// replay with the same idempotency key returns the existing run without
// creating a new one — and without a runner (nil runner path).
func TestGenerationRunStarterStampsEpisodeIdentityAndReplays(t *testing.T) {
	repo := &episodeRunRepo{runs: map[string]*GenerationRun{}}
	starter := NewGenerationRunStarterWithRepo(nil, repo)
	req := contract.GenerateRequest{
		Project:              "garlasco",
		GenerationItemID:     "ep01",
		EpisodeRevision:      "2",
		AttemptKind:          scriptpkg.AttemptKindEditorialRevision,
		AttemptNumber:        1,
		IdempotencyKey:       "ep_derived_key",
		IdempotencyKeySource: "episode",
	}
	run, err := starter.Start(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if run.EpisodeID != "garlasco:ep01" || run.EpisodeRevision != "2" || run.AttemptKind != scriptpkg.AttemptKindEditorialRevision || run.AttemptNumber != 1 || run.IdempotencyKeySource != "episode" {
		t.Fatalf("run identity = %+v", run)
	}
	if !strings.HasPrefix(run.ID, "run_") {
		t.Fatalf("run ID = %q", run.ID)
	}
	replayed, err := starter.Start(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if replayed.ID != run.ID {
		t.Fatalf("replay created a new run (%q) instead of reusing %q", replayed.ID, run.ID)
	}
	if len(repo.runs) != 1 {
		t.Fatalf("repo holds %d runs, want 1", len(repo.runs))
	}
}
