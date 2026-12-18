package remotejob

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// Ticket 06: the attach path uses the server-side long poll when the Master
// supports it, and degrades to plain polling when it refuses or ignores the
// wait parameter. No test may hang: every server below answers bounded waits.
func TestAttachUsesLongPollWhenSupported(t *testing.T) {
	var calls int32
	var sawWait atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := atomic.AddInt32(&calls, 1)
		if strings.HasPrefix(r.URL.RawQuery, "wait=") {
			sawWait.Store(true)
			// The Master blocks until a state change or the wait window:
			// simulate a long poll that returns pending after 600 ms.
			if n < 3 {
				select {
				case <-time.After(600 * time.Millisecond):
				case <-r.Context().Done():
					return
				}
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte(`{"job_id":"j1","status":"RUNNING"}`))
				return
			}
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"job_id":"j1","status":"SUCCEEDED"}`))
			return
		}
		t.Errorf("unexpected plain poll at call %d", n)
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer server.Close()
	client := New(server.URL, "test-token")
	client.PollLongWait = time.Second
	client.PollInterval = 50 * time.Millisecond

	started := time.Now()
	result, err := client.Attach(context.Background(), "j1", 10*time.Second)
	if err != nil {
		t.Fatalf("Attach error = %v", err)
	}
	if result.Status != "SUCCEEDED" {
		t.Fatalf("status = %q, want SUCCEEDED", result.Status)
	}
	if !sawWait.Load() {
		t.Fatal("long-poll wait parameter was never sent")
	}
	if got := atomic.LoadInt32(&calls); got > 4 {
		t.Fatalf("requests = %d, want a handful (long poll answered on state change)", got)
	}
	if elapsed := time.Since(started); elapsed < time.Second {
		t.Fatalf("elapsed = %s, want the server-side wait to be honoured", elapsed)
	}
	if result.Timing.Polls != int(atomic.LoadInt32(&calls)) {
		t.Fatalf("timing polls = %d, want %d", result.Timing.Polls, atomic.LoadInt32(&calls))
	}
}

func TestAttachFallsBackWhenLongPollRefused(t *testing.T) {
	var calls int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := atomic.AddInt32(&calls, 1)
		if strings.Contains(r.URL.RawQuery, "wait=") {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"unknown parameter wait"}`))
			return
		}
		w.WriteHeader(http.StatusOK)
		if n < 4 {
			_, _ = w.Write([]byte(`{"job_id":"j2","status":"RUNNING"}`))
			return
		}
		_, _ = w.Write([]byte(`{"job_id":"j2","status":"SUCCEEDED"}`))
	}))
	defer server.Close()
	client := New(server.URL, "test-token")
	client.PollLongWait = time.Second
	client.PollInterval = 30 * time.Millisecond

	result, err := client.Attach(context.Background(), "j2", 5*time.Second)
	if err != nil {
		t.Fatalf("Attach error = %v, want a successful fallback", err)
	}
	if result.Status != "SUCCEEDED" {
		t.Fatalf("status = %q, want SUCCEEDED", result.Status)
	}
	if atomic.LoadInt32(&calls) < 4 {
		t.Fatalf("calls = %d, want the plain-poll continuation", atomic.LoadInt32(&calls))
	}
}

func TestAttachDegradesWhenLongPollIgnored(t *testing.T) {
	var calls int32
	var plainCalls int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := atomic.AddInt32(&calls, 1)
		if !strings.Contains(r.URL.RawQuery, "wait=") {
			atomic.AddInt32(&plainCalls, 1)
		}
		w.WriteHeader(http.StatusOK)
		if n < 5 {
			_, _ = w.Write([]byte(`{"job_id":"j3","status":"RUNNING"}`))
			return
		}
		_, _ = w.Write([]byte(`{"job_id":"j3","status":"SUCCEEDED"}`))
	}))
	defer server.Close()
	client := New(server.URL, "test-token")
	client.PollLongWait = 25 * time.Second
	client.PollInterval = 30 * time.Millisecond

	started := time.Now()
	result, err := client.Attach(context.Background(), "j3", 5*time.Second)
	if err != nil {
		t.Fatalf("Attach error = %v", err)
	}
	if result.Status != "SUCCEEDED" {
		t.Fatalf("status = %q, want SUCCEEDED", result.Status)
	}
	if atomic.LoadInt32(&plainCalls) == 0 {
		t.Fatal("the client never degraded to plain polling after an immediate pending answer")
	}
	if elapsed := time.Since(started); elapsed > 3*time.Second {
		t.Fatalf("elapsed = %s, want the paced fallback, not one long-poll window per poll", elapsed)
	}
}

func TestPollRefusalIsNotATerminalWaitError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnprocessableEntity)
		_, _ = w.Write([]byte(`{"error":"wait unsupported"}`))
	}))
	defer server.Close()
	client := New(server.URL, "test-token")
	client.PollLongWait = time.Second

	_, err := client.pollWithWait(context.Background(), "j4", true, time.Second)
	if !errors.Is(err, errRemoteLongPollUnsupported) {
		t.Fatalf("pollWithWait error = %v, want errRemoteLongPollUnsupported", err)
	}
}
