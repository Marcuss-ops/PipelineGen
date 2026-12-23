package remotejob

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

// TestPollRenderWaitsForAssetAdmission pins JOBWASTE-02: the finalized asset
// write is visible asynchronously on the Master, so the first verdict can read
// "is not admitted". The render already succeeded and must not be reported as
// a failed run while the admission is still landing.
func TestPollRenderWaitsForAssetAdmission(t *testing.T) {
	var calls int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := atomic.AddInt32(&calls, 1)
		w.Header().Set("Content-Type", "application/json")
		if n < 3 {
			_, _ = w.Write([]byte(`{"job_id":"job_admission","status":"FAILED","error":"finalized asset abc is not admitted (asset_not_registered)"}`))
			return
		}
		_, _ = w.Write([]byte(`{"job_id":"job_admission","status":"SUCCEEDED"}`))
	}))
	defer server.Close()

	res, err := New(server.URL, "test-token").PollRender(context.Background(), "job_admission")
	if err != nil {
		t.Fatalf("an admission race must resolve to success, got %v", err)
	}
	if res.JobID != "job_admission" {
		t.Fatalf("result = %#v", res)
	}
	if atomic.LoadInt32(&calls) < 3 {
		t.Fatalf("expected a re-poll after the admission miss, calls=%d", calls)
	}
}
