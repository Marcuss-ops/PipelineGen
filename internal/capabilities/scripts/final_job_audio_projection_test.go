package scriptgeneration

import (
	"context"
	"os"
	"sync"
	"testing"

	capabilityaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	scriptaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/audio"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/clips"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	mediadomain "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func TestAppendFinalJobPostSegmentScenesMakesCodaVisibleToRenderPhase(t *testing.T) {
	position := 0
	result := &contract.GenerateResult{Scenes: []contract.Scene{{
		ID: "narration-01", Index: 0, DurationUS: 12_000_000,
		Text: map[contract.Language]string{"it": "raccordo"},
	}, {
		ID: "epilogo-finale", Index: 1, DurationUS: 600_000_000,
		Text: map[contract.Language]string{"it": "epilogo"},
	}}}
	req := contract.GenerateRequest{
		FinalJob: true, SourceLanguage: "it",
		MediaPlan: mediadomain.MediaPlanSpec{PostSegments: []mediadomain.PostSegmentVisualPlan{{
			SegmentID: "narration-01",
			VisualSlotPlan: mediadomain.VisualSlotPlan{Clips: []mediadomain.VisualClip{{
				AssetID: "clip-a", StartMs: 1_000, DurationMs: 8_000, Position: &position,
			}}},
		}}},
	}

	appendFinalJobPostSegmentScenes(result, req)
	if len(result.Scenes) != 3 || result.Scenes[0].ID != "narration-01" ||
		result.Scenes[1].ID != "finaljob-post-segment-narration-01" ||
		result.Scenes[2].ID != "epilogo-finale" {
		t.Fatalf("post-segment scene order = %+v, want narration, its coda, then final epilogue", result.Scenes)
	}
	if !result.Scenes[1].ExecutionMode.IsFixedMedia() || result.Scenes[1].FixedPlayback == nil || !result.Scenes[1].FixedPlayback.Valid() {
		t.Fatalf("render-phase scenes = %+v, want the fixed post-segment coda appended", result.Scenes)
	}
	req.Render.Enabled = true
	req.Render.Subtitles = &scriptpkg.VideoSubtitlesSpec{Enabled: true}
	req.Source.Type = SourceClips
	req.Languages = []contract.Language{"it"}
	result.RenderMetrics = &contract.RenderMetrics{}
	result.ExpectedRenderCount = expectedRenderUnits(req, result.Scenes)
	result.RenderMetrics.Expected = result.ExpectedRenderCount
	expected := expectedRenderUnits(req, result.Scenes)
	if result.ExpectedRenderCount != expected || result.RenderMetrics.Expected != expected || expected == 0 {
		t.Fatalf("post-segment render expectation = result:%d metrics:%d want full matrix %d", result.ExpectedRenderCount, result.RenderMetrics.Expected, expected)
	}
	if _, err := ArtifactCheckpointKey(result.Scenes[1].ID, "clip-a", "it"); err != nil {
		t.Fatalf("post-segment scene ID %q is not valid in durable render checkpoints: %v", result.Scenes[1].ID, err)
	}
	appendFinalJobPostSegmentScenes(result, req)
	if len(result.Scenes) != 3 || result.Scenes[1].ID != "finaljob-post-segment-narration-01" ||
		result.Scenes[2].ID != "epilogo-finale" {
		t.Fatalf("second projection changed coda order or duplicated a scene: %+v", result.Scenes)
	}
}

func TestFinalJobPostSegmentRenderExpectationsIncludeMaterializedCoda(t *testing.T) {
	runner, _, _, _, _, _ := newTestRunner()
	enqueuer := &recordingLocalizedRenderEnqueuer{}
	runner.SetLocalizedRenderEnqueuer(enqueuer)
	runner.SetAudioRenderOverlap(false)
	req := defaultTestRequest()
	req.FinalJob = true
	req.Source.Type = SourceClips
	req.SourceLanguage = "it"
	req.Languages = []contract.Language{"it"}
	req.Render.Enabled = true
	req.Render.Subtitles = &scriptpkg.VideoSubtitlesSpec{Enabled: true}
	req.MediaPlan.PostSegments = []mediadomain.PostSegmentVisualPlan{{
		SegmentID:      "narration-01",
		VisualSlotPlan: mediadomain.VisualSlotPlan{Clips: []mediadomain.VisualClip{{AssetID: "clip-a", StartMs: 1_000, DurationMs: 8_000}}},
	}}
	result := &contract.GenerateResult{
		Scenes:        []contract.Scene{{ID: "narration-01", Text: map[contract.Language]string{"it": "raccordo"}}, {ID: "epilogo-finale", Text: map[contract.Language]string{"it": "epilogo"}}},
		AudioOutput:   contract.AudioOutput{AudioMetrics: &contract.AudioPipelineMetrics{}},
		RenderMetrics: &contract.RenderMetrics{},
	}
	var renderWg sync.WaitGroup
	continued := runner.projectVoiceoverMetrics(context.Background(), context.Background(), func() {}, "run-finaljob-post-render-count", req, scriptpkg.ArtifactRoutingContext{},
		NewExecutionContext("job-finaljob-post-render-count", "corr-finaljob-post-render-count"), capabilityaudio.AudioModeChunkedVoiceover,
		result, nil, 0, &renderWg, make(chan error, 1), ExecutionStep{}, &localizedRenderClock{}, new(bool))
	if !continued {
		t.Fatal("post-segment render phase failed")
	}
	expected := expectedRenderUnits(req, result.Scenes)
	if expected == 0 || result.ExpectedRenderCount != expected || result.RenderMetrics.Expected != expected || len(enqueuer.snapshot()) != expected {
		t.Fatalf("post-segment render matrix expected=%d result=%d metrics=%d enqueued=%d", expected, result.ExpectedRenderCount, result.RenderMetrics.Expected, len(enqueuer.snapshot()))
	}
}

func TestFinalJobAudioInputRecompilesFixedClipAudioPath(t *testing.T) {
	const clipID = "intro-source-clip"
	const clipPath = "/tmp/materialized-intro-source.mp4"
	intent := capabilityaudio.AudioIntent{
		Mode:                   capabilityaudio.AudioClip,
		ClipAssetID:            clipID,
		SourceDurationUS:       5_000_000,
		TimelineDurationUS:     5_000_000,
		UseOriginalAudio:       true,
		ProtectedOriginalAudio: true,
	}
	clip := &contract.ClipReference{ID: clipID, AudioPath: clipPath, DurationUS: 5_000_000}
	result := contract.GenerateResult{
		Scenes: []contract.Scene{{
			ID:            "intro-clip-01",
			Index:         0,
			DurationUS:    5_000_000,
			ExecutionMode: scriptpkg.SceneExecutionFixedMedia,
			FixedPlayback: &scriptpkg.FixedPlaybackPolicy{AudioMode: scriptpkg.FixedPlaybackOriginalClip, UseFullClip: true},
			Clip:          clip,
			Clips:         []*contract.ClipReference{clip},
			Audio:         intent,
			AudioIntents:  []capabilityaudio.AudioIntent{intent},
		}},
		ResolvedScenes: []contract.ResolvedScene{{
			ID: "intro-clip-01", Index: 0, DurationUS: 5_000_000,
			ClipAudioPaths: map[string]string{clipID: ""},
		}},
	}

	input := finalJobAudioInput(result, "it")
	_, _, assets, _, err := scriptaudio.CompileCanonicalAudioPlanAudioOnly(input, "it", capabilityaudio.DefaultAudioProfile())
	if err != nil {
		t.Fatalf("compile audio after final-job projection: %v", err)
	}
	if len(assets) != 1 || assets[0].AssetID != clipID || assets[0].Path != clipPath {
		t.Fatalf("resolved audio assets = %+v, want %s at %s", assets, clipID, clipPath)
	}
}

func TestFinalJobAudioInputMaterializesProtectedClipUnderVoiceoverOnly(t *testing.T) {
	const clipID = "intro-clip-01"
	clipPath := t.TempDir() + "/intro-clip-01.mp4"
	if err := os.WriteFile(clipPath, []byte("fixture"), 0o600); err != nil {
		t.Fatal(err)
	}
	intent := capabilityaudio.AudioIntent{
		Mode: capabilityaudio.AudioClip, ClipAssetID: clipID,
		SourceDurationUS: 5_000_000, TimelineDurationUS: 5_000_000,
		UseOriginalAudio: true, ProtectedOriginalAudio: true,
	}
	clip := &contract.ClipReference{ID: clipID, DurationUS: 5_000_000}
	result := contract.GenerateResult{Scenes: []contract.Scene{{
		ID: "intro-clip-01", Index: 0, DurationUS: 5_000_000,
		ExecutionMode: scriptpkg.SceneExecutionFixedMedia,
		Clip:          clip, Clips: []*contract.ClipReference{clip},
		Audio: intent, AudioIntents: []capabilityaudio.AudioIntent{intent},
	}}}

	// FinalJobAudioInput changes this fixed scene to the generated audio lane,
	// while retaining the protected AudioClip intent. The clip starts without
	// an AudioPath, matching the production failure that used to skip prepare.
	input := finalJobAudioInput(result, "it")
	if input.Scenes[0].ExecutionMode.IsFixedMedia() || input.Scenes[0].Clip.AudioPath != "" {
		t.Fatalf("fixture must reach prepare with generated mode and empty audio path: mode=%q path=%q", input.Scenes[0].ExecutionMode, input.Scenes[0].Clip.AudioPath)
	}
	snapshot, _, err := clips.PrepareClipAudioSnapshot(context.Background(), &input, clipAudioPrepareStub{path: clipPath}, capabilityaudio.MixVoiceoverOnly)
	if err != nil {
		t.Fatalf("prepare protected clip audio: %v", err)
	}
	if snapshot == nil || snapshot.Facts() != 1 {
		t.Fatalf("prepared clip facts = %v, want one", snapshot)
	}
	if err := snapshot.ApplyTo(&input); err != nil {
		t.Fatalf("apply clip audio snapshot: %v", err)
	}
	if input.Scenes[0].Clip.AudioPath != clipPath {
		t.Fatalf("materialized clip audio path = %q, want %q", input.Scenes[0].Clip.AudioPath, clipPath)
	}
	_, plan, assets, _, err := scriptaudio.CompileCanonicalAudioPlanAudioOnlyWithMixPolicy(input, "it", capabilityaudio.DefaultAudioProfile(), capabilityaudio.MixVoiceoverOnly)
	if err != nil {
		t.Fatalf("compile VOICEOVER_ONLY audio: %v", err)
	}
	if len(assets) != 1 || assets[0].AssetID != clipID || assets[0].Path != clipPath {
		t.Fatalf("compiled audio assets = %+v, want %s at %s", assets, clipID, clipPath)
	}
	if err := scriptaudio.ValidateAudioLayerSeparation(plan); err != nil {
		t.Fatalf("validate VOICEOVER_ONLY layer separation: %v", err)
	}
}
