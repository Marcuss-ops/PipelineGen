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
