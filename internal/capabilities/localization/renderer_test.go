package localization

// renderer_test.go — the canonical render step: a validated plan is compiled
// into a sealed RenderPlan, wired into a deterministic ASS, executed through
// the Rust boundary, and certified as a RENDERED LocalizedClipArtifact.

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/prometheus/client_golang/prometheus/testutil"

	cliprender "github.com/Marcuss-ops/PipelineGen/internal/capabilities/cliprender"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/render"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// fakeRendererCompiler returns a fixed render.RenderPlan (or error), recording
// the plan it was handed.
type fakeRendererCompiler struct {
	plan render.RenderPlan
	err  error
	got  LocalizedClipPlan
}

func (f *fakeRendererCompiler) Compile(_ context.Context, p LocalizedClipPlan) (render.RenderPlan, error) {
	f.got = p
	if f.err != nil {
		return render.RenderPlan{}, f.err
	}
	return f.plan, nil
}

// fakeRenderPlanExecutor returns fixed render facts (or error), recording the
// render plan + ASS it was handed.
type fakeRenderPlanExecutor struct {
	facts   RenderFacts
	err     error
	gotPlan render.RenderPlan
	gotSub  *SubtitleAsset
	calls   int
}

func (f *fakeRenderPlanExecutor) Execute(_ context.Context, p render.RenderPlan, s *SubtitleAsset) (RenderFacts, error) {
	f.calls++
	f.gotPlan = p
	f.gotSub = s
	if f.err != nil {
		return RenderFacts{}, f.err
	}
	return f.facts, nil
}

func validRenderFacts() RenderFacts {
	return RenderFacts{
		LocalPath:  "/tmp/renders/clip-1.es.mp4",
		SHA256:     strings.Repeat("c", 64),
		SizeBytes:  1234,
		DurationMS: 8432,
		VideoCodec: "h264",
		AudioCodec: "aac",
	}
}

type memoryRenderReuseCache struct {
	artifact *ReusedRenderArtifact
	stores   int
}

func (c *memoryRenderReuseCache) Lookup(_ context.Context, fingerprint string) (*ReusedRenderArtifact, bool, error) {
	if c.artifact == nil || c.artifact.Fingerprint != fingerprint {
		return nil, false, nil
	}
	copy := *c.artifact
	return &copy, true, nil
}

func (c *memoryRenderReuseCache) Store(_ context.Context, artifact ReusedRenderArtifact) error {
	copy := artifact
	c.artifact = &copy
	c.stores++
	return nil
}

// hydratingRenderPlanExecutor is a render boundary that can materialize a
// certified artifact from its durable locator, like the production
// RenderingGen boundary. It records the hydration separately from real renders
// so a test can prove the GPU was skipped, not merely that bytes appeared.
type hydratingRenderPlanExecutor struct {
	*fakeRenderPlanExecutor
	payload      []byte
	hydrateErr   error
	hydrateCalls int
}

func (f *hydratingRenderPlanExecutor) HydrateReusedRender(_ context.Context, _ *ReusedRenderArtifact, destPath string) error {
	f.hydrateCalls++
	if f.hydrateErr != nil {
		return f.hydrateErr
	}
	return os.WriteFile(destPath, f.payload, 0o600)
}

func newTestRenderer(t *testing.T, compiler Compiler, wire *SubtitleWire, executor RenderPlanExecutor) *LocalizedClipRenderer {
	t.Helper()
	r, err := NewLocalizedClipRenderer(compiler, wire, executor)
	if err != nil {
		t.Fatalf("NewLocalizedClipRenderer: %v", err)
	}
	return r
}

// TestLocalizedClipRenderer_RendersCertifiedArtifact verifies the happy path:
// compile → wire → execute → RENDERED artifact with the executor receiving the
// compiled plan + the wired ASS.
func TestLocalizedClipRenderer_RendersCertifiedArtifact(t *testing.T) {
	compiler := &fakeRendererCompiler{plan: render.RenderPlan{OutputPath: "/tmp/renders/clip-1.es.mp4"}}
	wire := newTestWire(t, &fakeSubtitleResolver{track: matchingTrack()}, &fakeSubtitleCompiler{asset: validSubtitleAsset()})
	executor := &fakeRenderPlanExecutor{facts: validRenderFacts()}
	r := newTestRenderer(t, compiler, wire, executor)

	plan := validPlan()
	got, err := r.Render(context.Background(), plan)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if got.Status != LocalizedClipRendered {
		t.Fatalf("status: got %q, want RENDERED", got.Status)
	}
	if got.Language != "es" || got.ClipID != "clip-1" || got.JobID != "job-1" || got.PlanFingerprint != plan.Fingerprint {
		t.Fatalf("artifact identity: %+v", got)
	}
	if got.SHA256 != validRenderFacts().SHA256 || got.SizeBytes != 1234 || got.DurationMS != 8432 || got.VideoCodec != "h264" || got.AudioCodec != "aac" {
		t.Fatalf("artifact facts: %+v", got)
	}
	// The compiled plan + wired ASS must flow verbatim into the executor.
	if executor.gotPlan.OutputPath != "/tmp/renders/clip-1.es.mp4" {
		t.Errorf("executor plan: %+v", executor.gotPlan)
	}
	if executor.gotSub == nil || executor.gotSub.SHA256 != validSubtitleAsset().SHA256 || executor.gotSub.LocalPath != validSubtitleAsset().LocalPath {
		t.Errorf("executor subtitle: %+v", executor.gotSub)
	}
}

func TestLocalizedClipRenderer_DisableSubtitleBurnStillProducesCertifiedClip(t *testing.T) {
	compiler := &fakeRendererCompiler{plan: render.RenderPlan{OutputPath: "/tmp/renders/clip-1.it.mp4"}}
	wire := newTestWire(t, &fakeSubtitleResolver{err: errors.New("subtitle wire must not run")}, &fakeSubtitleCompiler{asset: validSubtitleAsset()})
	executor := &fakeRenderPlanExecutor{facts: validRenderFacts()}
	r := newTestRenderer(t, compiler, wire, executor)

	plan := validPlan()
	plan.TargetLanguage = "it"
	plan.DisableSubtitleBurn = true
	plan.Fingerprint = Fingerprint(plan)
	got, err := r.Render(context.Background(), plan)
	if err != nil {
		t.Fatalf("Render without subtitle burn: %v", err)
	}
	if got.Status != LocalizedClipRendered {
		t.Fatalf("status = %q, want RENDERED", got.Status)
	}
	if executor.gotSub != nil {
		t.Fatalf("executor received subtitle asset despite burn disabled: %+v", executor.gotSub)
	}
}

// TestLocalizedClipRenderer_ProjectsTheRenderJobIdentity pins the P1 fix
// (Sept 2026): the certified artifact must name the render plan that produced
// it, so a run result can correlate a produced clip with its render job
// directly. Before this the id existed only as a `plan_revision` line in the
// master log and had to be scraped out.
func TestRenderJobIDIncludesTheASSArtifactDigest(t *testing.T) {
	ass := strings.Repeat("a", 64)
	otherASS := strings.Repeat("b", 64)
	got := RenderJobID("clip-1:es:overlay-v4:0123456789abcdef", ass)
	if got != "clip-1:es:overlay-v4:0123456789abcdef:ass:aaaaaaaaaaaaaaaa" {
		t.Fatalf("RenderJobID = %q", got)
	}
	if RenderJobID("clip-1:es:overlay-v4:0123456789abcdef", otherASS) == got {
		t.Fatal("a different ASS digest must address a different render job")
	}
	if got := RenderJobID("rev", ""); got != "rev" {
		t.Fatalf("empty ASS digest changed the revision: %q", got)
	}
}

func TestRenderReuseKeyIncludesTheASSArtifactDigest(t *testing.T) {
	plan := validPlan()
	ass := &SubtitleAsset{SHA256: strings.Repeat("a", 64)}
	key := RenderReuseKey(plan, ass)
	if !strings.HasPrefix(key, plan.Fingerprint+":ass:") {
		t.Fatalf("reuse key %q does not extend fingerprint %q", key, plan.Fingerprint)
	}
	if RenderReuseKey(plan, &SubtitleAsset{SHA256: strings.Repeat("b", 64)}) == key {
		t.Fatal("a different ASS digest reused the same cache entry")
	}
}

func TestLocalizedClipRenderer_ProjectsTheRenderJobIdentity(t *testing.T) {
	// The revision doubles as the RenderingGen queue job id, so it must be a
	// single valid workspace filename component (`:` separators, never `/`).
	const revision = "clip-1:es:overlay-v3:0123456789abcdef"
	compiler := &fakeRendererCompiler{plan: render.RenderPlan{OutputPath: "/tmp/renders/clip-1.es.mp4", Revision: revision}}
	r := newTestRenderer(t, compiler, newTestWire(t, &fakeSubtitleResolver{track: matchingTrack()}, &fakeSubtitleCompiler{asset: validSubtitleAsset()}), &fakeRenderPlanExecutor{facts: validRenderFacts()})

	got, err := r.Render(context.Background(), validPlan())
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if got.PlanRevision != revision {
		t.Fatalf("PlanRevision = %q, want the render plan's revision %q", got.PlanRevision, revision)
	}
}

// TestLocalizedClipRenderer_ReplayUsesCertifiedCacheHit verifies the two-run
// idempotency contract locally: the first run stores one certified artifact and
// the identical replay returns it without invoking the render executor again.
func TestLocalizedClipRenderer_ReplayUsesCertifiedCacheHit(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "clip-1.es.mp4")
	bytes := []byte("certified-render")
	if err := os.WriteFile(path, bytes, 0o644); err != nil {
		t.Fatal(err)
	}
	sha := digest.SHA256String(string(bytes))
	facts := validRenderFacts()
	facts.LocalPath = path
	facts.SHA256 = sha
	facts.SizeBytes = int64(len(bytes))
	cache := &memoryRenderReuseCache{}
	executor := &fakeRenderPlanExecutor{facts: facts}
	r := newTestRenderer(t, &fakeRendererCompiler{plan: render.RenderPlan{OutputPath: path}}, newTestWire(t, &fakeSubtitleResolver{track: matchingTrack()}, &fakeSubtitleCompiler{asset: validSubtitleAsset()}), executor).WithRenderReuseCache(cache)
	plan := validPlan()
	hitsBefore := testutil.ToFloat64(LocalizedRenderReuseTotal.WithLabelValues("hit", ""))
	missesBefore := testutil.ToFloat64(LocalizedRenderReuseTotal.WithLabelValues("miss", "no_entry"))

	first, err := r.Render(context.Background(), plan)
	if err != nil {
		t.Fatalf("first render: %v", err)
	}
	second, err := r.Render(context.Background(), plan)
	if err != nil {
		t.Fatalf("replay render: %v", err)
	}
	if executor.calls != 1 {
		t.Fatalf("executor calls = %d, want exactly 1 across first run + replay", executor.calls)
	}
	if cache.stores != 1 {
		t.Fatalf("cache stores = %d, want exactly 1", cache.stores)
	}
	if second.Status != LocalizedClipRendered || second.PlanFingerprint != first.PlanFingerprint || second.SHA256 != first.SHA256 || second.LocalPath != first.LocalPath {
		t.Fatalf("replay artifact differs from first artifact: first=%+v second=%+v", first, second)
	}
	// The cache hit must be OBSERVABLE, not inferred from a missing metric map: a
	// dedup replay used to look exactly like a fresh render that reported no
	// timings, so "where did the time go?" had no answer.
	if first.Reused || first.RenderSource != RenderSourceFreshGPU {
		t.Errorf("first render: reused=%v source=%q, want false/%q", first.Reused, first.RenderSource, RenderSourceFreshGPU)
	}
	if !second.Reused || second.RenderSource != RenderSourceDeterministicCache {
		t.Errorf("replay: reused=%v source=%q, want true/%q", second.Reused, second.RenderSource, RenderSourceDeterministicCache)
	}
	if got := testutil.ToFloat64(LocalizedRenderReuseTotal.WithLabelValues("hit", "")) - hitsBefore; got != 1 {
		t.Errorf("reuse hit metric delta = %v, want 1", got)
	}
	if got := testutil.ToFloat64(LocalizedRenderReuseTotal.WithLabelValues("miss", "no_entry")) - missesBefore; got != 1 {
		t.Errorf("reuse miss metric delta = %v, want 1", got)
	}
}

// TestLocalizedClipRenderer_ReplayCarriesTheCopyCertificate verifies that a
// cache hit returns the renderer's copy-readiness certificate, not just the
// bytes. Without it the final-job handoff must download and probe the exact
// artifact the cache exists to avoid touching, so a warm run would pay the
// preparation cost the cache was meant to remove.
func TestLocalizedClipRenderer_ReplayCarriesTheCopyCertificate(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "clip-1.es.mp4")
	payload := []byte("certified-video-only-render")
	if err := os.WriteFile(path, payload, 0o644); err != nil {
		t.Fatal(err)
	}
	facts := validRenderFacts()
	facts.LocalPath = path
	facts.SHA256 = digest.SHA256String(string(payload))
	facts.SizeBytes = int64(len(payload))
	facts.FrameCount = 203
	facts.DurationUS = 8_432_000
	facts.ProfileID = "VELOX_OVERLAY_VIDEO_ONLY_V3"
	facts.CopyEligible = true
	facts.FirstFrameKeyframe = true
	facts.ClosedGOP = true
	facts.ExtradataSHA256 = strings.Repeat("a", 64)
	cache := &memoryRenderReuseCache{}
	executor := &fakeRenderPlanExecutor{facts: facts}
	r := newTestRenderer(t, &fakeRendererCompiler{plan: render.RenderPlan{OutputPath: path}}, newTestWire(t, &fakeSubtitleResolver{track: matchingTrack()}, &fakeSubtitleCompiler{asset: validSubtitleAsset()}), executor).WithRenderReuseCache(cache)
	plan := validPlan()

	if _, err := r.Render(context.Background(), plan); err != nil {
		t.Fatalf("first render: %v", err)
	}
	stored := cache.artifact
	if stored == nil {
		t.Fatal("first render stored no cache record")
	}
	if stored.FrameCount != facts.FrameCount || stored.DurationUS != facts.DurationUS ||
		stored.ProfileID != facts.ProfileID || !stored.CopyEligible || !stored.FirstFrameKeyframe ||
		!stored.ClosedGOP || stored.ExtradataSHA256 != facts.ExtradataSHA256 {
		t.Fatalf("stored record lost the copy certificate: %+v", stored)
	}

	replayed, err := r.Render(context.Background(), plan)
	if err != nil {
		t.Fatalf("replay render: %v", err)
	}
	if executor.calls != 1 {
		t.Fatalf("executor calls = %d, want exactly 1 (the replay must hit the cache)", executor.calls)
	}
	if !replayed.Reused {
		t.Fatal("replay was not served from the reuse cache")
	}
	if replayed.FrameCount != facts.FrameCount || replayed.DurationUS != facts.DurationUS ||
		replayed.ProfileID != facts.ProfileID || !replayed.CopyEligible || !replayed.FirstFrameKeyframe ||
		!replayed.ClosedGOP || replayed.ExtradataSHA256 != facts.ExtradataSHA256 {
		t.Fatalf("cache hit lost the copy certificate: %+v", replayed)
	}
}

// TestLocalizedClipRenderer_HydratesDurableReuseFromObjectStore covers the
// last CR-14 criterion: a cache row whose local file is gone is still a HIT
// when it names a durable object-store locator. The renderer must materialize
// the bytes, verify them against the certified digest, and skip the GPU; the
// second call must reuse the materialized file without downloading again.
func TestLocalizedClipRenderer_HydratesDurableReuseFromObjectStore(t *testing.T) {
	payload := []byte("durable-certified-render")
	sha := digest.SHA256String(string(payload))
	url := "https://store.example/objects/" + sha
	plan := validPlan()
	cache := &memoryRenderReuseCache{artifact: &ReusedRenderArtifact{
		Fingerprint: RenderReuseKey(plan, validSubtitleAsset()),
		LocalPath:   filepath.Join(t.TempDir(), "cleaned-up.mp4"),
		StorageKey:  sha,
		ArtifactURL: url,
		SHA256:      sha,
		SizeBytes:   int64(len(payload)),
		DurationMS:  8432,
	}}
	executor := &hydratingRenderPlanExecutor{
		fakeRenderPlanExecutor: &fakeRenderPlanExecutor{facts: validRenderFacts()},
		payload:                payload,
	}
	r := newTestRenderer(t, &fakeRendererCompiler{plan: render.RenderPlan{OutputPath: "/tmp/renders/clip-1.es.mp4"}}, newTestWire(t, &fakeSubtitleResolver{track: matchingTrack()}, &fakeSubtitleCompiler{asset: validSubtitleAsset()}), executor).
		WithRenderReuseCache(cache).
		WithRenderReuseDir(t.TempDir())

	got, err := r.Render(context.Background(), plan)
	if err != nil {
		t.Fatalf("Render with durable locator: %v", err)
	}
	if executor.hydrateCalls != 1 {
		t.Fatalf("hydrate calls = %d, want 1", executor.hydrateCalls)
	}
	if executor.calls != 0 {
		t.Fatalf("executor render calls = %d, want 0 (the hit must skip the GPU)", executor.calls)
	}
	if !got.Reused || got.RenderSource != RenderSourceDeterministicCache {
		t.Errorf("reused=%v source=%q, want true/%q", got.Reused, got.RenderSource, RenderSourceDeterministicCache)
	}
	if got.SHA256 != sha || got.SizeBytes != int64(len(payload)) {
		t.Errorf("certified facts: sha=%q size=%d", got.SHA256, got.SizeBytes)
	}
	if got.StorageKey != sha || got.ArtifactURL != url {
		t.Errorf("durable locator not carried onto the artifact: %q / %q", got.StorageKey, got.ArtifactURL)
	}
	materialized, err := os.ReadFile(got.LocalPath)
	if err != nil {
		t.Fatalf("read materialized artifact: %v", err)
	}
	if string(materialized) != string(payload) {
		t.Errorf("materialized bytes = %q, want %q", materialized, payload)
	}

	// The materialized file is now local: the next identical plan must hit it
	// without another object-store round trip.
	if _, err := r.Render(context.Background(), plan); err != nil {
		t.Fatalf("second Render: %v", err)
	}
	if executor.hydrateCalls != 1 {
		t.Errorf("hydrate calls after local hit = %d, want 1", executor.hydrateCalls)
	}
	if executor.calls != 0 {
		t.Errorf("executor render calls after local hit = %d, want 0", executor.calls)
	}
}

// TestLocalizedClipRenderer_DurableHydrationFailureFallsBackToRender verifies
// the safety direction: an unreachable object store, a stale locator, or a
// boundary without a materializer is a MISS, never a failed render or a hit
// built from unverified bytes.
func TestLocalizedClipRenderer_DurableHydrationFailureFallsBackToRender(t *testing.T) {
	payload := []byte("durable-certified-render")
	sha := digest.SHA256String(string(payload))
	plan := validPlan()
	cache := &memoryRenderReuseCache{artifact: &ReusedRenderArtifact{
		Fingerprint: RenderReuseKey(plan, validSubtitleAsset()),
		LocalPath:   filepath.Join(t.TempDir(), "cleaned-up.mp4"),
		StorageKey:  sha,
		ArtifactURL: "https://store.example/objects/" + sha,
		SHA256:      sha,
		SizeBytes:   int64(len(payload)),
		DurationMS:  8432,
	}}
	executor := &hydratingRenderPlanExecutor{
		fakeRenderPlanExecutor: &fakeRenderPlanExecutor{facts: validRenderFacts()},
		payload:                payload,
		hydrateErr:             errors.New("object store unavailable"),
	}
	r := newTestRenderer(t, &fakeRendererCompiler{plan: render.RenderPlan{OutputPath: "/tmp/renders/clip-1.es.mp4"}}, newTestWire(t, &fakeSubtitleResolver{track: matchingTrack()}, &fakeSubtitleCompiler{asset: validSubtitleAsset()}), executor).
		WithRenderReuseCache(cache).
		WithRenderReuseDir(t.TempDir())

	got, err := r.Render(context.Background(), plan)
	if err != nil {
		t.Fatalf("Render must fall back to a fresh render, got error: %v", err)
	}
	if executor.calls != 1 {
		t.Fatalf("executor render calls = %d, want 1 after a failed hydration", executor.calls)
	}
	if got.Reused || got.RenderSource != RenderSourceFreshGPU {
		t.Errorf("reused=%v source=%q, want false/%q", got.Reused, got.RenderSource, RenderSourceFreshGPU)
	}
}

// TestLocalizedClipRenderer_RejectsInvalidPlan verifies a plan that fails
// Validate never reaches compile (fail-closed before any work).
func TestLocalizedClipRenderer_RejectsInvalidPlan(t *testing.T) {
	r := newTestRenderer(t, &fakeRendererCompiler{}, newTestWire(t, &fakeSubtitleResolver{track: matchingTrack()}, &fakeSubtitleCompiler{asset: validSubtitleAsset()}), &fakeRenderPlanExecutor{facts: validRenderFacts()})

	plan := validPlan()
	plan.Fingerprint = "bogus"
	if _, err := r.Render(context.Background(), plan); err == nil {
		t.Fatal("Render must reject an invalid plan")
	}
}

// TestLocalizedClipRenderer_PropagatesCompilerError verifies a compile failure
// is surfaced, not swallowed.
func TestLocalizedClipRenderer_PropagatesCompilerError(t *testing.T) {
	r := newTestRenderer(t, &fakeRendererCompiler{err: errors.New("compile boom")}, newTestWire(t, &fakeSubtitleResolver{track: matchingTrack()}, &fakeSubtitleCompiler{asset: validSubtitleAsset()}), &fakeRenderPlanExecutor{facts: validRenderFacts()})

	if _, err := r.Render(context.Background(), validPlan()); err == nil {
		t.Fatal("Render must propagate a compiler error")
	}
}

// TestLocalizedClipRenderer_PropagatesWireError verifies a subtitle-wire
// failure (hash mismatch) is surfaced before any render.
func TestLocalizedClipRenderer_PropagatesWireError(t *testing.T) {
	track := matchingTrack()
	track.TextHash = "different-hash"
	r := newTestRenderer(t, &fakeRendererCompiler{}, newTestWire(t, &fakeSubtitleResolver{track: track}, &fakeSubtitleCompiler{asset: validSubtitleAsset()}), &fakeRenderPlanExecutor{facts: validRenderFacts()})

	if _, err := r.Render(context.Background(), validPlan()); err == nil {
		t.Fatal("Render must propagate a subtitle-wire error")
	}
}

// TestLocalizedClipRenderer_PropagatesExecutorError verifies a render-boundary
// failure is surfaced, not swallowed.
func TestLocalizedClipRenderer_PropagatesExecutorError(t *testing.T) {
	r := newTestRenderer(t, &fakeRendererCompiler{}, newTestWire(t, &fakeSubtitleResolver{track: matchingTrack()}, &fakeSubtitleCompiler{asset: validSubtitleAsset()}), &fakeRenderPlanExecutor{err: errors.New("rust crashed")})

	if _, err := r.Render(context.Background(), validPlan()); err == nil {
		t.Fatal("Render must propagate an executor error")
	}
}

// TestLocalizedClipRenderer_RejectsIncompleteFacts verifies the RENDERED
// state is never reached without verified bytes + media facts.
func TestLocalizedClipRenderer_RejectsIncompleteFacts(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*RenderFacts)
	}{
		{"empty path", func(f *RenderFacts) { f.LocalPath = "" }},
		{"empty sha", func(f *RenderFacts) { f.SHA256 = "" }},
		{"invalid sha", func(f *RenderFacts) { f.SHA256 = "not-hex" }},
		{"zero size", func(f *RenderFacts) { f.SizeBytes = 0 }},
		{"zero duration", func(f *RenderFacts) { f.DurationMS = 0 }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			facts := validRenderFacts()
			tc.mutate(&facts)
			r := newTestRenderer(t, &fakeRendererCompiler{}, newTestWire(t, &fakeSubtitleResolver{track: matchingTrack()}, &fakeSubtitleCompiler{asset: validSubtitleAsset()}), &fakeRenderPlanExecutor{facts: facts})

			if _, err := r.Render(context.Background(), validPlan()); err == nil {
				t.Fatalf("Render must reject %s", tc.name)
			}
		})
	}
}

// TestLocalizedClipRenderer_NilDepsFailConstruction verifies the renderer
// cannot be built without all three dependencies.
func TestLocalizedClipRenderer_NilDepsFailConstruction(t *testing.T) {
	wire := newTestWire(t, &fakeSubtitleResolver{track: matchingTrack()}, &fakeSubtitleCompiler{asset: validSubtitleAsset()})
	compiler := &fakeRendererCompiler{}
	executor := &fakeRenderPlanExecutor{facts: validRenderFacts()}

	if _, err := NewLocalizedClipRenderer(nil, wire, executor); err == nil {
		t.Fatal("NewLocalizedClipRenderer must reject a nil compiler")
	}
	if _, err := NewLocalizedClipRenderer(compiler, nil, executor); err == nil {
		t.Fatal("NewLocalizedClipRenderer must reject a nil wire")
	}
	if _, err := NewLocalizedClipRenderer(compiler, wire, nil); err == nil {
		t.Fatal("NewLocalizedClipRenderer must reject a nil executor")
	}
}

// TestLocalizedClipRenderer_NilReceiverFailsClosed verifies calling Render on
// a nil renderer is a typed failure, not a panic.
func TestLocalizedClipRenderer_NilReceiverFailsClosed(t *testing.T) {
	var r *LocalizedClipRenderer
	if _, err := r.Render(context.Background(), validPlan()); err == nil {
		t.Fatal("Render on a nil renderer must fail")
	}
}

// TestLocalizedClipRenderer_InterfaceSatisfaction asserts the scheduler's
// RenderFunc seam is satisfied by the renderer's Render method.
func TestLocalizedClipRenderer_InterfaceSatisfaction(t *testing.T) {
	var _ RenderFunc = (&LocalizedClipRenderer{}).Render
}

// fakeExtendedRenderPlanExecutor implements the full-fidelity executor seam,
// recording the RenderOptions it received.
type fakeExtendedRenderPlanExecutor struct {
	facts   RenderFacts
	err     error
	gotOpts RenderOptions
	gotSub  *SubtitleAsset
}

func (f *fakeExtendedRenderPlanExecutor) Execute(_ context.Context, _ render.RenderPlan, _ *SubtitleAsset) (RenderFacts, error) {
	return f.facts, f.err
}

func (f *fakeExtendedRenderPlanExecutor) ExecuteExtended(_ context.Context, _ render.RenderPlan, s *SubtitleAsset, opts RenderOptions) (RenderFacts, error) {
	f.gotSub = s
	f.gotOpts = opts
	if f.err != nil {
		return RenderFacts{}, f.err
	}
	return f.facts, nil
}

// TestLocalizedClipRenderer_ExtendedExecutorReceivesAllVisualLayers verifies
// background + subtitle style ride the same render_clip invocation as the
// watermark — nothing is dropped on the full-fidelity path.
func TestLocalizedClipRenderer_ExtendedExecutorReceivesAllVisualLayers(t *testing.T) {
	compiler := &fakeRendererCompiler{plan: render.RenderPlan{OutputPath: "/tmp/renders/clip-1.es.mp4"}}
	wire := newTestWire(t, &fakeSubtitleResolver{track: matchingTrack()}, &fakeSubtitleCompiler{asset: validSubtitleAsset()})
	executor := &fakeExtendedRenderPlanExecutor{facts: validRenderFacts()}
	r := newTestRenderer(t, compiler, wire, executor)

	plan := validPlan()
	plan.Background = &cliprender.MaterializedAsset{
		AssetID:   "asset-bg",
		LocalPath: "/scratch/asset-bg.mp4",
		SHA256:    strings.Repeat("f", 64),
	}
	plan.BackgroundMode = cliprender.BackgroundModeAsset
	plan.BackgroundKind = cliprender.BackgroundKindVideo
	plan.SubtitlesStyle = &scriptpkg.VideoVisualStyleSpec{
		Color:      "#FFFFFF",
		FontSizePX: 54,
		Shadow:     &scriptpkg.VideoShadowSpec{Opacity: 0.7, BlurPX: 10, OffsetY: 5},
	}
	plan.Fingerprint = Fingerprint(plan)

	if _, err := r.Render(context.Background(), plan); err != nil {
		t.Fatalf("Render: %v", err)
	}
	if executor.gotOpts.Background != plan.Background || executor.gotOpts.BackgroundMode != cliprender.BackgroundModeAsset {
		t.Fatalf("background not passed: %+v", executor.gotOpts)
	}
	if executor.gotOpts.BackgroundKind != cliprender.BackgroundKindVideo {
		t.Fatalf("background kind not passed: %q", executor.gotOpts.BackgroundKind)
	}
	if executor.gotOpts.SubtitlesStyle == nil || executor.gotOpts.SubtitlesStyle.Color != "#FFFFFF" || executor.gotOpts.SubtitlesStyle.FontSizePX != 54 {
		t.Fatalf("subtitle style not passed: %+v", executor.gotOpts.SubtitlesStyle)
	}
	if executor.gotSub == nil || executor.gotSub.SHA256 != validSubtitleAsset().SHA256 {
		t.Fatalf("subtitle asset not passed: %+v", executor.gotSub)
	}
}

// TestLocalizedClipRenderer_LegacyWatermarkExecutorStillReceivesWatermark
// verifies a watermark-only executor keeps working: the sealed WatermarkSpec
// (incl. text overlays) still reaches the renderer on the legacy path.
type fakeWatermarkOnlyExecutor struct {
	facts   RenderFacts
	err     error
	gotWM   *cliprender.MaterializedAsset
	gotSpec *cliprender.WatermarkSpec
}

func (f *fakeWatermarkOnlyExecutor) Execute(_ context.Context, _ render.RenderPlan, _ *SubtitleAsset) (RenderFacts, error) {
	return f.facts, f.err
}

func (f *fakeWatermarkOnlyExecutor) ExecuteWithWatermark(_ context.Context, _ render.RenderPlan, _ *SubtitleAsset, wm *cliprender.MaterializedAsset, spec *cliprender.WatermarkSpec) (RenderFacts, error) {
	f.gotWM = wm
	f.gotSpec = spec
	if f.err != nil {
		return RenderFacts{}, f.err
	}
	return f.facts, nil
}

func TestLocalizedClipRenderer_LegacyWatermarkExecutorStillReceivesWatermark(t *testing.T) {
	compiler := &fakeRendererCompiler{plan: render.RenderPlan{OutputPath: "/tmp/renders/clip-1.es.mp4"}}
	wire := newTestWire(t, &fakeSubtitleResolver{track: matchingTrack()}, &fakeSubtitleCompiler{asset: validSubtitleAsset()})
	executor := &fakeWatermarkOnlyExecutor{facts: validRenderFacts()}
	r := newTestRenderer(t, compiler, wire, executor)

	plan := validPlan()
	plan.Watermark = &cliprender.MaterializedAsset{
		AssetID:   "asset-wm",
		LocalPath: "/scratch/asset-wm.png",
		SHA256:    strings.Repeat("e", 64),
	}
	plan.WatermarkSpec = &cliprender.WatermarkSpec{Enabled: true, AssetID: "asset-wm", Position: cliprender.PositionTopRight, Opacity: 0.9, MarginPX: 24}
	plan.Fingerprint = Fingerprint(plan)

	if _, err := r.Render(context.Background(), plan); err != nil {
		t.Fatalf("Render: %v", err)
	}
	if executor.gotWM != plan.Watermark || executor.gotSpec != plan.WatermarkSpec {
		t.Fatalf("watermark not passed on legacy path: wm=%+v spec=%+v", executor.gotWM, executor.gotSpec)
	}
}

// TestLocalizedClipRenderer_BypassRenderReuseForcesFreshRender pins the
// targeted invalidation scope "render": the content-addressed reuse cache is
// skipped even when a certified entry exists, and the executor runs again.
func TestLocalizedClipRenderer_BypassRenderReuseForcesFreshRender(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "clip-1.es.mp4")
	payload := []byte("certified-render")
	if err := os.WriteFile(path, payload, 0o644); err != nil {
		t.Fatal(err)
	}
	facts := validRenderFacts()
	facts.LocalPath = path
	facts.SHA256 = digest.SHA256String(string(payload))
	facts.SizeBytes = int64(len(payload))
	cache := &memoryRenderReuseCache{}
	executor := &fakeRenderPlanExecutor{facts: facts}
	r := newTestRenderer(t, &fakeRendererCompiler{plan: render.RenderPlan{OutputPath: path}}, newTestWire(t, &fakeSubtitleResolver{track: matchingTrack()}, &fakeSubtitleCompiler{asset: validSubtitleAsset()}), executor).WithRenderReuseCache(cache)

	plan := validPlan()
	if _, err := r.Render(context.Background(), plan); err != nil {
		t.Fatalf("first render: %v", err)
	}
	plan.BypassRenderReuse = true
	bypassed, err := r.Render(context.Background(), plan)
	if err != nil {
		t.Fatalf("bypassed render: %v", err)
	}
	if executor.calls != 2 {
		t.Fatalf("executor calls = %d, want 2 (bypass must not reuse the cached render)", executor.calls)
	}
	if bypassed.Reused {
		t.Fatalf("bypassed render reused cached artifact: %+v", bypassed)
	}
}
