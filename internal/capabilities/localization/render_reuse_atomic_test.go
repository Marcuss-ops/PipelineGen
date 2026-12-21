package localization

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/render"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
)

// V28-01 legacy read: a cache row that still points to an old MP4 path whose
// bytes match the receipt must migrate by a verified COPY to the canonical
// variants/v2 path, and the old file must remain untouched.
func TestLocalizedClipRenderer_MigratesVerifiedLegacyPathWithoutRenamingOldFile(t *testing.T) {
	payload := []byte("certified legacy render bytes")
	sha := digest.SHA256String(string(payload))
	legacyDir := t.TempDir()
	legacyPath := filepath.Join(legacyDir, "clip-1.es.mp4")
	if err := os.WriteFile(legacyPath, payload, 0o600); err != nil {
		t.Fatal(err)
	}
	plan := validPlan()
	cache := &memoryRenderReuseCache{artifact: &ReusedRenderArtifact{
		Fingerprint: RenderReuseKey(plan, validSubtitleAsset()),
		LocalPath:   legacyPath,
		SHA256:      sha,
		SizeBytes:   int64(len(payload)),
		DurationMS:  8432,
	}}
	executor := &fakeRenderPlanExecutor{facts: validRenderFacts()}
	reuseDir := t.TempDir()
	r := newTestRenderer(t, &fakeRendererCompiler{plan: render.RenderPlan{OutputPath: "/tmp/renders/old.mp4"}},
		newTestWire(t, &fakeSubtitleResolver{track: matchingTrack()}, &fakeSubtitleCompiler{asset: validSubtitleAsset()}), executor).
		WithRenderReuseCache(cache).
		WithRenderReuseDir(reuseDir)

	got, err := r.Render(context.Background(), plan)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if executor.calls != 0 {
		t.Fatalf("executor calls = %d, want 0 (verified legacy cache hit)", executor.calls)
	}
	canonical, err := VariantOutputPath(reuseDir, plan)
	if err != nil {
		t.Fatalf("VariantOutputPath: %v", err)
	}
	if got.LocalPath != canonical {
		t.Fatalf("LocalPath = %q, want canonical %q", got.LocalPath, canonical)
	}
	migrated, err := os.ReadFile(canonical)
	if err != nil || string(migrated) != string(payload) {
		t.Fatalf("migrated bytes = %q/%v, want certified payload", migrated, err)
	}
	old, err := os.ReadFile(legacyPath)
	if err != nil || string(old) != string(payload) {
		t.Fatalf("legacy file must remain untouched, got %q/%v", old, err)
	}
	if cache.artifact.LocalPath != canonical {
		t.Fatalf("receipt path = %q, want %q after verified migration", cache.artifact.LocalPath, canonical)
	}
}

// V28-01 legacy read: when the old path no longer matches the receipt digest it
// must not be migrated or used; the renderer regenerates only that variant.
func TestLocalizedClipRenderer_LegacyDigestMismatchDoesNotMigrate(t *testing.T) {
	legacyDir := t.TempDir()
	legacyPath := filepath.Join(legacyDir, "clip-1.es.mp4")
	if err := os.WriteFile(legacyPath, []byte("mutated old bytes"), 0o600); err != nil {
		t.Fatal(err)
	}
	plan := validPlan()
	certified := []byte("original certified bytes")
	cache := &memoryRenderReuseCache{artifact: &ReusedRenderArtifact{
		Fingerprint: RenderReuseKey(plan, validSubtitleAsset()),
		LocalPath:   legacyPath,
		SHA256:      digest.SHA256String(string(certified)),
		SizeBytes:   int64(len(certified)),
		DurationMS:  8432,
	}}
	executor := &fakeRenderPlanExecutor{facts: validRenderFacts()}
	reuseDir := t.TempDir()
	r := newTestRenderer(t, &fakeRendererCompiler{plan: render.RenderPlan{OutputPath: "/tmp/renders/old.mp4"}},
		newTestWire(t, &fakeSubtitleResolver{track: matchingTrack()}, &fakeSubtitleCompiler{asset: validSubtitleAsset()}), executor).
		WithRenderReuseCache(cache).
		WithRenderReuseDir(reuseDir)

	if _, err := r.Render(context.Background(), plan); err != nil {
		t.Fatalf("Render: %v", err)
	}
	if executor.calls != 1 {
		t.Fatalf("executor calls = %d, want 1 (legacy mismatch must regenerate)", executor.calls)
	}
	canonical, err := VariantOutputPath(reuseDir, plan)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(canonical); !os.IsNotExist(err) {
		t.Fatalf("mismatched legacy bytes were migrated to %q (err=%v)", canonical, err)
	}
}

// V28-01 cache hydration: a cached artifact must not overwrite a different
// result already present at the canonical variant path.
func TestLocalizedClipRenderer_HydrationDoesNotReplaceDifferentBytes(t *testing.T) {
	payload := []byte("certified durable render")
	sha := digest.SHA256String(string(payload))
	plan := validPlan()
	reuseDir := t.TempDir()
	canonical, err := VariantOutputPath(reuseDir, plan)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(canonical), 0o755); err != nil {
		t.Fatal(err)
	}
	different := []byte("another variant already published here")
	if err := os.WriteFile(canonical, different, 0o600); err != nil {
		t.Fatal(err)
	}
	cache := &memoryRenderReuseCache{artifact: &ReusedRenderArtifact{
		Fingerprint: RenderReuseKey(plan, validSubtitleAsset()),
		LocalPath:   filepath.Join(t.TempDir(), "gone.mp4"),
		SHA256:      sha,
		SizeBytes:   int64(len(payload)),
		DurationMS:  8432,
		ArtifactURL: "https://store.example/objects/" + sha,
	}}
	executor := &hydratingRenderPlanExecutor{
		fakeRenderPlanExecutor: &fakeRenderPlanExecutor{facts: validRenderFacts()},
		payload:                payload,
	}
	r := newTestRenderer(t, &fakeRendererCompiler{plan: render.RenderPlan{OutputPath: "/tmp/renders/old.mp4"}},
		newTestWire(t, &fakeSubtitleResolver{track: matchingTrack()}, &fakeSubtitleCompiler{asset: validSubtitleAsset()}), executor).
		WithRenderReuseCache(cache).
		WithRenderReuseDir(reuseDir)

	got, err := r.Render(context.Background(), plan)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if executor.hydrateCalls != 1 {
		t.Fatalf("hydrate calls = %d, want 1", executor.hydrateCalls)
	}
	if executor.calls != 1 || got.Reused {
		t.Fatalf("conflicting destination must fall back to fresh render (calls=%d reused=%v)", executor.calls, got.Reused)
	}
	still, err := os.ReadFile(canonical)
	if err != nil || string(still) != string(different) {
		t.Fatalf("existing canonical bytes were replaced: got %q/%v, want %q", still, err, different)
	}
}

// V28-01 receipt ordering: a failed publication must not leave a stored cache
// receipt pointing at a destination that was never published.
func TestLocalizedClipRenderer_DurableHydrationRejectsNonMatchingPayload(t *testing.T) {
	payload := []byte("certified durable render")
	sha := digest.SHA256String(string(payload))
	plan := validPlan()
	reuseDir := t.TempDir()
	cache := &memoryRenderReuseCache{artifact: &ReusedRenderArtifact{
		Fingerprint: RenderReuseKey(plan, validSubtitleAsset()),
		LocalPath:   filepath.Join(t.TempDir(), "gone.mp4"),
		SHA256:      sha,
		SizeBytes:   int64(len(payload)),
		DurationMS:  8432,
		ArtifactURL: "https://store.example/objects/" + sha,
	}}
	executor := &hydratingRenderPlanExecutor{
		fakeRenderPlanExecutor: &fakeRenderPlanExecutor{facts: validRenderFacts()},
		payload:                []byte("tampered download"),
	}
	r := newTestRenderer(t, &fakeRendererCompiler{plan: render.RenderPlan{OutputPath: "/tmp/renders/old.mp4"}},
		newTestWire(t, &fakeSubtitleResolver{track: matchingTrack()}, &fakeSubtitleCompiler{asset: validSubtitleAsset()}), executor).
		WithRenderReuseCache(cache).
		WithRenderReuseDir(reuseDir)

	if _, err := r.Render(context.Background(), plan); err != nil {
		t.Fatalf("Render: %v", err)
	}
	if executor.calls != 1 {
		t.Fatalf("executor calls = %d, want 1 after rejected hydration", executor.calls)
	}
	canonical, err := VariantOutputPath(reuseDir, plan)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(canonical); !os.IsNotExist(err) {
		t.Fatalf("tampered bytes reached canonical path %q", canonical)
	}
	if !strings.HasPrefix(canonical, filepath.Join(reuseDir, "variants", "v2")) {
		t.Fatalf("canonical path %q is outside variants/v2", canonical)
	}
}
