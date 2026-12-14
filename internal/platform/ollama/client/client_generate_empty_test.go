package client

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/pkg/retry"
)

// Ticket 04 (2026-12-13): an HTTP 200 with an empty `response` reached the
// segment validator as "no segments generated" and closed the job. The client
// must report a retryable error instead of an empty result.
func TestGenerateDetailedEmptyResponseIsRetryable(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"response":"","done":true,"eval_count":43,"prompt_eval_count":512}`))
	}))
	defer server.Close()

	c := NewClient(server.URL, "gemma4:e4b", 5)
	_, err := c.GenerateDetailed(t.Context(), "gemma4:e4b", "write one scene", nil)
	if err == nil {
		t.Fatal("an empty response must be an error, not a result")
	}
	if !strings.Contains(err.Error(), "empty response") {
		t.Fatalf("error = %v, want an empty-response error", err)
	}
	if !strings.Contains(err.Error(), "eval_count=43") {
		t.Fatalf("error = %v, want the eval_count for the diagnosis", err)
	}
	if !retry.IsTransient(err) {
		t.Fatalf("error = %v, want a retryable error", err)
	}
}
