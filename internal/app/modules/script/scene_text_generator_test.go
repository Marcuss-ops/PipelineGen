package script

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	processor "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/adapters/processor"

	capabilityaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	scriptgen "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts"
	scriptaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/audio"
	scriptports "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/ports"
	scenetimeline "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/timeline"
	scriptusecase "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/usecase"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/usecase/gencore"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/workunits"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset/detail"
	mediadomain "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

type captureSourceResolver struct {
	got scriptpkg.SourceSpec
}

func (r *captureSourceResolver) Resolve(_ context.Context, src scriptpkg.SourceSpec, _ scriptpkg.SourceResolutionContext) (*scriptpkg.ResolvedSource, error) {
	r.got = src
	return &scriptpkg.ResolvedSource{Type: src.Type, Topic: src.Topic, SourceText: "resolved research source"}, nil
}

func TestSceneTextGeneratorResolveVidRushPlanPreservesResearchPolicy(t *testing.T) {
	capture := &captureSourceResolver{}
	registry := processor.NewSourceRegistry(nil)
	if !registry.Register(scriptpkg.SourceResearch, capture) {
		t.Fatal("register research resolver")
	}
	registry.Freeze()

	generator := &SceneTextGenerator{Registry: registry}
	req := scriptgen.GenerateRequest{
		SourceLanguage: "it",
		Source: scriptgen.Source{
			Type:         scriptgen.SourceType(scriptpkg.SourceResearch),
			Topic:        "Maya",
			Query:        "Maya archaeology",
			Search:       true,
			ForceRefresh: true,
			CachePolicy:  scriptpkg.SourceCachePolicy{Mode: scriptpkg.SourceCacheModeForceRefresh, Version: "research-v1"},
			Research:     scriptpkg.ResearchPolicy{MaxQueries: 4, MaxPages: 8, MinSources: 3, RequireCitations: true},
		},
		Title: "Maya research",
	}

	if _, err := generator.ResolveVidRushPlan(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	if !capture.got.Search || !capture.got.ForceRefresh {
		t.Fatalf("research search policy was lost at the wiring boundary: %+v", capture.got)
	}
	if capture.got.CachePolicy.Mode != scriptpkg.SourceCacheModeForceRefresh || capture.got.CachePolicy.Version != "research-v1" {
		t.Fatalf("research cache policy was lost at the wiring boundary: %+v", capture.got.CachePolicy)
	}
	if capture.got.Research.MaxQueries != 4 || capture.got.Research.MaxPages != 8 || capture.got.Research.MinSources != 3 || !capture.got.Research.RequireCitations {
		t.Fatalf("research policy was lost at the wiring boundary: %+v", capture.got.Research)
	}
}

func TestSceneTextGeneratorResolveVidRushPlanCarriesStockBindings(t *testing.T) {
	// The direct stock-binding gate (search + materialization) runs inside the
	// incremental VidRush coordinator against the resolved plan. A mixed
	// Milton-style payload whose stock folders were expanded at ingress must
	// reach that plan: without this projection every stock scene leaked into
	// provider image discovery and materialization.
	generator := &SceneTextGenerator{}
	req := scriptgen.GenerateRequest{
		SourceLanguage: "pt",
		Source:         scriptgen.Source{Type: scriptgen.SourceText, Topic: "topic"},
		StockBindings: []scriptpkg.StockBindingInput{
			{Index: 1, SceneID: "scene-1", SegmentID: "scene-1", FolderID: "folder-1", Source: "drive"},
		},
	}
	plan, err := generator.ResolveVidRushPlan(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.StockBindings) != 1 || plan.StockBindings[0].FolderID != "folder-1" {
		t.Fatalf("plan stock bindings = %+v, want the caller binding carried verbatim", plan.StockBindings)
	}
	if _, bound := scriptpkg.StockBindingForSegment(plan, nil, scriptpkg.VidRushSegmentResult{SegmentID: "scene-1", SceneID: "scene-1"}); !bound {
		t.Fatal("the gate helper must resolve scene-1 as stock-bound from the plan alone")
	}
}

func TestSceneTextGeneratorResolveVidRushPlanCarriesMediaPlan(t *testing.T) {
	generator := &SceneTextGenerator{}
	req := scriptgen.GenerateRequest{
		SourceLanguage: "en",
		Source:         scriptgen.Source{Type: scriptgen.SourceText, Topic: "topic"},
		Title:          "media-plan-title",
		MediaMode:      scriptpkg.MediaModeStockOnly,
		MediaPlan: mediadomain.MediaPlanSpec{
			ProviderPolicy: mediadomain.MediaProviderPolicy{Artlist: mediadomain.MediaToggleEnabled},
			Extraction:     mediadomain.MediaExtractionPolicy{Enabled: true, MaxEntitiesPerSegment: 9},
		},
	}

	plan, err := generator.ResolveVidRushPlan(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if plan == nil {
		t.Fatal("ResolveVidRushPlan returned nil plan")
	}
	if !plan.MediaPlan.ProviderPolicy.Artlist.AsBool() {
		t.Fatal("media plan provider policy must be propagated into the resolved plan")
	}
	if plan.MediaPlan.Extraction.MaxEntitiesPerSegment != 9 {
		t.Fatalf("extraction limits = %+v, want max entities 9", plan.MediaPlan.Extraction)
	}
	if plan.MediaMode != scriptpkg.MediaModeStockOnly {
		t.Fatalf("media mode = %q, want %q", plan.MediaMode, scriptpkg.MediaModeStockOnly)
	}
}

func TestSceneTextGeneratorResolveVidRushPlanResolvesCanonicalDriveFolderPrecedence(t *testing.T) {
	// The run-scoped artifact root (plan.DriveFolderID) is the explicit
	// render/artifact root and NOTHING else:
	//
	//	plan.DriveFolderID = req.Render.DriveFolderID (trimmed)
	//
	// This adapter never invents a media root: an absent render root
	// resolves to the empty string.
	base := func() scriptgen.GenerateRequest {
		return scriptgen.GenerateRequest{
			SourceLanguage: "en",
			Source:         scriptgen.Source{Type: scriptgen.SourceText, Topic: "topic"},
			Title:          "drive-output",
		}
	}
	cases := []struct {
		name string
		with func(*scriptgen.GenerateRequest)
		want string
	}{
		{
			name: "explicit render root is the plan root",
			with: func(req *scriptgen.GenerateRequest) {
				req.Render = scriptpkg.VideoRenderSpec{DriveFolderID: "render-root"}
			},
			want: "render-root",
		},
		{
			name: "absent render root resolves to empty",
			with: func(req *scriptgen.GenerateRequest) {
			},
			want: "",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := base()
			tc.with(&req)
			plan, err := (&SceneTextGenerator{}).ResolveVidRushPlan(context.Background(), req)
			if err != nil {
				t.Fatal(err)
			}
			if plan == nil || plan.DriveFolderID != tc.want {
				t.Fatalf("resolved Drive folder = %q, want %q", plan.DriveFolderID, tc.want)
			}
		})
	}
}

func TestSceneTextGeneratorResolveVidRushPlanFallsBackToRenderDriveFolder(t *testing.T) {
	generator := &SceneTextGenerator{}
	req := scriptgen.GenerateRequest{
		SourceLanguage: "en",
		Source:         scriptgen.Source{Type: scriptgen.SourceText, Topic: "topic"},
		Title:          "render-output",
		Render:         scriptpkg.VideoRenderSpec{DriveFolderID: "render-root"},
	}
	plan, err := generator.ResolveVidRushPlan(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if plan == nil || plan.DriveFolderID != "render-root" {
		t.Fatalf("resolved Drive folder = %q, want render-root", plan.DriveFolderID)
	}
}

func TestSceneTextGeneratorResolveVidRushPlanPropagatesLLMIdentity(t *testing.T) {
	generator := &SceneTextGenerator{}
	req := scriptgen.GenerateRequest{
		Model:          "gemma4:e2b",
		Tone:           "playful",
		Style:          "short funny social narration",
		SourceLanguage: "en",
		Source:         scriptgen.Source{Type: scriptgen.SourceText, Topic: "topic"},
		Title:          "identity",
	}

	plan, err := generator.ResolveVidRushPlan(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Model != req.Model || plan.Tone != req.Tone || plan.Style != req.Style {
		t.Fatalf("LLM identity = model %q tone %q style %q", plan.Model, plan.Tone, plan.Style)
	}
}

type scenetextClipResolver struct {
	clip *asset.Asset
}

func (r scenetextClipResolver) ResolveByMediaAssetID(context.Context, string) (*asset.Asset, error) {
	return r.clip, nil
}

func TestSceneTextGeneratorConvertScenesEnrichesCanonicalClipFields(t *testing.T) {
	clip := &asset.Asset{ID: "clip-1", Duration: 6500 * time.Millisecond}
	clip.SetLocalPath("/var/lib/pipelinegen/clips/clip-1.mp4")
	clip.SetContentHash("aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa")

	generator := &SceneTextGenerator{ClipAssets: scenetextClipResolver{clip: clip}}
	result := &gencore.EngineResult{Output: scriptpkg.ModelScriptOutputV1{
		SpecScene: scriptpkg.SpecSceneOutput{Scenes: []scriptpkg.SpecScene{{
			ID: "scene-1", Index: 0, Text: "clip narration",
			Bindings: scriptpkg.SceneBindings{Clip: &scriptpkg.ClipBinding{
				ClipID: "clip-1", StartMs: 1200, EndMs: 4200,
			}},
		}}},
	}}

	scenes, err := generator.convertScenes(context.Background(), result, scriptgen.Language("en"), capabilityaudio.AudioModeNone, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(scenes) != 1 || scenes[0].Clip == nil {
		t.Fatalf("expected one enriched clip scene: %#v", scenes)
	}
	got := scenes[0].Clip
	if got.Path != "/var/lib/pipelinegen/clips/clip-1.mp4" || got.SHA256 == "" || got.AudioPath != got.Path || got.Duration != 6.5 || got.SourceInMS != 1200 || got.SourceOutMS != 4200 {
		t.Fatalf("canonical clip enrichment incomplete: %#v", got)
	}
}

func TestResolveEvidenceClipRepairsLegacyOriginWindowAgainstMeasuredFile(t *testing.T) {
	clip := &asset.Asset{ID: "cut-clip", Duration: 60_010 * time.Millisecond}
	clip.SetLocalPath("/var/lib/pipelinegen/clips/cut-clip.mp4")
	clip.SetContentHash("aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa")
	plan := &scriptpkg.ResolvedGenerationPlan{ClipEvidence: &scriptpkg.ClipEvidence{
		ClipNames: map[string]string{"cut-clip": "Cut clip"},
		ClipDetails: map[string]scriptpkg.ClipDetail{"cut-clip": {
			Name: "Cut clip", StartMs: 706_000, EndMs: 766_000,
			OriginStartMs: 706_000, OriginEndMs: 766_000,
		}},
	}}
	generator := &SceneTextGenerator{ClipAssets: scenetextClipResolver{clip: clip}}
	resolved, err := generator.resolveEvidenceClip(context.Background(), plan, "cut-clip", false)
	if err != nil {
		t.Fatal(err)
	}
	if resolved.SourceInMS != 0 || resolved.SourceOutMS != 60_010 || resolved.DurationUS != 60_010_000 {
		t.Fatalf("legacy parent-video timestamps escaped into physical file range: %+v", resolved)
	}
}

type timestampRegressionClipResolver struct{ clip *asset.Asset }

func (r timestampRegressionClipResolver) ResolveByMediaAssetID(context.Context, string) (*asset.Asset, error) {
	return r.clip, nil
}

func (r timestampRegressionClipResolver) ResolveByDriveFileID(context.Context, string) ([]*asset.Asset, error) {
	return nil, nil
}

type timestampRegressionTrackReader struct{}

func (timestampRegressionTrackReader) FindReady(_ context.Context, assetID, language string, kind detail.TextTrackKind) (*detail.TextTrack, []detail.TimedCue, error) {
	return &detail.TextTrack{
		AssetID: assetID, LanguageCode: language, TextKind: kind, TextContent: "cut clip transcript",
		SourceType: detail.TextSourceProvided, Status: detail.TextTrackReady, IsCurrent: true,
	}, nil, nil
}

func (timestampRegressionTrackReader) ListReadyLanguages(context.Context, string, detail.TextTrackKind) ([]string, error) {
	return []string{"it"}, nil
}

func TestStringOriginCutClipFlowsThroughBuilderScenesAndAudioCompiler(t *testing.T) {
	const clipID = "cut-string-e2e"
	media := &asset.Asset{ID: clipID, Duration: 60_010 * time.Millisecond}
	media.SetLocalPath("/var/lib/pipelinegen/clips/cut-string-e2e.mp4")
	media.SetContentHash("aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa")
	media.SetMetadataString("start_ms", "706000")
	media.SetMetadataString("end_ms", "766000")
	builder := scriptusecase.NewClipSourceBuilder(timestampRegressionClipResolver{clip: media}, nil, zap.NewNop())
	builder.ConfigureTextTrackReader(timestampRegressionTrackReader{})
	evidence, _, _, err := builder.BuildClipContext(context.Background(), []string{clipID}, &scriptusecase.ClipGenerationOptions{Language: "it"})
	if err != nil {
		t.Fatalf("build clip evidence from string metadata: %v", err)
	}
	if got := evidence.ClipDetails[clipID]; got.StartMs != 0 || got.EndMs != 60_010 || got.OriginStartMs != 706_000 || got.OriginEndMs != 766_000 {
		t.Fatalf("builder evidence did not split physical timing from provenance: %+v", got)
	}
	plan := &scriptpkg.ResolvedGenerationPlan{ClipEvidence: evidence}
	generator := &SceneTextGenerator{ClipAssets: scenetextClipResolver{clip: media}}
	narratedClip, err := generator.resolveEvidenceClip(context.Background(), plan, clipID, false)
	if err != nil {
		t.Fatalf("resolve narrated clip from built evidence: %v", err)
	}
	fixedClip, err := generator.resolveEvidenceClip(context.Background(), plan, clipID, false)
	if err != nil {
		t.Fatalf("resolve fixed clip from built evidence: %v", err)
	}
	fixedClip.SourceOutMS = 59_810
	fixedClip.DurationUS = 59_810_000

	scenes := []scriptgen.Scene{
		{
			ID: "narrated", Index: 0, ExecutionMode: scriptpkg.SceneExecutionGenerated,
			DurationUS: 60_010_000, DurationMS: 60_010, Clip: narratedClip, Clips: []*scriptgen.ClipReference{narratedClip},
			AudioIntents: []capabilityaudio.AudioIntent{
				{Mode: capabilityaudio.AudioVoiceover, VoiceoverAssetID: "narration", SourceDurationUS: 60_010_000, TimelineDurationUS: 60_010_000},
				{Mode: capabilityaudio.AudioClip, ClipAssetID: clipID, SourceInUS: narratedClip.SourceInMS * 1000, SourceDurationUS: 60_010_000, TimelineDurationUS: 60_010_000, UseOriginalAudio: true},
			},
		},
		{
			ID: "fixed-cutaway", Index: 1, ExecutionMode: scriptpkg.SceneExecutionGenerated,
			DurationUS: 59_810_000, DurationMS: 59_810, Clip: fixedClip, Clips: []*scriptgen.ClipReference{fixedClip},
		},
	}
	noVoiceoverRequest := scriptgen.GenerateRequest{
		SourceLanguage: "it",
		ScriptParams: scriptpkg.ScriptSpec{Segments: []scriptpkg.ScriptSegment{
			{ID: "narrated", ClipIDs: []string{clipID}},
			{ID: "fixed-cutaway", NoVoiceover: true, DurationMS: 59_810, ClipIDs: []string{clipID}},
		}},
	}
	workunits.ApplySegmentNoVoiceoverScenes(noVoiceoverRequest, scenes)
	if !scenes[1].ExecutionMode.IsFixedMedia() || scenes[1].FixedPlayback == nil || scenes[1].FixedPlayback.SourceOutMS != 59_810 {
		t.Fatalf("no_voiceover segment was not converted to bounded fixed playback: %+v", scenes[1])
	}
	resolved, err := scenetimeline.ResolveScenes(scenes, "it", capabilityaudio.AudioModeCombinedTimeline, false)
	if err != nil {
		t.Fatalf("resolve narrated + fixed scenes: %v", err)
	}
	timeline, err := scriptaudio.CompileResolvedSceneTimeline(resolved)
	if err != nil {
		t.Fatalf("compile scene timeline: %v", err)
	}
	audioPlan, err := capabilityaudio.CompileWithMixPolicy(timeline, capabilityaudio.DefaultAudioProfile(), capabilityaudio.MixVoiceoverWithDuckedClip)
	if err != nil {
		t.Fatalf("compile voiceover_with_ducked_clip plan: %v", err)
	}
	if err := audioPlan.Validate(); err != nil {
		t.Fatalf("validate compiled audio plan: %v", err)
	}
	var voiceoverEvents, clipEvents int
	for _, track := range audioPlan.Tracks {
		for _, event := range track.Events {
			if event.Type == capabilityaudio.EventVoiceover {
				voiceoverEvents++
			}
			if event.Type == capabilityaudio.EventClip {
				clipEvents++
				if event.SourceInUS < 0 || event.SourceInUS+event.SourceDurationUS > 60_010_000 {
					t.Fatalf("compiled audio source escaped physical clip window: %+v", event)
				}
			}
		}
	}
	if voiceoverEvents == 0 || clipEvents < 2 {
		t.Fatalf("compiled events voiceover=%d clip=%d, want narration and original clip audio in both scenes", voiceoverEvents, clipEvents)
	}
}

func TestSceneTextGeneratorConvertScenesPreservesAllClipBindings(t *testing.T) {
	clip := &asset.Asset{ID: "registry-asset", Duration: 2 * time.Second}
	clip.SetLocalPath("/var/lib/pipelinegen/clips/clip.mp4")
	clip.SetContentHash("aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa")
	generator := &SceneTextGenerator{ClipAssets: scenetextClipResolver{clip: clip}}
	result := &gencore.EngineResult{Output: scriptpkg.ModelScriptOutputV1{SpecScene: scriptpkg.SpecSceneOutput{Scenes: []scriptpkg.SpecScene{{
		ID: "scene-1", Index: 0, Text: "multi clip",
		Bindings: scriptpkg.SceneBindings{Clips: []scriptpkg.ClipBinding{{ClipID: "clip-a"}, {ClipID: "clip-b"}}},
	}}}}}
	scenes, err := generator.convertScenes(context.Background(), result, scriptgen.Language("en"), capabilityaudio.AudioModeCombinedTimeline, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(scenes) != 1 || len(scenes[0].Clips) != 2 || scenes[0].Clips[0].ID != "clip-a" || scenes[0].Clips[1].ID != "clip-b" {
		t.Fatalf("multi-clip bindings were not preserved: %#v", scenes)
	}
	if scenes[0].Clip != scenes[0].Clips[0] || len(scenes[0].AudioIntents) != 2 {
		t.Fatalf("primary alias or audio intents lost: %#v", scenes[0])
	}
}

// driveOnlyFixture returns a SpecScene bound to a Drive-only clip: registry
// row with a Drive link and duration, but no local path and no file hash.
func driveOnlyFixture() *gencore.EngineResult {
	return &gencore.EngineResult{Output: scriptpkg.ModelScriptOutputV1{
		SpecScene: scriptpkg.SpecSceneOutput{Scenes: []scriptpkg.SpecScene{{
			ID: "scene-1", Index: 0, Text: "clip narration",
			Bindings: scriptpkg.SceneBindings{Clip: &scriptpkg.ClipBinding{
				ClipID: "clip-drive-1", ClipTitle: "Drive-only clip", DriveLink: "https://drive.google.com/file/d/clip-drive-1",
			}},
		}}},
	}}
}

// TestSceneTextGenerator_DriveOnlyClipTimelineDoesNotRequireLocalBinary
// certifies the planning boundary: a Drive-only clip with a ready transcript
// must resolve into a canonical clip reference (binding preserved) without any
// local binary identity being fabricated. requireLocalMedia=false is the
// GenerateTimeline-only path — it must not stage media or demand a SHA.
func TestSceneTextGenerator_DriveOnlyClipTimelineDoesNotRequireLocalBinary(t *testing.T) {
	clip := &asset.Asset{ID: "clip-drive-1", Duration: 45 * time.Second}
	clip.SetDriveLink("https://drive.google.com/file/d/clip-drive-1")

	generator := &SceneTextGenerator{ClipAssets: scenetextClipResolver{clip: clip}}
	scenes, err := generator.convertScenes(context.Background(), driveOnlyFixture(), scriptgen.Language("en"), capabilityaudio.AudioModeNone, false)
	if err != nil {
		t.Fatalf("timeline planning must not fail on a Drive-only clip: %v", err)
	}
	if len(scenes) != 1 || scenes[0].Clip == nil {
		t.Fatalf("expected one Drive-only clip scene: %#v", scenes)
	}
	got := scenes[0].Clip
	if got.Path != "" || got.SHA256 != "" || got.AudioPath != "" {
		t.Fatalf("no local binary identity may be fabricated: %#v", got)
	}
	if got.ID != "clip-drive-1" || got.DriveLink != "https://drive.google.com/file/d/clip-drive-1" {
		t.Fatalf("canonical binding must survive: %#v", got)
	}
	if got.Duration == 0 || got.SourceOutMS <= got.SourceInMS {
		t.Fatalf("planning duration must be estimated for timeline compilation: %#v", got)
	}
}

// TestSceneTextGenerator_RenderRequiresMaterializedBinary keeps the render
// boundary fail-closed: requireLocalMedia=true (RenderVideo) on the very same
// Drive-only clip must fail with the canonical "asset has no local path"
// error — never a fabricated clip reference.
func TestSceneTextGenerator_RenderRequiresMaterializedBinary(t *testing.T) {
	clip := &asset.Asset{ID: "clip-drive-1", Duration: 45 * time.Second}
	clip.SetDriveLink("https://drive.google.com/file/d/clip-drive-1")

	generator := &SceneTextGenerator{ClipAssets: scenetextClipResolver{clip: clip}}
	_, err := generator.convertScenes(context.Background(), driveOnlyFixture(), scriptgen.Language("en"), capabilityaudio.AudioModeNone, true)
	if err == nil || !strings.Contains(err.Error(), "asset has no local path") {
		t.Fatalf("RenderVideo=true must fail closed on a Drive-only clip: %v", err)
	}
}

// TestSceneTextGenerator_DriveReferenceCannotReplaceBinarySHA certifies the
// binary identity contract at the wiring boundary: a forged file_hash on a
// Drive-only asset must not fabricate a SHA, and legacy colon-form MD5 hashes
// must always fall back to the SHA-256 over the real materialized bytes.
func TestSceneTextGenerator_DriveReferenceCannotReplaceBinarySHA(t *testing.T) {
	// Forgery A: Drive-only asset with a forged file_hash — no local path, no identity.
	clip := &asset.Asset{ID: "clip-drive-1", Duration: 45 * time.Second}
	clip.SetDriveLink("https://drive.google.com/file/d/clip-drive-1")
	clip.SetContentHash("clip-drive-1")
	if _, err := renderAssetSHA256(clip); err == nil || !strings.Contains(err.Error(), "asset has no local path") {
		t.Fatalf("forged file_hash must never replace materialization: %v", err)
	}

	// A real materialized file is the only source of truth for the binary identity.
	path := t.TempDir() + "/clip.mp4"
	contents := []byte("real materialized bytes")
	if err := os.WriteFile(path, contents, 0o600); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(contents)
	want := hex.EncodeToString(sum[:])

	local := &asset.Asset{ID: "clip-local-1", Duration: 45 * time.Second}
	local.SetLocalPath(path)
	got, err := renderAssetSHA256(local)
	if err != nil || got != want {
		t.Fatalf("expected SHA-256 over real bytes, got %q err %v", got, err)
	}

	// Legacy Drive MD5 colon-form is never accepted as a binary identity.
	local.SetContentHash("0123456789abcdef0123456789abcdef:drive-md5")
	got, err = renderAssetSHA256(local)
	if err != nil || got != want {
		t.Fatalf("colon-form MD5 must fall back to bytes SHA-256, got %q err %v", got, err)
	}
}

// TestSceneTextGeneratorBuildPlanPropagatesMemoryGate certifies the durable
// runner's plan carries the memory-gate inputs the legacy finalizer used to
// own: UseMemory + ForceRefresh + a deterministic, content-aware CacheKey.
// Without these, the single-item durable path regenerates scene text on every
// warm replay instead of returning an exact hit.
func TestSceneTextGeneratorBuildPlanPropagatesMemoryGate(t *testing.T) {
	generator := &SceneTextGenerator{}
	req := scriptgen.GenerateRequest{
		IdempotencyKey: "maya-cold-001",
		Title:          "Maya cache verification",
		SourceLanguage: "it",
		Source: scriptgen.Source{
			Type:       scriptgen.SourceText,
			Topic:      "Maya cache verification",
			SourceText: "Una spedizione documenta una scoperta archeologica in una valle remota.",
		},
		ScriptParams: scriptpkg.ScriptSpec{
			TargetWords:   360,
			UseMemory:     true,
			PromptVersion: "vidrush-maya-cache-v1",
		},
	}

	plan, err := generator.ResolveVidRushPlan(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if !plan.UseMemory {
		t.Fatal("UseMemory must be propagated from ScriptParams into the plan")
	}
	if plan.ForceRefresh {
		t.Fatal("ForceRefresh must default false when neither envelope nor ScriptParams request it")
	}
	if plan.CacheKey == "" {
		t.Fatal("CacheKey must be computed for the plan")
	}
	if plan.SourceFingerprint == "" {
		t.Fatal("SourceFingerprint must be derived for a text source")
	}

	// Determinism: the same request must resolve to the same cache key.
	plan2, err := generator.ResolveVidRushPlan(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if plan2.CacheKey != plan.CacheKey {
		t.Fatalf("cache key must be deterministic: %q != %q", plan2.CacheKey, plan.CacheKey)
	}

	// Content awareness: a different source text must change the cache key.
	changed := req
	changed.Source.SourceText = "Un testo completamente diverso su un altro argomento."
	plan3, err := generator.ResolveVidRushPlan(context.Background(), changed)
	if err != nil {
		t.Fatal(err)
	}
	if plan3.CacheKey == plan.CacheKey {
		t.Fatalf("cache key must change with source text: %q", plan.CacheKey)
	}

	// Envelope-level force_refresh must bypass the memory gate.
	forced := req
	forced.ForceRefresh = true
	planForce, err := generator.ResolveVidRushPlan(context.Background(), forced)
	if err != nil {
		t.Fatal(err)
	}
	if !planForce.ForceRefresh {
		t.Fatal("envelope-level ForceRefresh must propagate into the plan")
	}
}

// TestBuildEditorialPrompt_ForcesExplicitEntityMention certifies the
// entity-mention contract: the editorial prompt must demand that named
// entities be stated verbatim (never reduced to pronouns/generic
// descriptors), so the downstream entity extractor can recover the PERSON
// the controlled certification is trying to prove.
func TestBuildEditorialPrompt_ForcesExplicitEntityMention(t *testing.T) {
	prompt := buildEditorialPrompt(
		"Dwayne Johnson and wrestling",
		"Dwayne Johnson is the central person. The setting is Miami. The main concept is wrestling.",
		"Dwayne Johnson and wrestling",
		"",
		700,
		450,
		"Scrivi un documentario storico preciso",
		"",
		"it",
		"history-research-entities-v1",
	)
	for _, want := range []string{
		"Topic: Dwayne Johnson and wrestling",
		"Source text:",
		"Dwayne Johnson is the central person",
		"Target words: 700",
		"Min words: 450",
		"Style: Scrivi un documentario storico preciso",
		"Language: it",
		"Prompt version: history-research-entities-v1",
		"You MUST explicitly mention, verbatim and by name, the central person, the place and the main concept named in the source text",
		"never replace a named entity with only a pronoun or a generic descriptor",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("editorial prompt missing %q:\n%s", want, prompt)
		}
	}
}

// ── SceneTextStreamer wiring (adapter → Ollama engine) ───────────────────

// recordingStreamScriptGenerator is a ports.ScriptGenerator that returns one
// deterministic single-scene V1 envelope per call and records the
// interleaving of provider calls and scene emissions. The recorded sequence
// proves the adapter emits each scene before issuing the next model call
// (true streaming) rather than returning the complete result up front.
type recordingStreamScriptGenerator struct {
	mu      sync.Mutex
	calls   int
	warms   int
	unloads int
	events  []string
	inputs  []scriptports.TextGenerationRequest
}

func (g *recordingStreamScriptGenerator) WarmModel(context.Context, string) error {
	g.mu.Lock()
	g.warms++
	g.mu.Unlock()
	return nil
}

func (g *recordingStreamScriptGenerator) UnloadModel(context.Context, string) error {
	g.mu.Lock()
	g.unloads++
	g.mu.Unlock()
	return nil
}

func v1Envelope(text string) string {
	return `{"schema_version":1,"text":"` + text + `","specscene":{"version":1,"scenes":[{"id":"model-scene","index":0,"text":"` + text + `","kind":"narration","bindings":{}}]}}`
}

func (g *recordingStreamScriptGenerator) GenerateScript(_ context.Context, req scriptports.TextGenerationRequest) (*scriptports.GenerationResult, error) {
	g.mu.Lock()
	index := g.calls
	g.calls++
	g.events = append(g.events, fmt.Sprintf("call:%d", index))
	g.inputs = append(g.inputs, req)
	g.mu.Unlock()
	text := fmt.Sprintf("narration for segment %d", index)
	return &scriptports.GenerationResult{Script: v1Envelope(text), WordCount: 3, Model: "fake-model"}, nil
}

func (g *recordingStreamScriptGenerator) recordEmit(index int) {
	g.mu.Lock()
	g.events = append(g.events, fmt.Sprintf("emit:%d", index))
	g.mu.Unlock()
}

func (g *recordingStreamScriptGenerator) snapshotEvents() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([]string(nil), g.events...)
}

func (g *recordingStreamScriptGenerator) snapshotInputs() []scriptports.TextGenerationRequest {
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([]scriptports.TextGenerationRequest(nil), g.inputs...)
}

// TestSceneTextGeneratorStreamsSegments proves segmented calls overlap while
// each scene is emitted as soon as its own model result is final.
func TestSceneTextGeneratorStreamsSegmentsOneAtATime(t *testing.T) {
	gen := &recordingStreamScriptGenerator{}
	engine := gencore.NewEngine(gen, nil, zap.NewNop())
	generator := NewSceneTextGenerator(engine, zap.NewNop())

	req := scriptgen.GenerateRequest{
		SourceLanguage: "en",
		Source:         scriptgen.Source{Type: scriptgen.SourceText, Topic: "Segmented topic", SourceText: "global source containing all scene briefs"},
		Title:          "Segmented",
		ScriptParams: scriptpkg.ScriptSpec{Segments: []scriptpkg.ScriptSegment{
			{Topic: "Intro", SourceText: "only intro brief"},
			{Topic: "Body", SourceText: "only body brief"},
			{Topic: "Outro", SourceText: "only outro brief"},
		}},
	}

	var emitted []scriptgen.Scene
	_, err := generator.GenerateSceneTextStreamWithTrace(context.Background(), req, func(scene scriptgen.Scene) error {
		gen.recordEmit(scene.Index)
		emitted = append(emitted, scene)
		return nil
	})
	require.NoError(t, err)

	require.Len(t, emitted, 3, "three segments must produce three scenes")
	for i, scene := range emitted {
		require.Equal(t, i, scene.Index, "scenes must arrive in canonical order")
		require.Equal(t, fmt.Sprintf("scene-%d", i), scene.ID)
		require.Equal(t, fmt.Sprintf("narration for segment %d", i), scene.Text["en"])
	}
	// Fan-out proof: all calls are not forced through a call→emit barrier.
	events := gen.snapshotEvents()
	require.Len(t, events, 6)
	callCount := 0
	emitCount := 0
	for _, event := range events {
		if strings.HasPrefix(event, "call:") {
			callCount++
		} else if strings.HasPrefix(event, "emit:") {
			emitCount++
		}
	}
	require.Equal(t, 3, callCount)
	require.Equal(t, 3, emitCount)
	require.Contains(t, events[:3], "call:1", "a second segment must start before the first emission")
	// Ticket 04: one warm before the fan-out and one unload after every
	// segment. Per-segment unloads cold-reloaded the model between scenes.
	gen.mu.Lock()
	warms, unloads := gen.warms, gen.unloads
	gen.mu.Unlock()
	require.Equal(t, 1, warms, "streaming must warm the model exactly once")
	require.Equal(t, 1, unloads, "streaming must unload the model exactly once")
	inputs := gen.snapshotInputs()
	require.Len(t, inputs, 3)
	wantBriefs := map[string]bool{"only intro brief": true, "only body brief": true, "only outro brief": true}
	for _, input := range inputs {
		require.True(t, wantBriefs[input.SourceText], "segment call got non-isolated source text %q", input.SourceText)
		require.NotContains(t, input.SourceText, "global source")
	}
}

// TestSceneTextGeneratorStreamsPlanBackgroundIntoEverySegmentPrompt pins
// ticket 51 on the production path: the runner streams one model call per
// segment through this generator, so the whole-script factual background must
// survive the per-segment source isolation and reach every prompt, while the
// per-segment source stays the isolated brief.
func TestSceneTextGeneratorStreamsPlanBackgroundIntoEverySegmentPrompt(t *testing.T) {
	gen := &backgroundProbeScriptGenerator{}
	engine := gencore.NewEngine(gen, nil, zap.NewNop())
	generator := NewSceneTextGenerator(engine, zap.NewNop())

	const background = "De Gennaro morì il 21 novembre 2026 nella tenuta in Maremma; l'inchiesta riguarda il metodo del pool."
	req := scriptgen.GenerateRequest{
		SourceLanguage: "it",
		Source:         scriptgen.Source{Type: scriptgen.SourceText, Topic: "Epilogo", SourceText: background},
		Title:          "Saviano",
		ScriptParams: scriptpkg.ScriptSpec{Segments: []scriptpkg.ScriptSegment{
			// A positive per-segment target keeps the segment plan (and its
			// prompt header) alive; 7 matches the fake sentence exactly.
			{Topic: "Uno", SourceText: "brief uno sull'arresto", TargetWords: 7},
			{Topic: "Due", SourceText: "brief due sul pool", TargetWords: 7},
		}},
	}

	_, err := generator.GenerateSceneTextStreamWithTrace(context.Background(), req, func(scriptgen.Scene) error { return nil })
	require.NoError(t, err)

	inputs := gen.snapshotInputs()
	require.Len(t, inputs, 2)
	for i, input := range inputs {
		require.Contains(t, input.Prompt, "Factual background for the whole script", "call %d lost the plan background", i)
		require.Contains(t, input.Prompt, "21 novembre 2026", "call %d lost the factual context", i)
		require.NotContains(t, input.SourceText, "21 novembre 2026", "call %d leaked the background into the per-segment source", i)
	}
}

// backgroundProbeScriptGenerator returns one complete 7-word sentence so the
// segment word budget passes without repairs and each call is recorded once.
type backgroundProbeScriptGenerator struct {
	mu     sync.Mutex
	inputs []scriptports.TextGenerationRequest
}

func (g *backgroundProbeScriptGenerator) GenerateScript(_ context.Context, req scriptports.TextGenerationRequest) (*scriptports.GenerationResult, error) {
	g.mu.Lock()
	g.inputs = append(g.inputs, req)
	g.mu.Unlock()
	// Plain prose: the engine validates result.Script directly, and only the
	// JSON envelope path is sanitized away as a machine artefact.
	const text = "De Gennaro morì nella tenuta in Maremma."
	return &scriptports.GenerationResult{Script: text, WordCount: 7, Model: "fake-model"}, nil
}

func (g *backgroundProbeScriptGenerator) snapshotInputs() []scriptports.TextGenerationRequest {
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([]scriptports.TextGenerationRequest(nil), g.inputs...)
}

// proseBatchScriptGenerator returns a two-scene V1 envelope from a single
// model call, simulating the prose (no explicit segment) case.
type proseBatchScriptGenerator struct {
	mu    sync.Mutex
	calls int
}

func (g *proseBatchScriptGenerator) GenerateScript(_ context.Context, _ scriptports.TextGenerationRequest) (*scriptports.GenerationResult, error) {
	g.mu.Lock()
	g.calls++
	g.mu.Unlock()
	script := `{"schema_version":1,"text":"one. two.","specscene":{"version":1,"scenes":[` +
		`{"id":"scene-0","index":0,"text":"one.","kind":"narration","bindings":{}},` +
		`{"id":"scene-1","index":1,"text":"two.","kind":"narration","bindings":{}}]}}`
	return &scriptports.GenerationResult{Script: script, WordCount: 4, Model: "fake-model"}, nil
}

// TestSceneTextGeneratorStreamFallsBackToBatchForProse documents the prose
// boundary: without explicit editorial segments there is no safe scene
// boundary, so the adapter keeps the single batch call and emits the
// already-planned scenes afterward (still through the same streaming emit
// seam the runner consumes).
func TestSceneTextGeneratorStreamFallsBackToBatchForProse(t *testing.T) {
	gen := &proseBatchScriptGenerator{}
	engine := gencore.NewEngine(gen, nil, zap.NewNop())
	generator := NewSceneTextGenerator(engine, zap.NewNop())

	req := scriptgen.GenerateRequest{
		SourceLanguage: "en",
		Source:         scriptgen.Source{Type: scriptgen.SourceText, Topic: "Prose topic"},
		Title:          "Prose",
	}

	var emitted []scriptgen.Scene
	_, err := generator.GenerateSceneTextStreamWithTrace(context.Background(), req, func(scene scriptgen.Scene) error {
		emitted = append(emitted, scene)
		return nil
	})
	require.NoError(t, err)
	require.Equal(t, 1, gen.calls, "prose without segments must stay a single batch call")
	require.Len(t, emitted, 2)
	require.Equal(t, "scene-0", emitted[0].ID)
	require.Equal(t, "scene-1", emitted[1].ID)
}

func TestConvertClipProseScenesUsesGeneratedNarrationOverSegmentBrief(t *testing.T) {
	const generated = "Mike Tyson entered the ring with a focused expression. The crowd watched closely as the opening bell sounded."
	brief := "Mike Tyson in Brooklyn; phrase overlay: iron returns."
	generator := &SceneTextGenerator{}
	plan := &scriptpkg.ResolvedGenerationPlan{
		Segments: []scriptpkg.ScriptSegment{{ID: "brooklyn", Topic: "Brooklyn", SourceText: brief, TargetWords: 20}},
	}
	req := scriptgen.GenerateRequest{SourceLanguage: "en"}

	scenes, err := generator.convertClipProseScenes(context.Background(), plan, generated, req)
	require.NoError(t, err)
	require.Len(t, scenes, 1)
	require.Equal(t, generated, scenes[0].Text["en"])
	require.NotEqual(t, brief, scenes[0].Text["en"])
}
