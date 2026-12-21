package localization

import (
	"context"

	capabilityaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	"strings"
	"testing"
)

func TestFingerprintAndRevisionIncludeSourceWindow(t *testing.T) {
	base := LocalizedClipPlan{
		Version: LocalizedClipPlanVersion, JobID: "job", SceneID: "s1", ClipID: "clip-1",
		SourceAssetID: "asset-1", SourceSHA256: strings.Repeat("a", 64),
		SourceLanguage: "it", TargetLanguage: "it",
		SubtitleTrackID: 1, SubtitleSHA256: "b", TranscriptTrackID: 1, TranscriptSHA256: "b",
		SubtitleStyleHash: "style", DurationMS: 28_000, SourceInMS: 0, SourceOutMS: 28_000,
		OutputProfileHash: "profile", RendererVersion: "v1",
	}
	later := base
	later.SourceInMS = 10_000
	later.SourceOutMS = 38_000

	base.Fingerprint = Fingerprint(base)
	later.Fingerprint = Fingerprint(later)
	fpA := base.Fingerprint
	fpB := later.Fingerprint
	if fpA == fpB {
		t.Fatalf("different source windows share fingerprint %q", fpA)
	}
	revA := localizedRevision(base)
	revB := localizedRevision(later)
	if revA == revB {
		t.Fatalf("different source windows share revision %q", revA)
	}
	compiler, err := NewLocalizedClipCompiler(staticSourceResolver{}, CompilerConfig{WorkDir: "/renders"})
	if err != nil {
		t.Fatalf("compiler: %v", err)
	}
	pathA, err := compiler.outputPath(base)
	if err != nil {
		t.Fatalf("outputPath base: %v", err)
	}
	pathB, err := compiler.outputPath(later)
	if err != nil {
		t.Fatalf("outputPath later: %v", err)
	}
	if pathA == pathB {
		t.Fatalf("different source windows share output path %q", pathA)
	}
}

func TestCompilerTimelineStartsAtSourceWindow(t *testing.T) {
	src := SourceFacts{
		AssetID: "asset-1", LocalPath: "/tmp/source.mp4",
		SHA256: strings.Repeat("a", 64), DurationMS: 60_000, FrameRate: capabilityaudio.FrameRate{Numerator: 30, Denominator: 1},
	}
	compiler, err := NewLocalizedClipCompiler(staticSourceResolver{src: src}, CompilerConfig{WorkDir: t.TempDir(), EncoderPolicyHash: strings.Repeat("e", 64)})
	if err != nil {
		t.Fatalf("compiler: %v", err)
	}
	plan := LocalizedClipPlan{
		Version: LocalizedClipPlanVersion, JobID: "job", SceneID: "s1", ClipID: "clip-1",
		SourceAssetID: "asset-1", SourceSHA256: src.SHA256,
		SourceLanguage: "it", TargetLanguage: "it",
		SubtitleTrackID: 1, SubtitleSHA256: "b", TranscriptTrackID: 1, TranscriptSHA256: "b",
		SubtitleStyleHash: "style", DurationMS: 28_000, SourceInMS: 12_000, SourceOutMS: 40_000,
		OutputProfileHash: "profile", RendererVersion: "v1",
	}
	plan.Fingerprint = Fingerprint(plan)
	compiled, err := compiler.Compile(context.Background(), plan)
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	if len(compiled.Timeline.Segments) != 1 {
		t.Fatalf("segments = %d, want 1", len(compiled.Timeline.Segments))
	}
	segment := compiled.Timeline.Segments[0]
	if segment.Video.SourceInUS != 12_000_000 {
		t.Fatalf("source_in_us = %d, want 12000000", segment.Video.SourceInUS)
	}
	if segment.DurationUS != 28_000_000 {
		t.Fatalf("duration_us = %d, want 28000000", segment.DurationUS)
	}
}

type staticSourceResolver struct{ src SourceFacts }

func (r staticSourceResolver) ResolveSource(context.Context, string) (SourceFacts, error) {
	return r.src, nil
}
