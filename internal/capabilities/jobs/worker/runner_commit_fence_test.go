package worker

import (
	"context"
	"errors"
	"math"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	jobs "github.com/Marcuss-ops/PipelineGen/internal/capabilities/jobs"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/jobs/shutdown"
	job "github.com/Marcuss-ops/PipelineGen/internal/kernel/job"
)

// commitFenceBroker pins the terminal write itself, not just the helper: a
// fenced attempt must never reach Broker.Complete.
type commitFenceBroker struct {
	drainBroker
	completes atomic.Int32
}

func (b *commitFenceBroker) Complete(context.Context, jobs.CompleteCommand) error {
	b.completes.Add(1)
	return nil
}

func newCommitFenceRunner(t *testing.T, broker *commitFenceBroker, gate fencedCommitGate) *Runner {
	t.Helper()
	broker.lease = &jobs.Lease{
		Job:     &job.Job{ID: "fence-job", Type: "fence.test", Revision: 1, LeaseID: "lease-fence"},
		LeaseID: "lease-fence",
	}
	reg := NewRegistry()
	require.NoError(t, reg.Register("fence.test", job.Handler(func(context.Context, *job.Job, *job.JobExecutionTools) (job.Result, error) {
		return map[string]any{"ok": true}, nil
	})))
	ws, err := NewWorkspace(t.TempDir())
	require.NoError(t, err)
	return NewRunner(broker, reg, ws, nil, zap.NewNop(), "worker-1", "session-1", []string{"fence.test"}).
		SetRenewInterval(minRenewInterval).
		WithFencedCommitter(gate)
}

func TestTerminalCommitIsFencedByNewerOwner(t *testing.T) {
	broker := &commitFenceBroker{}
	gate := shutdown.NewFencedCommitter()
	// Simulate a newer owner that already published this job's manifest.
	require.True(t, gate.Accept("fence-job", math.MaxInt64, "newer-owner"))
	runner := newCommitFenceRunner(t, broker, gate)

	err := runner.runLease(context.Background(), broker.lease)
	require.ErrorIs(t, err, shutdown.ErrFenced)
	require.Zero(t, broker.completes.Load(), "fenced attempt must not call Broker.Complete")
}

func TestTerminalCommitRunsWithUnclaimedFence(t *testing.T) {
	broker := &commitFenceBroker{}
	runner := newCommitFenceRunner(t, broker, shutdown.NewFencedCommitter())

	require.NoError(t, runner.runLease(context.Background(), broker.lease))
	require.EqualValues(t, 1, broker.completes.Load(), "owning attempt must publish exactly once")
}

// A stale owner's earlier accepted commit must not fence the valid resume:
// the monotonic comparator lets the newer attempt token win.
func TestTerminalCommitAllowsResumeAfterStaleOwner(t *testing.T) {
	broker := &commitFenceBroker{}
	gate := shutdown.NewFencedCommitter()
	require.True(t, gate.Accept("fence-job", 1, "stale-owner"))
	runner := newCommitFenceRunner(t, broker, gate)

	require.NoError(t, runner.runLease(context.Background(), broker.lease))
	require.EqualValues(t, 1, broker.completes.Load(), "resumed owner must still publish")
}

func TestTerminalCommitHelperIsIdempotentAndLegacySafe(t *testing.T) {
	legacy := &Runner{}
	require.NoError(t, legacy.authorizeTerminalCommit("job", 1, []byte("payload")))

	runner := &Runner{commitGate: shutdown.NewFencedCommitter()}
	payload := []byte(`{"status":"SUCCEEDED"}`)
	require.NoError(t, runner.authorizeTerminalCommit("job", 3, payload))
	require.NoError(t, runner.authorizeTerminalCommit("job", 3, payload))
	require.True(t, errors.Is(runner.authorizeTerminalCommit("job", 2, payload), shutdown.ErrFenced))
	require.True(t, errors.Is(runner.authorizeTerminalCommit("job", 3, []byte("other")), shutdown.ErrFenced))
}
