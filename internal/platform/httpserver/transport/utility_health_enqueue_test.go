package transport

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/job"
)

// fakeEnqueueJobService implements only the canonical Service surface used by
// EnqueueAsync. The remaining methods are unreachable in this test and return
// zero values.
type fakeEnqueueJobService struct {
	enqueued *job.Job
	err      error
}

func (f fakeEnqueueJobService) Enqueue(context.Context, *job.EnqueueRequest) (*job.Job, error) {
	return f.enqueued, f.err
}
func (fakeEnqueueJobService) Get(context.Context, string) (*job.Job, error) { return nil, nil }
func (fakeEnqueueJobService) Cancel(context.Context, string) error          { return nil }
func (fakeEnqueueJobService) List(context.Context, job.Filter) ([]job.Job, error) {
	return nil, nil
}
func (fakeEnqueueJobService) IsTerminal(job.Status) bool        { return false }
func (fakeEnqueueJobService) RegisterHandler(string, any) error { return nil }
func (fakeEnqueueJobService) ListEvents(context.Context, string) ([]job.Event, error) {
	return nil, nil
}
func (fakeEnqueueJobService) Retry(context.Context, string) (*job.Job, error) { return nil, nil }

// TestEnqueueAsync_EmitsStringJobID pins the documented wire contract:
// `{ok, message, job_id}` with job_id as the STRING id. The job service
// returns *job.Job; forwarding that pointer emitted a JSON object and broke
// every caller that interpolates job_id into /api/jobs/{id}.
func TestEnqueueAsync_EmitsStringJobID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/clips/process", nil)

	ok := EnqueueAsync(c, fakeEnqueueJobService{enqueued: &job.Job{ID: "job_abc123"}}, &EnqueueInput{
		Type:    "youtube_clip.extract",
		Payload: map[string]any{"url": "https://www.youtube.com/watch?v=x"},
	}, "job enqueued")
	require.True(t, ok)
	require.Equal(t, http.StatusOK, rec.Code)

	var body map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	require.Equal(t, true, body["ok"])
	require.Equal(t, "job_abc123", body["job_id"],
		"job_id must be the string id, not the *job.Job object")
}

func TestEnqueueAsync_NilJobFailsClosed(t *testing.T) {
	gin.SetMode(gin.TestMode)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/clips/process", nil)

	require.False(t, EnqueueAsync(c, fakeEnqueueJobService{}, &EnqueueInput{Type: "x"}, "job enqueued"))
	require.Equal(t, http.StatusInternalServerError, rec.Code)
}
