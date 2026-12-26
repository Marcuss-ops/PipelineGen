package observability

import (
	"testing"

	"github.com/prometheus/client_golang/prometheus/testutil"
)

// SL-04: requested width, clamped width and the real high-water mark must be
// three different observations, not one inferred from the socket count.
func TestPublishRenderLanesAndObservedPeak(t *testing.T) {
	PublishRenderLane("requested", 6)
	PublishRenderLane("resolved", 3)
	if got := testutil.ToFloat64(ScriptRenderLanes.WithLabelValues("requested")); got != 6 {
		t.Fatalf("requested lanes = %v, want 6", got)
	}
	if got := testutil.ToFloat64(ScriptRenderLanes.WithLabelValues("resolved")); got != 3 {
		t.Fatalf("resolved lanes = %v, want 3", got)
	}

	exitA := EnterRenderUnit()
	exitB := EnterRenderUnit()
	exitC := EnterRenderUnit()
	exitA()
	exitB()
	exitC()
	if got := testutil.ToFloat64(ScriptRenderLanes.WithLabelValues("observed")); got < 3 {
		t.Fatalf("observed peak = %v, want at least 3", got)
	}
}

func TestPublishAudioPathDistinguishesSinglePassFromSegmented(t *testing.T) {
	PublishAudioPath("single_pass", "mix", 127_300)
	PublishAudioPath("segmented", "mix", 41_000)
	if got := testutil.ToFloat64(ScriptAudioPath.WithLabelValues("single_pass", "mix")); got != 127.3 {
		t.Fatalf("single pass mix = %v, want 127.3", got)
	}
	if got := testutil.ToFloat64(ScriptAudioPath.WithLabelValues("segmented", "mix")); got != 41 {
		t.Fatalf("segmented mix = %v, want 41", got)
	}
}
