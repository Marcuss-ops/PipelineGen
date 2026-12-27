package script

import (
	"context"
	"testing"
	"time"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

type countingFailureReader struct {
	calls int
}

func (r *countingFailureReader) RecentFailedSubmits(_ context.Context, _ string, _ time.Time, _ int) ([]RecentFailedSubmit, error) {
	r.calls++
	return nil, nil
}

func gateTestEnvelope(topic string) *scriptpkg.GenerationEnvelopeV2 {
	return &scriptpkg.GenerationEnvelopeV2{
		Version: 3,
		Items: []scriptpkg.GenerationItemV2{{
			ID: "item-1", Project: "proj-1", Language: "it", Title: topic,
			Source: scriptpkg.SourceSpec{Type: "text", Topic: topic, SourceText: "testo"},
		}},
	}
}

func TestSubmissionGateCacheReusesVerdictForSamePayload(t *testing.T) {
	reader := &countingFailureReader{}
	h := NewHandlerGenerate(nil, nil, nil, nil, nil)
	h.SetRecentFailedSubmitPreflight(reader)
	env := gateTestEnvelope("uno")

	first := h.evaluateSubmissionGate(context.Background(), env)
	second := h.evaluateSubmissionGate(context.Background(), env)
	if len(first.Errors) != 0 || len(second.Errors) != 0 {
		t.Fatalf("unexpected gate errors: %v %v", first.Errors, second.Errors)
	}
	if reader.calls != 1 {
		t.Fatalf("reader calls = %d, want 1 (second call must hit the gate cache)", reader.calls)
	}

	// A different payload must miss the cache and re-evaluate.
	other := gateTestEnvelope("due")
	_ = h.evaluateSubmissionGate(context.Background(), other)
	if reader.calls != 2 {
		t.Fatalf("reader calls after payload change = %d, want 2", reader.calls)
	}
}

func TestSubmissionGateCacheExpires(t *testing.T) {
	reader := &countingFailureReader{}
	h := NewHandlerGenerate(nil, nil, nil, nil, nil)
	h.SetRecentFailedSubmitPreflight(reader)
	h.gateCache = newSubmissionGateCache(10 * time.Millisecond)
	env := gateTestEnvelope("scadenza")
	_ = h.evaluateSubmissionGate(context.Background(), env)
	time.Sleep(20 * time.Millisecond)
	_ = h.evaluateSubmissionGate(context.Background(), env)
	if reader.calls != 2 {
		t.Fatalf("reader calls = %d, want 2 after TTL expiry", reader.calls)
	}
}
