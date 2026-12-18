package localization

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/render"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
	kernelmedia "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
)

type mapRenderReuseCache struct {
	rows map[string]ReusedRenderArtifact
}

func (c *mapRenderReuseCache) Lookup(_ context.Context, fingerprint string) (*ReusedRenderArtifact, bool, error) {
	if c == nil || c.rows == nil {
		return nil, false, nil
	}
	row, ok := c.rows[fingerprint]
	if !ok {
		return nil, false, nil
	}
	copy := row
	return &copy, true, nil
}

func (c *mapRenderReuseCache) Store(_ context.Context, artifact ReusedRenderArtifact) error {
	if c.rows == nil {
		c.rows = map[string]ReusedRenderArtifact{}
	}
	c.rows[artifact.Fingerprint] = artifact
	return nil
}

func variantPlan(avcc string) LocalizedClipPlan {
	plan := validPlan()
	plan.VideoOnly = true
	plan.RequiredExtradataSHA256 = avcc
	plan.Fingerprint = Fingerprint(plan)
	return plan
}

func variantRow(t *testing.T, plan LocalizedClipPlan, avcc string) ReusedRenderArtifact {
	t.Helper()
	dir := t.TempDir()
	payload := []byte("certified-variant:" + avcc)
	path := filepath.Join(dir, "variant.mp4")
	if err := os.WriteFile(path, payload, 0o600); err != nil {
		t.Fatal(err)
	}
	return ReusedRenderArtifact{
		Fingerprint:        RenderReuseKey(plan, validSubtitleAsset()),
		LocalPath:          path,
		SHA256:             digest.SHA256String(string(payload)),
		SizeBytes:          int64(len(payload)),
		DurationMS:         plan.DurationMS,
		FrameCount:         256,
		DurationUS:         plan.DurationMS * 1000,
		ProfileID:          kernelmedia.OverlayVideoOnlyProfileID,
		CopyEligible:       true,
		FirstFrameKeyframe: true,
		ClosedGOP:          true,
		ExtradataSHA256:    avcc,
	}
}

func TestRenderReuseKeySeparatesRequiredExtradataVariants(t *testing.T) {
	canonical := variantPlan(kernelmedia.CanonicalVideoExtradataSHA256)
	native := variantPlan(kernelmedia.NVENCVideoExtradataSHA256)
	if canonical.Fingerprint == native.Fingerprint {
		t.Fatal("plans with different required avcC fingerprints collided")
	}
	keyA := RenderReuseKey(canonical, validSubtitleAsset())
	keyB := RenderReuseKey(native, validSubtitleAsset())
	if keyA == keyB {
		t.Fatal("reuse key did not separate the required avcC variants")
	}
	if !strings.Contains(keyA, ":avcc:"+kernelmedia.CanonicalVideoExtradataSHA256) {
		t.Fatalf("reuse key %q does not name the required avcC", keyA)
	}
}

func TestLocalizedClipRendererReusesMatchingVariantAndMissesTheOther(t *testing.T) {
	canonicalAVCC := kernelmedia.CanonicalVideoExtradataSHA256
	nativeAVCC := strings.Repeat("f", 64)
	canonicalPlan := variantPlan(canonicalAVCC)
	nativePlan := variantPlan(nativeAVCC)

	cache := &mapRenderReuseCache{rows: map[string]ReusedRenderArtifact{
		RenderReuseKey(canonicalPlan, validSubtitleAsset()): variantRow(t, canonicalPlan, canonicalAVCC),
		RenderReuseKey(nativePlan, validSubtitleAsset()):    variantRow(t, nativePlan, nativeAVCC),
	}}
	for _, order := range [][2]LocalizedClipPlan{{canonicalPlan, nativePlan}, {nativePlan, canonicalPlan}} {
		for _, plan := range order {
			executor := &fakeRenderPlanExecutor{facts: validRenderFacts()}
			r := newTestRenderer(t,
				&fakeRendererCompiler{plan: render.RenderPlan{OutputPath: "/tmp/renders/clip-1.mp4"}},
				newTestWire(t, &fakeSubtitleResolver{track: matchingTrack()}, &fakeSubtitleCompiler{asset: validSubtitleAsset()}),
				executor,
			).WithRenderReuseCache(cache)
			got, err := r.Render(context.Background(), plan)
			if err != nil {
				t.Fatalf("Render %s: %v", plan.RequiredExtradataSHA256, err)
			}
			if executor.calls != 0 {
				t.Fatalf("cache hit for %s invoked the executor %d times", plan.RequiredExtradataSHA256, executor.calls)
			}
			if got.ExtradataSHA256 != plan.RequiredExtradataSHA256 || !got.Reused {
				t.Fatalf("served variant %q (reused=%t), want %q", got.ExtradataSHA256, got.Reused, plan.RequiredExtradataSHA256)
			}
		}
	}
}

func TestLocalizedClipRendererMissingOrWrongVariantIsATargetedMiss(t *testing.T) {
	canonicalAVCC := kernelmedia.CanonicalVideoExtradataSHA256
	nativeAVCC := strings.Repeat("f", 64)
	plan := variantPlan(canonicalAVCC)

	cases := []struct {
		name string
		row  ReusedRenderArtifact
	}{
		{
			name: "wrong avcC row under key",
			row: func() ReusedRenderArtifact {
				r := variantRow(t, plan, nativeAVCC)
				r.Fingerprint = RenderReuseKey(plan, validSubtitleAsset())
				return r
			}(),
		},
		{
			name: "legacy row without certificate",
			row: func() ReusedRenderArtifact {
				r := variantRow(t, plan, "")
				r.Fingerprint = RenderReuseKey(plan, validSubtitleAsset())
				r.CopyEligible = false
				r.ClosedGOP = false
				r.FirstFrameKeyframe = false
				r.FrameCount = 0
				return r
			}(),
		},
		{
			name: "short window",
			row:  func() ReusedRenderArtifact { r := variantRow(t, plan, canonicalAVCC); r.FrameCount = 48; return r }(),
		},
		{
			name: "wrong profile",
			row: func() ReusedRenderArtifact {
				r := variantRow(t, plan, canonicalAVCC)
				r.ProfileID = "SOME_OTHER_PROFILE"
				return r
			}(),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cache := &mapRenderReuseCache{rows: map[string]ReusedRenderArtifact{
				RenderReuseKey(plan, validSubtitleAsset()): tc.row,
			}}
			facts := validRenderFacts()
			facts.ProfileID = kernelmedia.OverlayVideoOnlyProfileID
			facts.CopyEligible = true
			facts.ClosedGOP = true
			facts.FirstFrameKeyframe = true
			facts.FrameCount = 256
			facts.DurationUS = plan.DurationMS * 1000
			facts.ExtradataSHA256 = canonicalAVCC
			executor := &fakeRenderPlanExecutor{facts: facts}
			r := newTestRenderer(t,
				&fakeRendererCompiler{plan: render.RenderPlan{OutputPath: "/tmp/renders/clip-1.mp4"}},
				newTestWire(t, &fakeSubtitleResolver{track: matchingTrack()}, &fakeSubtitleCompiler{asset: validSubtitleAsset()}),
				executor,
			).WithRenderReuseCache(cache)
			got, err := r.Render(context.Background(), plan)
			if err != nil {
				t.Fatalf("Render: %v", err)
			}
			if executor.calls != 1 {
				t.Fatalf("executor calls = %d, want 1 (incompatible row must be a miss)", executor.calls)
			}
			if got.Reused || got.ExtradataSHA256 != canonicalAVCC {
				t.Fatalf("miss returned reused=%t avcC=%q", got.Reused, got.ExtradataSHA256)
			}
		})
	}
}

func TestLocalizedClipRendererRejectsFreshRenderOfWrongVariant(t *testing.T) {
	canonicalAVCC := kernelmedia.CanonicalVideoExtradataSHA256
	nativeAVCC := strings.Repeat("f", 64)
	plan := variantPlan(canonicalAVCC)
	dir := t.TempDir()
	path := dir + "/wrong.mp4"
	payload := []byte("wrong-variant-bytes")
	if err := os.WriteFile(path, payload, 0o600); err != nil {
		t.Fatal(err)
	}
	facts := validRenderFacts()
	facts.LocalPath = path
	facts.SHA256 = digest.SHA256String(string(payload))
	facts.SizeBytes = int64(len(payload))
	facts.ProfileID = kernelmedia.OverlayVideoOnlyProfileID
	facts.CopyEligible = true
	facts.ClosedGOP = true
	facts.FirstFrameKeyframe = true
	facts.FrameCount = 256
	facts.DurationUS = plan.DurationMS * 1000
	facts.ExtradataSHA256 = nativeAVCC
	cache := &mapRenderReuseCache{}
	executor := &fakeRenderPlanExecutor{facts: facts}
	r := newTestRenderer(t,
		&fakeRendererCompiler{plan: render.RenderPlan{OutputPath: path}},
		newTestWire(t, &fakeSubtitleResolver{track: matchingTrack()}, &fakeSubtitleCompiler{asset: validSubtitleAsset()}),
		executor,
	).WithRenderReuseCache(cache)
	got, err := r.Render(context.Background(), plan)
	if err == nil {
		t.Fatal("a render with an incompatible avcC must fail closed")
	}
	if got.Status != LocalizedClipFailed {
		t.Fatalf("status = %q, want failed", got.Status)
	}
	if len(cache.rows) != 0 {
		t.Fatalf("incompatible bytes were written to the reuse cache: %v", cache.rows)
	}
}
