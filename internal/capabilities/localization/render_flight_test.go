package localization

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/render"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
)

type flightCompiler struct{ plan render.RenderPlan }

func (c flightCompiler) Compile(context.Context, LocalizedClipPlan) (render.RenderPlan, error) {
	return c.plan, nil
}

type flightExecutor struct {
	facts          RenderFacts
	calls          atomic.Int32
	started        chan struct{}
	continueRender chan struct{}
}

func (e *flightExecutor) Execute(context.Context, render.RenderPlan, *SubtitleAsset) (RenderFacts, error) {
	if e.calls.Add(1) == 1 {
		close(e.started)
		<-e.continueRender
	}
	return e.facts, nil
}

type flightCache struct {
	mu   sync.Mutex
	item *ReusedRenderArtifact
}

func (c *flightCache) Lookup(_ context.Context, key string) (*ReusedRenderArtifact, bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.item == nil || c.item.Fingerprint != key {
		return nil, false, nil
	}
	copy := *c.item
	return &copy, true, nil
}

func (c *flightCache) Store(_ context.Context, item ReusedRenderArtifact) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	copy := item
	c.item = &copy
	return nil
}

func TestRenderFlightSharesCertifiedBytesAcrossScenes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "clip.mp4")
	bytes := []byte("certified video bytes")
	if err := os.WriteFile(path, bytes, 0o600); err != nil {
		t.Fatal(err)
	}
	facts := validRenderFacts()
	facts.LocalPath = path
	facts.SizeBytes = int64(len(bytes))
	facts.SHA256 = digest.SHA256String(string(bytes))
	executor := &flightExecutor{facts: facts, started: make(chan struct{}), continueRender: make(chan struct{})}
	r := newTestRenderer(t, flightCompiler{plan: render.RenderPlan{OutputPath: path}}, newTestWire(t, &fakeSubtitleResolver{track: matchingTrack()}, &fakeSubtitleCompiler{asset: validSubtitleAsset()}), executor).WithRenderReuseCache(&flightCache{})
	plan := validPlan()
	plan.DisableSubtitleBurn = true
	plan.Fingerprint = Fingerprint(plan)
	type outcome struct {
		artifact LocalizedClipArtifact
		err      error
	}
	first := make(chan outcome, 1)
	second := make(chan outcome, 1)
	go func() { a, err := r.Render(context.Background(), plan); first <- outcome{a, err} }()
	<-executor.started
	other := plan
	other.JobID = "job-2"
	other.SceneID = "scene-2"
	go func() { a, err := r.Render(context.Background(), other); second <- outcome{a, err} }()
	select {
	case <-second:
		t.Fatal("second scene completed before the first render was certified")
	case <-time.After(20 * time.Millisecond):
	}
	close(executor.continueRender)
	a := <-first
	b := <-second
	if a.err != nil || b.err != nil {
		t.Fatalf("render errors: %v, %v", a.err, b.err)
	}
	if executor.calls.Load() != 1 {
		t.Fatalf("GPU executions = %d, want 1", executor.calls.Load())
	}
	if b.artifact.SceneID != "scene-2" || b.artifact.JobID != "job-2" || !b.artifact.Reused {
		t.Fatalf("second placement identity or reuse lost: %+v", b.artifact)
	}
}

func TestRenderFlightCancelledWaiterDoesNotStopOwner(t *testing.T) {
	r := &LocalizedClipRenderer{}
	ownerRelease, err := r.acquireRenderFlight(context.Background(), "same-variant")
	if err != nil {
		t.Fatal(err)
	}
	otherRelease, err := r.acquireRenderFlight(context.Background(), "other-variant")
	if err != nil {
		t.Fatalf("independent variant blocked: %v", err)
	}
	otherRelease()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		release, err := r.acquireRenderFlight(ctx, "same-variant")
		if release != nil {
			release()
		}
		done <- err
	}()
	cancel()
	if err := <-done; err != context.Canceled {
		t.Fatalf("waiter error = %v", err)
	}
	ownerRelease()
	r.flightMu.Lock()
	remaining := len(r.flights)
	r.flightMu.Unlock()
	if remaining != 0 {
		t.Fatalf("idle flight entries = %d, want 0", remaining)
	}
}
