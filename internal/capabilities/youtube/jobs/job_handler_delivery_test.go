package jobs

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	jobtools "github.com/Marcuss-ops/PipelineGen/internal/capabilities/jobs"
	youtubetypes "github.com/Marcuss-ops/PipelineGen/internal/capabilities/youtube/dto"
	job "github.com/Marcuss-ops/PipelineGen/internal/kernel/job"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

type barrierExtractor struct {
	summary *youtubetypes.DeliverySummary
}

func (b *barrierExtractor) Extract(context.Context, *youtubetypes.ExtractRequest) (*youtubetypes.ExtractResponse, error) {
	return &youtubetypes.ExtractResponse{
		OK:    true,
		Stats: &youtubetypes.ExtractStats{Requested: 1, Processed: 1},
		Items: []youtubetypes.ExtractItem{{ID: "asset-1", Status: "processed"}},
	}, nil
}

func (b *barrierExtractor) AwaitDelivery(context.Context, []string, bool, time.Duration) (*youtubetypes.DeliverySummary, error) {
	return b.summary, nil
}

func TestHandleJob_DeliveryBarrierWaitsForTerminal(t *testing.T) {
	t.Setenv("VELOX_CLIPS_DELIVERY_TIMEOUT", "1")
	h := NewJobHandler(&barrierExtractor{summary: &youtubetypes.DeliverySummary{
		Drive:    youtubetypes.DriveDeliveryCounts{Uploaded: 1, Required: true},
		Index:    youtubetypes.IndexDeliveryCounts{Indexed: 1, Required: true},
		Terminal: true,
	}}, zap.NewNop())
	payload, _ := json.Marshal(map[string]any{"url": "https://www.youtube.com/watch?v=abc12345678"})

	res, err := h.HandleJob(context.Background(), &job.Job{ID: "job-delivery-ok", Payload: payload}, &jobtools.JobTools{})
	require.NoError(t, err)
	require.Contains(t, res, "delivery")
}

func TestHandleJob_DeliveryTimeoutIsNotSuccess(t *testing.T) {
	t.Setenv("VELOX_CLIPS_DELIVERY_TIMEOUT", "1")
	h := NewJobHandler(&barrierExtractor{summary: &youtubetypes.DeliverySummary{
		Drive:    youtubetypes.DriveDeliveryCounts{Pending: 1, Required: true},
		Index:    youtubetypes.IndexDeliveryCounts{Pending: 1, Required: true},
		Terminal: false,
	}}, zap.NewNop())
	payload, _ := json.Marshal(map[string]any{"url": "https://www.youtube.com/watch?v=abc12345678"})

	res, err := h.HandleJob(context.Background(), &job.Job{ID: "job-delivery-timeout", Payload: payload}, &jobtools.JobTools{})
	require.Error(t, err)
	require.True(t, strings.Contains(err.Error(), "delivery_timeout"))
	require.Equal(t, "delivery_timeout", res["failure_class"])
}

func TestCLipsDeliveryTimeout_DefaultAndDisable(t *testing.T) {
	t.Setenv("VELOX_CLIPS_DELIVERY_TIMEOUT", "")
	require.Equal(t, 15*time.Minute, clipsDeliveryTimeout())
	t.Setenv("VELOX_CLIPS_DELIVERY_TIMEOUT", "0")
	require.Equal(t, time.Duration(0), clipsDeliveryTimeout())
}

// deferredExtractor implements the deferred-delivery capability probe and
// records the barrier timeout the handler asked for.
type deferredExtractor struct {
	barrierExtractor
	deferred    bool
	lastTimeout time.Duration
}

func (d *deferredExtractor) DeferredDriveDelivery() bool { return d.deferred }

func (d *deferredExtractor) AwaitDelivery(ctx context.Context, ids []string, driveRequired bool, timeout time.Duration) (*youtubetypes.DeliverySummary, error) {
	d.lastTimeout = timeout
	return d.summary, nil
}

// Deferred mode must not hold the extraction worker on the barrier: the
// handler takes one snapshot (timeout 0) and returns a non-terminal job
// deferral while the outbox finishes the upload (ticket #135).
func TestHandleJob_DeferredDeliveryReturnsNonTerminalDeferral(t *testing.T) {
	t.Setenv("VELOX_CLIPS_DELIVERY_TIMEOUT", "900")
	t.Setenv("VELOX_CLIPS_DELIVERY_DEFER_SECONDS", "30")
	svc := &deferredExtractor{
		deferred: true,
		barrierExtractor: barrierExtractor{summary: &youtubetypes.DeliverySummary{
			Drive:    youtubetypes.DriveDeliveryCounts{Pending: 1, Required: true},
			Index:    youtubetypes.IndexDeliveryCounts{Indexed: 1, Required: true},
			Terminal: false,
		}},
	}
	h := NewJobHandler(svc, zap.NewNop())
	payload, _ := json.Marshal(map[string]any{"url": "https://www.youtube.com/watch?v=abc12345678"})

	res, err := h.HandleJob(context.Background(), &job.Job{ID: "job-delivery-pending", Payload: payload}, &jobtools.JobTools{})
	require.Error(t, err)
	require.Equal(t, time.Duration(0), svc.lastTimeout, "deferred mode must not poll the barrier")
	require.Equal(t, "delivery_pending", res["failure_class"])
	require.Equal(t, true, res["delivery_deferred"])
	deferral, ok := job.AsDeferral(err)
	require.True(t, ok, "pending deferred delivery must be a typed deferral, got %v", err)
	require.Equal(t, 30*time.Second, deferral.Delay)
}

// Once the outbox completes the delivery, the same deferred job returns
// success (terminal) and never defers again.
func TestHandleJob_DeferredDeliveryTerminalSuccess(t *testing.T) {
	t.Setenv("VELOX_CLIPS_DELIVERY_TIMEOUT", "900")
	svc := &deferredExtractor{
		deferred: true,
		barrierExtractor: barrierExtractor{summary: &youtubetypes.DeliverySummary{
			Drive:    youtubetypes.DriveDeliveryCounts{Uploaded: 1, Required: true},
			Index:    youtubetypes.IndexDeliveryCounts{Indexed: 1, Required: true},
			Terminal: true,
		}},
	}
	h := NewJobHandler(svc, zap.NewNop())
	payload, _ := json.Marshal(map[string]any{"url": "https://www.youtube.com/watch?v=abc12345678"})

	res, err := h.HandleJob(context.Background(), &job.Job{ID: "job-delivery-done", Payload: payload}, &jobtools.JobTools{})
	require.NoError(t, err)
	require.Contains(t, res, "delivery")
	require.NotContains(t, res, "delivery_deferred")
}

// Probe / register=false extractions are local-only by contract (ticket 24):
// no asset row and no outbox intent exist, so the delivery barrier must not
// be awaited. Before this guard the same payload deferred forever on index
// state that can never become terminal.
func TestHandleJob_ProbeSkipsDeliveryBarrier(t *testing.T) {
	t.Setenv("VELOX_CLIPS_DELIVERY_TIMEOUT", "900")
	svc := &deferredExtractor{
		deferred: true,
		barrierExtractor: barrierExtractor{summary: &youtubetypes.DeliverySummary{
			Drive:    youtubetypes.DriveDeliveryCounts{Pending: 1, Required: true},
			Index:    youtubetypes.IndexDeliveryCounts{Pending: 1, Required: true},
			Terminal: false,
		}},
	}
	h := NewJobHandler(svc, zap.NewNop())
	payload, _ := json.Marshal(map[string]any{
		"url":      "https://www.youtube.com/watch?v=abc12345678",
		"probe":    true,
		"register": false,
	})

	res, err := h.HandleJob(context.Background(), &job.Job{ID: "job-probe-no-barrier", Payload: payload}, &jobtools.JobTools{})
	require.NoError(t, err)
	require.Equal(t, time.Duration(0), svc.lastTimeout, "probe must not await delivery")
	require.NotContains(t, res, "delivery_deferred")
}

// Sync mode keeps the historical polling barrier (opt-in wait path).
func TestHandleJob_SyncModeStillPollsDeliveryBarrier(t *testing.T) {
	t.Setenv("VELOX_CLIPS_DELIVERY_TIMEOUT", "900")
	svc := &deferredExtractor{
		deferred: false,
		barrierExtractor: barrierExtractor{summary: &youtubetypes.DeliverySummary{
			Drive:    youtubetypes.DriveDeliveryCounts{Uploaded: 1, Required: true},
			Index:    youtubetypes.IndexDeliveryCounts{Indexed: 1, Required: true},
			Terminal: true,
		}},
	}
	h := NewJobHandler(svc, zap.NewNop())
	payload, _ := json.Marshal(map[string]any{"url": "https://www.youtube.com/watch?v=abc12345678"})

	_, err := h.HandleJob(context.Background(), &job.Job{ID: "job-delivery-sync", Payload: payload}, &jobtools.JobTools{})
	require.NoError(t, err)
	require.Equal(t, 900*time.Second, svc.lastTimeout)
}
