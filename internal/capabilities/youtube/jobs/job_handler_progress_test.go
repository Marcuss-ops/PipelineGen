// Package jobs — job_handler_progress_test.go: the extraction job's progress
// used to sit at 5% for the whole run because the fan-out had no way back to
// the broker's Progress callback. This pins the wiring: the reporter bound by
// the handler is what the use case reports into.
package jobs

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	appjobs "github.com/Marcuss-ops/PipelineGen/internal/capabilities/jobs"
	youtubetypes "github.com/Marcuss-ops/PipelineGen/internal/capabilities/youtube/dto"
	job "github.com/Marcuss-ops/PipelineGen/internal/kernel/job"
)

type progressReportingExtractor struct{}

func (progressReportingExtractor) Extract(ctx context.Context, _ *youtubetypes.ExtractRequest) (*youtubetypes.ExtractResponse, error) {
	youtubetypes.ReportProgress(ctx, youtubetypes.ProgressStageStaging, 1, 2)
	youtubetypes.ReportProgress(ctx, youtubetypes.ProgressStageCut, 1, 2)
	youtubetypes.ReportProgress(ctx, youtubetypes.ProgressStageCut, 2, 2)
	return &youtubetypes.ExtractResponse{
		OK:    true,
		Stats: &youtubetypes.ExtractStats{Requested: 2, Processed: 2},
	}, nil
}

func TestHandleJob_ExtractionReportsIncrementalProgress(t *testing.T) {
	type sample struct {
		pct int
		msg string
	}
	var got []sample
	tools := &appjobs.JobTools{Progress: func(pct int, msg string) {
		got = append(got, sample{pct: pct, msg: msg})
	}}

	h := NewJobHandler(progressReportingExtractor{}, zap.NewNop())
	payload, err := json.Marshal(map[string]any{"url": "https://www.youtube.com/watch?v=vdC5GXxS-qU"})
	require.NoError(t, err)

	_, err = h.HandleJob(context.Background(), &job.Job{ID: "job-progress", Payload: payload}, tools)
	require.NoError(t, err)

	// 5 (start) → staging 1/2 = 15 → cutting 1/2 = 60 → cutting 2/2 = 95 → 100.
	require.Len(t, got, 5, "every reported stage counter must reach the broker")
	require.Equal(t, 5, got[0].pct)
	require.Equal(t, 15, got[1].pct)
	require.Equal(t, 60, got[2].pct)
	require.Equal(t, 95, got[3].pct)
	require.Equal(t, 100, got[4].pct)
	require.Contains(t, got[1].msg, "1/2")
	require.Contains(t, got[3].msg, "2/2")
}
