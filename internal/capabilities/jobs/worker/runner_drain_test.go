package worker

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"go.uber.org/zap"

	jobs "github.com/Marcuss-ops/PipelineGen/internal/capabilities/jobs"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/jobs/shutdown"
	job "github.com/Marcuss-ops/PipelineGen/internal/kernel/job"
)

// drainBroker serves queued jobs one per Claim and counts how many claims the
// runner attempted after drain mode entered.
type drainBroker struct {
	mu      sync.Mutex
	claimed int
	lease   *jobs.Lease
}

func (b *drainBroker) RegisterWorker(context.Context, jobs.RegisterWorkerCommand) (*jobs.WorkerSession, error) {
	return nil, nil
}
func (b *drainBroker) Heartbeat(context.Context, jobs.HeartbeatCommand) error { return nil }
func (b *drainBroker) Claim(context.Context, jobs.ClaimCommand) (*jobs.Lease, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.claimed++
	if b.lease == nil {
		return nil, nil
	}
	lease := b.lease
	b.lease = nil
	return lease, nil
}
func (b *drainBroker) Renew(context.Context, jobs.RenewCommand) (*jobs.Lease, error) {
	return nil, nil
}
func (b *drainBroker) Progress(context.Context, jobs.ProgressCommand) error { return nil }
func (b *drainBroker) Complete(context.Context, jobs.CompleteCommand) error { return nil }
func (b *drainBroker) CompleteWithArtifacts(context.Context, jobs.CompleteWithArtifactsCommand) ([]string, error) {
	return nil, nil
}
func (b *drainBroker) Fail(context.Context, jobs.FailCommand) error { return nil }
func (b *drainBroker) IsCancelled(context.Context, string, string) (bool, error) {
	return false, nil
}

var _ jobs.Broker = (*drainBroker)(nil)

func (b *drainBroker) claimCount() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.claimed
}

// TestRunner_DrainStopsNewClaimsAndWaitsForActiveLease pins ticket #138: once
// drain mode enters the in-flight lease is allowed to finish (and renew), no
// further Claim is issued, the tracker records the drain outcome, and Run
// returns the typed ErrDrainNoNewClaims sentinel.
func TestRunner_DrainStopsNewClaimsAndWaitsForActiveLease(t *testing.T) {
	broker := &drainBroker{lease: &jobs.Lease{
		Job: &job.Job{
			ID: "drain-job-1", Type: "drain.test", Revision: 1, LeaseID: "lease-1",
		},
		LeaseID: "lease-1",
	}}
	reg := NewRegistry()
	started := make(chan struct{})
	release := make(chan struct{})
	if err := reg.Register("drain.test", job.Handler(func(ctx context.Context, _ *job.Job, _ *job.JobExecutionTools) (job.Result, error) {
		close(started)
		select {
		case <-release:
			return map[string]any{}, nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	})); err != nil {
		t.Fatalf("Register: %v", err)
	}
	ws, err := NewWorkspace(t.TempDir())
	if err != nil {
		t.Fatalf("NewWorkspace: %v", err)
	}
	drain := &shutdown.DrainMode{}
	tracker := shutdown.NewDrainTracker()
	runner := NewRunner(broker, reg, ws, nil, zap.NewNop(), "worker-1", "session-1", []string{"drain.test"}).
		SetRenewInterval(minRenewInterval).
		WithDrain(drain, tracker)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	runErr := make(chan error, 1)
	go func() { runErr <- runner.Run(ctx) }()

	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("handler never started")
	}
	drain.Enter("SIGTERM")
	// The in-flight lease must finish even though drain entered.
	close(release)
	select {
	case err := <-runErr:
		if !errors.Is(err, shutdown.ErrDrainNoNewClaims) {
			t.Fatalf("Run returned %v, want ErrDrainNoNewClaims", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Run did not exit after drain + in-flight lease completion")
	}
	if got := broker.claimCount(); got != 1 {
		t.Fatalf("Claim calls = %d, want 1 (no new claim during drain)", got)
	}
	total, succeeded, _, fenced := tracker.Counters()
	if total != 1 || succeeded != 1 || fenced != 0 {
		t.Fatalf("tracker counters total=%d succeeded=%d fenced=%d, want 1/1/0", total, succeeded, fenced)
	}
	results := tracker.Snapshot()
	if len(results) != 1 || results[0].JobID != "drain-job-1" || results[0].Token == 0 {
		t.Fatalf("drain results = %+v, want one record with a monotonic attempt token", results)
	}
}

// TestRunner_DrainReturnsImmediatelyWhenIdle pins the idle worker path: a
// worker that entered drain before/without a lease must not call Claim at all.
func TestRunner_DrainReturnsImmediatelyWhenIdle(t *testing.T) {
	broker := &drainBroker{}
	reg := NewRegistry()
	ws, err := NewWorkspace(t.TempDir())
	if err != nil {
		t.Fatalf("NewWorkspace: %v", err)
	}
	drain := &shutdown.DrainMode{}
	drain.Enter("SIGTERM")
	runner := NewRunner(broker, reg, ws, nil, zap.NewNop(), "worker-1", "session-1", nil).
		WithDrain(drain, shutdown.NewDrainTracker())
	err = runner.Run(context.Background())
	if !errors.Is(err, shutdown.ErrDrainNoNewClaims) {
		t.Fatalf("Run = %v, want ErrDrainNoNewClaims", err)
	}
	if got := broker.claimCount(); got != 0 {
		t.Fatalf("Claim calls = %d, want 0 when already drained", got)
	}
}
