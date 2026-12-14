package finaljob

import (
	"context"
	"fmt"
	"strings"
	"testing"

	capabilityaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	finaljobdto "github.com/Marcuss-ops/PipelineGen/internal/kernel/script/finaljob"
)

// multiClipFixedResolver serves one catalog duration per clip, so a section
// that replays the first clip's window on every placement is visible.
type multiClipFixedResolver struct {
	durations map[string]int64
}

func (r multiClipFixedResolver) ResolveFinalJobAsset(_ context.Context, assetID string) (FinalJobRuntimeAssetV1, error) {
	duration, ok := r.durations[assetID]
	if !ok {
		return FinalJobRuntimeAssetV1{}, fmt.Errorf("unknown fixed asset %q", assetID)
	}
	return finaljobdto.RuntimeAssetFromMap(map[string]any{
		"asset_id": assetID, "drive_file_id": assetID, "url": "velox-drive://" + assetID,
		"sha256": strings.Repeat("a", 64), "size_bytes": int64(10), "duration_ms": duration,
	})
}

func (multiClipFixedResolver) FinalJobPublishedFileSize(context.Context, string) (int64, error) {
	return 12_345, nil
}

// multiClipIntroBuilder builds the Garlasco intro shape: one fixed scene with
// several placements of different lengths, each with its own certified render.
// sceneWindowMS is the scene policy window (the bug copied the first clip's).
func multiClipIntroBuilder(windows []int64, sceneWindowMS, segmentDurationMS int64) (*finalJobSceneBuilder, capabilityaudio.TimelineSegment, contract.Scene) {
	const sceneID = "scene-intro"
	clips := make([]*contract.ClipReference, 0, len(windows))
	intents := make([]capabilityaudio.AudioIntent, 0, len(windows))
	renders := make([]contract.LocalizedRenderResult, 0, len(windows))
	durations := make(map[string]int64, len(windows))
	var totalMS int64
	for i, windowMS := range windows {
		clipID := fmt.Sprintf("intro-clip-%02d", i+1)
		clips = append(clips, &contract.ClipReference{ID: clipID, SourceInMS: 0, SourceOutMS: windowMS})
		intents = append(intents, capabilityaudio.AudioIntent{
			Mode: capabilityaudio.AudioSilence, ClipAssetID: clipID, TimelineDurationUS: windowMS * 1000,
		})
		renders = append(renders, contract.LocalizedRenderResult{
			SceneID: sceneID, Language: "it", ClipID: clipID, Status: "UPLOADED",
			AssetID: "render-" + clipID, DriveFileID: "drive-" + clipID,
			SHA256: strings.Repeat("e", 64), DurationMS: windowMS,
		})
		durations[clipID] = windowMS
		totalMS += windowMS
	}
	scene := contract.Scene{
		ID:            sceneID,
		ExecutionMode: scriptpkg.SceneExecutionFixedMedia,
		DurationMS:    totalMS,
		DurationUS:    totalMS * 1000,
		FixedPlayback: &scriptpkg.FixedPlaybackPolicy{
			AudioMode: scriptpkg.FixedPlaybackSilence, SourceInMS: 0, SourceOutMS: sceneWindowMS,
		},
		Clip:  clips[0],
		Clips: clips,
	}
	if segmentDurationMS == 0 {
		segmentDurationMS = totalMS
	}
	builder := &finalJobSceneBuilder{
		ctx:               context.Background(),
		result:            &contract.GenerateResult{Scenes: []contract.Scene{scene}, LocalizedRenders: renders},
		resolver:          multiClipFixedResolver{durations: durations},
		renderLanguage:    "it",
		scenesByID:        map[string]contract.Scene{scene.ID: scene},
		seenRuntimeAssets: map[string]bool{},
	}
	segment := capabilityaudio.TimelineSegment{
		ID: sceneID, DurationUS: segmentDurationMS * 1000, FixedMedia: true, AudioIntents: intents,
	}
	return builder, segment, scene
}

func remoteSceneDurationsMS(builder *finalJobSceneBuilder) []int64 {
	out := make([]int64, 0, len(builder.remoteScenes))
	for _, scene := range builder.remoteScenes {
		out = append(out, int64(scene.DurationSeconds*1000+0.5))
	}
	return out
}

func assertDurations(t *testing.T, got, want []int64) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("scenes = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("scenes = %v, want %v", got, want)
		}
	}
}

// TestAppendFixedSegmentKeepsEachPlacementWindow pins ticket 01: the 45s scene
// window of the first extract must not bound the 70s extract behind it. Five
// clips of 45/70/56/86/55 seconds must all appear, in order, for 312s.
func TestAppendFixedSegmentKeepsEachPlacementWindow(t *testing.T) {
	windows := []int64{45_000, 70_000, 56_000, 86_000, 55_000}
	builder, segment, scene := multiClipIntroBuilder(windows, 45_000, 312_000)
	if err := builder.appendFixedSegment(segment, scene); err != nil {
		t.Fatalf("a five-extract intro with different windows must be accepted: %v", err)
	}
	if builder.plannedDurationMS != 312_000 {
		t.Fatalf("planned duration = %dms, want 312000ms", builder.plannedDurationMS)
	}
	assertDurations(t, remoteSceneDurationsMS(builder), windows)
}

// TestAppendFixedSegmentKeepsPlacementOrderWhenTheLongestComesFirst repeats the
// same section with the 86s extract in front; the policy window is still 45s.
func TestAppendFixedSegmentKeepsPlacementOrderWhenTheLongestComesFirst(t *testing.T) {
	windows := []int64{86_000, 70_000, 56_000, 55_000, 45_000}
	builder, segment, scene := multiClipIntroBuilder(windows, 45_000, 312_000)
	if err := builder.appendFixedSegment(segment, scene); err != nil {
		t.Fatalf("order must not change the accepted windows: %v", err)
	}
	if builder.plannedDurationMS != 312_000 {
		t.Fatalf("planned duration = %dms, want 312000ms", builder.plannedDurationMS)
	}
	assertDurations(t, remoteSceneDurationsMS(builder), windows)
}

// TestAppendFixedSegmentAcceptsASingleExtractIntro keeps the one-clip case on
// the scene-policy path.
func TestAppendFixedSegmentAcceptsASingleExtractIntro(t *testing.T) {
	builder, segment, scene := multiClipIntroBuilder([]int64{70_000}, 70_000, 70_000)
	if err := builder.appendFixedSegment(segment, scene); err != nil {
		t.Fatalf("a single 70s extract must be accepted: %v", err)
	}
	assertDurations(t, remoteSceneDurationsMS(builder), []int64{70_000})
}

// TestAppendFixedSegmentKeepsThePolicyWindowForASilentMultiClipSection checks
// the silent path: placements without windows still use the authored policy
// window per clip instead of the whole physical asset.
func TestAppendFixedSegmentKeepsThePolicyWindowForASilentMultiClipSection(t *testing.T) {
	const clipA, clipB = "silent-a", "silent-b"
	scene := contract.Scene{
		ID:            "scene-silent-outro",
		ExecutionMode: scriptpkg.SceneExecutionFixedMedia,
		DurationMS:    24_000,
		DurationUS:    24_000_000,
		FixedPlayback: &scriptpkg.FixedPlaybackPolicy{
			AudioMode: scriptpkg.FixedPlaybackSilence, SourceInMS: 0, SourceOutMS: 12_000,
		},
		Clips: []*contract.ClipReference{{ID: clipA}, {ID: clipB}},
	}
	builder := &finalJobSceneBuilder{
		ctx: context.Background(),
		result: &contract.GenerateResult{
			Scenes: []contract.Scene{scene},
			LocalizedRenders: []contract.LocalizedRenderResult{
				{SceneID: scene.ID, Language: "it", ClipID: clipA, Status: "UPLOADED", AssetID: "render-a", DriveFileID: "drive-a", SHA256: strings.Repeat("e", 64), DurationMS: 12_000},
				{SceneID: scene.ID, Language: "it", ClipID: clipB, Status: "UPLOADED", AssetID: "render-b", DriveFileID: "drive-b", SHA256: strings.Repeat("e", 64), DurationMS: 12_000},
			},
		},
		resolver:          multiClipFixedResolver{durations: map[string]int64{clipA: 53_000, clipB: 53_000}},
		renderLanguage:    "it",
		scenesByID:        map[string]contract.Scene{scene.ID: scene},
		seenRuntimeAssets: map[string]bool{},
	}
	segment := capabilityaudio.TimelineSegment{
		ID: scene.ID, DurationUS: 24_000_000, FixedMedia: true,
		AudioIntents: []capabilityaudio.AudioIntent{
			{Mode: capabilityaudio.AudioSilence, TimelineDurationUS: 12_000_000},
			{Mode: capabilityaudio.AudioSilence, TimelineDurationUS: 12_000_000},
		},
	}
	if err := builder.appendFixedSegment(segment, scene); err != nil {
		t.Fatalf("a 12s policy over two silent placements must be accepted: %v", err)
	}
	assertDurations(t, remoteSceneDurationsMS(builder), []int64{12_000, 12_000})
}

// TestAppendFixedSegmentRejectsAWindowMismatch fails closed when the canonical
// duration disagrees with the certified placements, instead of dropping the
// trailing extracts silently.
func TestAppendFixedSegmentRejectsAWindowMismatch(t *testing.T) {
	windows := []int64{45_000, 70_000, 56_000, 86_000, 55_000}
	builder, segment, scene := multiClipIntroBuilder(windows, 45_000, 225_000)
	err := builder.appendFixedSegment(segment, scene)
	if err == nil || !strings.Contains(err.Error(), "does not match its 5 certified placement windows (312000ms)") {
		t.Fatalf("error = %v, want a naming of the 312000ms placements", err)
	}
	if len(builder.remoteScenes) != 0 {
		t.Fatalf("mismatch must fail before appending scenes, got %d", len(builder.remoteScenes))
	}
}
