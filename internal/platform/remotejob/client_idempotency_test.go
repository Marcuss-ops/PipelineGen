package remotejob

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

// Ticket 02: the PREPARE body already carries the stable attempt idempotency
// key. The client must forward it as the Idempotency-Key header and, with a
// key on the line, replay a PREPARE whose response was lost instead of
// creating a second job.
func TestPrepareForwardsIdempotencyKeyHeader(t *testing.T) {
	var gotHeader, gotBodyKey string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotHeader = r.Header.Get("Idempotency-Key")
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if key, ok := body["idempotency_key"].(string); ok {
			gotBodyKey = key
		}
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte(`{"job_id":"job-1","status":"PREPARED"}`))
	}))
	defer server.Close()
	client := New(server.URL, "test-token")

	key := "run-1-attempt-1-abcdef123456"
	if _, err := client.PrepareJob(context.Background(), map[string]any{
		"job_type": "video.render.v2", "idempotency_key": key,
	}); err != nil {
		t.Fatalf("PrepareJob error = %v", err)
	}
	if gotHeader != key {
		t.Fatalf("Idempotency-Key header = %q, want %q", gotHeader, key)
	}
	if gotBodyKey != key {
		t.Fatalf("body idempotency_key = %q, want %q", gotBodyKey, key)
	}
}

func TestPrepareWithoutIdempotencyKeySendsNoHeader(t *testing.T) {
	var gotHeader string
	seen := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = true
		gotHeader = r.Header.Get("Idempotency-Key")
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte(`{"job_id":"job-1","status":"PREPARED"}`))
	}))
	defer server.Close()
	client := New(server.URL, "test-token")

	if _, err := client.PrepareJob(context.Background(), map[string]any{"job_type": "video.render.v2"}); err != nil {
		t.Fatalf("PrepareJob error = %v", err)
	}
	if !seen {
		t.Fatal("PREPARE was not sent")
	}
	if gotHeader != "" {
		t.Fatalf("Idempotency-Key header = %q, want empty when the body has no key", gotHeader)
	}
}

// TestPrepareIdempotentRetryRecreatesNoJob simulates a lost response: the
// Master creates the job, the connection dies before the response reaches the
// Producer, and the client retries. With the key on the line the retry must
// reconcile to the same job id and the server must see exactly one key.
func TestPrepareIdempotentRetryRecreatesNoJob(t *testing.T) {
	client := New("http://unused", "test-token")
	key := "run-9-attempt-1-fedcba654321"
	var mu sync.Mutex
	var keys []string
	creates := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/v1/jobs/pre" {
			http.NotFound(w, r)
			return
		}
		mu.Lock()
		keys = append(keys, r.Header.Get("Idempotency-Key"))
		attempt := len(keys)
		mu.Unlock()
		if attempt == 1 {
			creates++
			// Drop the connection after "creating": the response never arrives.
			if hijacker, ok := w.(http.Hijacker); ok {
				conn, _, err := hijacker.Hijack()
				if err == nil {
					_ = conn.Close()
					return
				}
			}
			http.Error(w, "no hijack", http.StatusInternalServerError)
			return
		}
		// Replay of the same key: same job, no second create.
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte(`{"job_id":"job-existing","status":"PREPARED"}`))
	}))
	defer server.Close()
	client.BaseURL = server.URL
	// Shorten the retry delays so the test does not sleep 2s.
	client.PollInterval = 0

	result, err := client.PrepareJob(context.Background(), map[string]any{
		"job_type": "video.render.v2", "idempotency_key": key,
	})
	if err != nil {
		t.Fatalf("PrepareJob error = %v, want the retried job", err)
	}
	if result.JobID != "job-existing" {
		t.Fatalf("job id = %q, want the replayed job", result.JobID)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(keys) < 2 {
		t.Fatalf("requests = %d, want a retry after the lost response", len(keys))
	}
	for i, got := range keys {
		if got != key {
			t.Fatalf("request %d Idempotency-Key = %q, want %q on every attempt", i+1, got, key)
		}
	}
}
