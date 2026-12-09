package client

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Marcuss-ops/PipelineGen/internal/platform/ollama/types"
)

func streamFrames(t *testing.T, w http.ResponseWriter, frames []string, stallAfter time.Duration) {
	t.Helper()
	flusher, ok := w.(http.Flusher)
	if !ok {
		t.Fatal("test server does not support flushing")
	}
	w.Header().Set("Content-Type", "application/x-ndjson")
	for _, frame := range frames {
		if _, err := w.Write([]byte(frame + "\n")); err != nil {
			return
		}
		flusher.Flush()
	}
	if stallAfter > 0 {
		time.Sleep(stallAfter)
	}
}

func TestChatStreamAccumulatesContent(t *testing.T) {
	t.Setenv("VELOX_OLLAMA_STREAM_IDLE_TIMEOUT", "200ms")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		streamFrames(t, w, []string{
			`{"message":{"role":"assistant","content":"Ciao "},"done":false}`,
			`{"message":{"role":"assistant","content":"mondo"},"done":false}`,
			`{"message":{"role":"assistant","content":""},"done":true,"eval_count":4,"total_duration":1000}`,
		}, 0)
	}))
	defer server.Close()

	client := NewClient(server.URL, "test-model", 5)
	got, err := client.ChatOnce(context.Background(), []types.Message{{Role: "user", Content: "saluta"}}, nil, nil)
	if err != nil {
		t.Fatalf("ChatOnce: %v", err)
	}
	if got != "Ciao mondo" {
		t.Fatalf("content = %q, want %q", got, "Ciao mondo")
	}
}

func TestChatStreamStallIsReportedAndNotRetried(t *testing.T) {
	t.Setenv("VELOX_OLLAMA_STREAM_IDLE_TIMEOUT", "60ms")
	t.Setenv("VELOX_OLLAMA_FIRST_TOKEN_TIMEOUT", "60ms")
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests++
		streamFrames(t, w, []string{`{"message":{"role":"assistant","content":"primo"},"done":false}`}, 400*time.Millisecond)
	}))
	defer server.Close()

	client := NewClient(server.URL, "test-model", 5)
	started := time.Now()
	_, err := client.ChatOnce(context.Background(), []types.Message{{Role: "user", Content: "scrivi"}}, nil, nil)
	if err == nil || !errors.Is(err, ErrStreamStalled) {
		t.Fatalf("error = %v, want ErrStreamStalled", err)
	}
	if strings.Contains(err.Error(), "context deadline") {
		t.Fatalf("a stall must not be reported as a deadline: %v", err)
	}
	if elapsed := time.Since(started); elapsed > 2*time.Second {
		t.Fatalf("stall detection took %s, want ~60ms", elapsed)
	}
	if requests != 1 {
		t.Fatalf("server saw %d requests, want exactly 1 (a stalled model is not retried)", requests)
	}
}

func TestChatStreamNonStreamingBodyStillDecodes(t *testing.T) {
	t.Setenv("VELOX_OLLAMA_STREAM_IDLE_TIMEOUT", "2s")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"message":{"role":"assistant","content":"intero"},"done":true,"eval_count":2}`))
	}))
	defer server.Close()

	client := NewClient(server.URL, "test-model", 5)
	got, err := client.ChatOnce(context.Background(), []types.Message{{Role: "user", Content: "x"}}, nil, nil)
	if err != nil || got != "intero" {
		t.Fatalf("got (%q, %v), want (intero, nil)", got, err)
	}
}
