package local

import (
	"context"
	"encoding/json"
	"testing"
	"time"
)

type structuredProgressCapture struct {
	progress int
	message  string
	data     map[string]any
	calls    int
}

func (s *structuredProgressCapture) SetProgress(_ context.Context, _ string, progress int, message string) error {
	s.progress = progress
	s.message = message
	s.data = nil
	s.calls++
	return nil
}

func (s *structuredProgressCapture) SetProgressData(_ context.Context, _ string, progress int, message string, data map[string]any) error {
	s.progress = progress
	s.message = message
	s.data = data
	s.calls++
	return nil
}

func TestProgressCoalescerImmediateWritePreservesActivityData(t *testing.T) {
	sink := &structuredProgressCapture{}
	coalescer := NewProgressCoalescer(sink, ProgressCoalesceConfig{}, nil)
	data, err := json.Marshal(map[string]any{
		"kind": "script.generate", "sub_kind": "script.postprocess.translation",
		"status": "running", "detail": "Translating script",
		"payload": map[string]any{"processor": "translation"},
	})
	if err != nil {
		t.Fatal(err)
	}

	if err := coalescer.TakeData(context.Background(), "job-1", 73, "Translating script", data); err != nil {
		t.Fatalf("TakeData: %v", err)
	}
	if sink.calls != 1 || sink.progress != 73 || sink.message != "Translating script" {
		t.Fatalf("sink update = %+v, want one update preserving progress and message", sink)
	}
	if sink.data["sub_kind"] != "script.postprocess.translation" || sink.data["status"] != "running" {
		t.Fatalf("structured data = %#v", sink.data)
	}
}

// r17b emitted `still working (0s)` five times in the same second (19:22:27):
// five goroutines certifying the same percentage with the same message, one
// job_events row each. The counter of suppressed repeats must travel with the
// next distinct update instead of five identical rows.
func TestProgressCoalescerSuppressesIdenticalUpdatesAndReportsCount(t *testing.T) {
	sink := &structuredProgressCapture{}
	coalescer := NewProgressCoalescer(sink, ProgressCoalesceConfig{}, nil)
	heartbeat, err := json.Marshal(map[string]any{"stage": "upload", "heartbeat_state": "alive"})
	if err != nil {
		t.Fatal(err)
	}

	for i := 0; i < 5; i++ {
		if err := coalescer.TakeData(context.Background(), "job-1", 88, "upload: final job still working (0s)", heartbeat); err != nil {
			t.Fatalf("TakeData repeat %d: %v", i, err)
		}
	}
	if sink.calls != 1 {
		t.Fatalf("sink calls = %d, want 1 write for five identical updates", sink.calls)
	}

	advanced, err := json.Marshal(map[string]any{"stage": "upload", "heartbeat_state": "alive"})
	if err != nil {
		t.Fatal(err)
	}
	if err := coalescer.TakeData(context.Background(), "job-1", 89, "upload: final job still working (31s)", advanced); err != nil {
		t.Fatalf("TakeData advanced: %v", err)
	}
	if sink.calls != 2 || sink.progress != 89 {
		t.Fatalf("sink update = %+v, want the distinct update written", sink)
	}
	if sink.data["coalesced_updates"] != float64(4) {
		t.Fatalf("coalesced_updates = %#v, want 4 suppressed repeats carried on the next write", sink.data["coalesced_updates"])
	}
}

func TestProgressCoalescerKeepsDistinctUpdatesInSameSecond(t *testing.T) {
	sink := &structuredProgressCapture{}
	coalescer := NewProgressCoalescer(sink, ProgressCoalesceConfig{}, nil)
	for i, message := range []string{"scene 1/3", "scene 2/3", "scene 3/3"} {
		if err := coalescer.Take(context.Background(), "job-1", 40+i, message); err != nil {
			t.Fatalf("Take %q: %v", message, err)
		}
	}
	if sink.calls != 3 {
		t.Fatalf("sink calls = %d, want every distinct message written", sink.calls)
	}
}

func TestProgressCoalescerWritesRepeatAfterDedupeWindow(t *testing.T) {
	sink := &structuredProgressCapture{}
	coalescer := NewProgressCoalescer(sink, ProgressCoalesceConfig{DedupeWindow: time.Millisecond}, nil)
	if err := coalescer.Take(context.Background(), "job-1", 50, "render 4/8"); err != nil {
		t.Fatalf("Take first: %v", err)
	}
	time.Sleep(5 * time.Millisecond)
	if err := coalescer.Take(context.Background(), "job-1", 50, "render 4/8"); err != nil {
		t.Fatalf("Take repeat: %v", err)
	}
	if sink.calls != 2 {
		t.Fatalf("sink calls = %d, want the repeat written once the window expired", sink.calls)
	}
}

func TestProgressCoalescerBufferedWritePreservesLatestActivityData(t *testing.T) {
	sink := &structuredProgressCapture{}
	coalescer := NewProgressCoalescer(sink, ProgressCoalesceConfig{Window: time.Second}, nil)
	first, _ := json.Marshal(map[string]any{"sub_kind": "script.prepare.validate", "status": "running"})
	latest, _ := json.Marshal(map[string]any{
		"sub_kind": "script.postprocess.voiceover", "status": "running",
		"payload": map[string]any{"processor": "voiceover"},
	})

	if err := coalescer.TakeData(context.Background(), "job-1", 20, "Validating", first); err != nil {
		t.Fatalf("TakeData first: %v", err)
	}
	if err := coalescer.TakeData(context.Background(), "job-1", 81, "Running voiceover", latest); err != nil {
		t.Fatalf("TakeData latest: %v", err)
	}
	if sink.calls != 0 {
		t.Fatalf("buffered updates wrote immediately %d times, want 0", sink.calls)
	}

	update, err := coalescer.FlushJob("job-1")
	if err != nil || update == nil {
		t.Fatalf("FlushJob = (%+v, %v), want buffered update", update, err)
	}
	if err := coalescer.setProgress(context.Background(), "job-1", *update); err != nil {
		t.Fatalf("setProgress: %v", err)
	}
	if sink.calls != 1 || sink.progress != 81 || sink.message != "Running voiceover" {
		t.Fatalf("latest sink update = %+v, want latest progress and message", sink)
	}
	if sink.data["sub_kind"] != "script.postprocess.voiceover" {
		t.Fatalf("latest structured data = %#v, want voiceover sub_kind", sink.data)
	}
	payload, ok := sink.data["payload"].(map[string]any)
	if !ok || payload["processor"] != "voiceover" {
		t.Fatalf("latest nested payload = %#v, want processor=voiceover", sink.data["payload"])
	}
}
