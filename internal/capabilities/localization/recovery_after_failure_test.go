package localization

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/render"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
)

// writingExecutor certifies a real local MP4 so the cache records a reusable
// artifact; a second renderer with a failing executor models a later retry.
type writingExecutor struct {
	payload []byte
}

func (w *writingExecutor) Execute(_ context.Context, plan render.RenderPlan, _ *SubtitleAsset) (RenderFacts, error) {
	if err := os.MkdirAll(filepath.Dir(plan.OutputPath), 0o755); err != nil {
		return RenderFacts{}, err
	}
	if err := os.WriteFile(plan.OutputPath, w.payload, 0o600); err != nil {
		return RenderFacts{}, err
	}
	return RenderFacts{LocalPath: plan.OutputPath, SHA256: digest.SHA256String(string(w.payload)),
		SizeBytes: int64(len(w.payload)), DurationMS: 8432, VideoCodec: "h264", AudioCodec: "aac"}, nil
}

type failingExecutor struct{ calls int }

func (f *failingExecutor) Execute(_ context.Context, _ render.RenderPlan, _ *SubtitleAsset) (RenderFacts, error) {
	f.calls++
	return RenderFacts{}, errors.New("simulated job failure after earlier renders")
}

// TestRecoveryAfterFailedJob pins VS-05: artifacts certified before a job
// failure belong to the cache, not to the job. A later run with a DIFFERENT
// JobID must reuse them without touching the GPU, while still using the new
// run's identity in the returned artifact.
func TestRecoveryAfterFailedJob(t *testing.T) {
	payload := []byte("certified-before-failure")
	cache := &memoryRenderReuseCache{}
	plan := validPlan()
	ass := validSubtitleAsset()
	plan.Fingerprint = Fingerprint(plan)
	output := filepath.Join(t.TempDir(), "clip-1.it.mp4")
	compiler := &fakeRendererCompiler{plan: render.RenderPlan{OutputPath: output}}
	wire := newTestWire(t, &fakeSubtitleResolver{track: matchingTrack()}, &fakeSubtitleCompiler{asset: ass})

	first := newTestRenderer(t, compiler, wire, &writingExecutor{payload: payload}).
		WithRenderReuseCache(cache).WithRenderReuseDir(t.TempDir())
	if _, err := first.Render(context.Background(), plan); err != nil {
		t.Fatalf("first render: %v", err)
	}
	if cache.stores != 1 {
		t.Fatalf("cache stores = %d, want 1 after certification", cache.stores)
	}

	// Simulate the failed attempt: a new renderer whose GPU path is broken.
	failing := &failingExecutor{}
	retryPlan := validPlan()
	retryPlan.JobID = "job-after-failure"
	retryPlan.SceneID = "scene-after-failure"
	retryPlan.Fingerprint = Fingerprint(retryPlan)
	second := newTestRenderer(t, compiler, wire, failing).
		WithRenderReuseCache(cache).WithRenderReuseDir(t.TempDir())
	got, err := second.Render(context.Background(), retryPlan)
	if err != nil {
		t.Fatalf("retry must recover: %v", err)
	}
	if failing.calls != 0 {
		t.Fatalf("retry invoked the GPU %d times, want 0", failing.calls)
	}
	if !got.Reused || got.RenderSource != RenderSourceDeterministicCache {
		t.Fatalf("retry result = reused %v source %q", got.Reused, got.RenderSource)
	}
	if got.JobID != retryPlan.JobID {
		t.Fatalf("reused artifact must carry the NEW run identity, got %q", got.JobID)
	}
}
