package veloxclient

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// TestGetJobStatusLongPollUsesStatusWait pins TP-08: the CLI poll must use the
// lightweight /status long-poll with wait and since_revision instead of
// re-reading the full job document every interval.
func TestGetJobStatusLongPollUsesStatusWait(t *testing.T) {
	var gotPath, gotWait, gotSince string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotWait = r.URL.Query().Get("wait")
		gotSince = r.URL.Query().Get("since_revision")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"job-1","status":"RUNNING","progress":42,"revision":7}`))
	}))
	defer srv.Close()

	status, err := New(srv.URL, "token").GetJobStatusLongPoll(context.Background(), "job-1", 25*time.Second, 3)
	require.NoError(t, err)
	require.Equal(t, "/api/jobs/job-1/status", gotPath)
	require.Equal(t, "25s", gotWait)
	require.Equal(t, "3", gotSince)
	require.Equal(t, "job-1", status.ID)
	require.Equal(t, "RUNNING", status.Status)
	require.Equal(t, 42, status.Progress)
	require.Equal(t, 7, status.Revision)
}

// TestGetJobStatusLongPollM2MFallsBackToFullRead keeps the M2M surface on the
// canonical scoped job endpoint (no /status projection is mounted there).
func TestGetJobStatusLongPollM2MFallsBackToFullRead(t *testing.T) {
	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"job-1","status":"SUCCEEDED","progress":100}`))
	}))
	defer srv.Close()

	status, err := New(srv.URL, "token", WithM2M).GetJobStatusLongPoll(context.Background(), "job-1", 25*time.Second, 0)
	require.NoError(t, err)
	require.Equal(t, "/api/v1/jobs/job-1", gotPath)
	require.Equal(t, "SUCCEEDED", status.Status)
}
