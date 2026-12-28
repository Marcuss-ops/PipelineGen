package payloadcheck

import (
	"strings"
	"testing"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func visualTestItem(segments ...scriptpkg.ScriptSegment) scriptpkg.GenerationItemV2 {
	return scriptpkg.GenerationItemV2{
		ID:           "doc",
		Language:     "it",
		ScriptParams: scriptpkg.ScriptSpec{Segments: segments},
	}
}

func visualTestEnvelope(finalJob bool, items ...scriptpkg.GenerationItemV2) *scriptpkg.GenerationEnvelopeV2 {
	return &scriptpkg.GenerationEnvelopeV2{FinalJob: finalJob, Items: items}
}

// TestFinalJobRejectsSceneWithoutVisualSource reproduces payload v3: six bare
// narration epilogues, no clip_ids, no stock binding, image and phrase lanes
// disabled. Every one must be named before a render is paid for.
func TestFinalJobRejectsSceneWithoutVisualSource(t *testing.T) {
	segments := make([]scriptpkg.ScriptSegment, 0, 6)
	for i := 1; i <= 6; i++ {
		segments = append(segments, scriptpkg.ScriptSegment{
			ID: "epilogo-0" + string(rune('0'+i)), Kind: "narration", Topic: "epilogo",
		})
	}
	env := visualTestEnvelope(true, visualTestItem(segments...))

	got := sceneVisualSourceErrors(env)
	if len(got) != 6 {
		t.Fatalf("errors = %v, want one per epilogue", got)
	}
	for i, finding := range got {
		if !strings.Contains(finding, "SCENE_WITHOUT_VISUAL_SOURCE") {
			t.Fatalf("finding %d = %q, want SCENE_WITHOUT_VISUAL_SOURCE", i, finding)
		}
		if !strings.Contains(finding, "epilogo-0"+string(rune('0'+i+1))) {
			t.Fatalf("finding %d = %q, want the segment id", i, finding)
		}
	}
}

func TestFinalJobAcceptsClipBackedScene(t *testing.T) {
	env := visualTestEnvelope(true, visualTestItem(scriptpkg.ScriptSegment{
		ID: "s1", Kind: "clip", Topic: "topic", ClipIDs: []string{"clip-a"},
	}))
	if got := sceneVisualSourceErrors(env); len(got) != 0 {
		t.Fatalf("errors = %v, want none", got)
	}
}

func TestFinalJobAcceptsStockBindingBySegmentID(t *testing.T) {
	item := visualTestItem(scriptpkg.ScriptSegment{ID: "s1", Kind: "narration", Topic: "topic"})
	item.Output.StockBindings = []scriptpkg.StockBindingInput{{
		SegmentID: "s1", AssetID: "stock-a",
	}}
	if got := sceneVisualSourceErrors(visualTestEnvelope(true, item)); len(got) != 0 {
		t.Fatalf("errors = %v, want none", got)
	}
}

func TestFinalJobAcceptsStockBindingByIndex(t *testing.T) {
	item := visualTestItem(scriptpkg.ScriptSegment{ID: "s1", Kind: "narration", Topic: "topic"})
	item.Output.StockBindings = []scriptpkg.StockBindingInput{{
		Index: 0, IndexSet: true, AssetID: "stock-a",
	}}
	if got := sceneVisualSourceErrors(visualTestEnvelope(true, item)); len(got) != 0 {
		t.Fatalf("errors = %v, want none", got)
	}
}

// TestSceneIDOnlyBindingIsUnprovenNotSilent: a scene_id-only binding cannot be
// resolved statically. When it is the only claimed coverage, the report must
// say so instead of looking at the naked scene and staying silent.
func TestSceneIDOnlyBindingIsUnprovenNotSilent(t *testing.T) {
	item := visualTestItem(scriptpkg.ScriptSegment{ID: "s1", Kind: "narration", Topic: "topic"})
	item.Output.StockBindings = []scriptpkg.StockBindingInput{{SceneID: "runtime-scene", AssetID: "stock-a"}}
	got := sceneVisualSourceErrors(visualTestEnvelope(true, item))
	joined := strings.Join(got, "\n")
	for _, want := range []string{"SCENE_WITHOUT_VISUAL_SOURCE", "SCENE_VISUAL_SOURCE_UNPROVEN"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("errors = %v, want %s", got, want)
		}
	}
}

func TestStockOnlyWithoutPoolWarns(t *testing.T) {
	item := visualTestItem(scriptpkg.ScriptSegment{ID: "s1", Kind: "clip", Topic: "topic"})
	item.MediaMode = scriptpkg.MediaModeStockOnly
	warnings := sceneVisualSourceWarnings(visualTestEnvelope(true, item))
	if len(warnings) != 1 || !strings.Contains(warnings[0], "STOCK_SOURCE_MISSING") {
		t.Fatalf("warnings = %v, want one STOCK_SOURCE_MISSING", warnings)
	}
	// Coverage is not an error for stock_only: the run picks the assets.
	if errors := sceneVisualSourceErrors(visualTestEnvelope(true, item)); len(errors) != 0 {
		t.Fatalf("errors = %v, want none for stock_only", errors)
	}
}

func TestStockOnlyWithDirectAssetBindingDoesNotWarn(t *testing.T) {
	item := visualTestItem(scriptpkg.ScriptSegment{ID: "s1", Kind: "narration", Topic: "topic"})
	item.MediaMode = scriptpkg.MediaModeStockOnly
	item.Output.StockBindings = []scriptpkg.StockBindingInput{{SegmentID: "s1", AssetID: "yt_asset_01"}}
	if warnings := sceneVisualSourceWarnings(visualTestEnvelope(true, item)); len(warnings) != 0 {
		t.Fatalf("warnings = %v, want none for an explicit asset binding", warnings)
	}
}

func TestStockOnlyWithDriveFileBindingDoesNotWarn(t *testing.T) {
	item := visualTestItem(scriptpkg.ScriptSegment{ID: "s1", Kind: "narration", Topic: "topic"})
	item.MediaMode = scriptpkg.MediaModeStockOnly
	item.Output.StockBindings = []scriptpkg.StockBindingInput{{SegmentID: "s1", DriveLink: "https://drive.google.com/file/d/file-1/view"}}
	if warnings := sceneVisualSourceWarnings(visualTestEnvelope(true, item)); len(warnings) != 0 {
		t.Fatalf("warnings = %v, want none for an explicit Drive file binding", warnings)
	}
}

func TestNonNullFinalJobIsNotGated(t *testing.T) {
	env := visualTestEnvelope(false, visualTestItem(scriptpkg.ScriptSegment{
		ID: "s1", Kind: "narration", Topic: "topic",
	}))
	if got := sceneVisualSourceErrors(env); len(got) != 0 {
		t.Fatalf("errors = %v, want none for script_only", got)
	}
}

func TestPhraseOverlayCountsAsVisualSource(t *testing.T) {
	item := visualTestItem(scriptpkg.ScriptSegment{ID: "s1", Kind: "narration", Topic: "topic", ShortPhraseOverlay: true})
	if got := sceneVisualSourceErrors(visualTestEnvelope(true, item)); len(got) != 0 {
		t.Fatalf("errors = %v, want the phrase lane to count", got)
	}

	item = visualTestItem(scriptpkg.ScriptSegment{ID: "s2", Kind: "narration", Topic: "topic"})
	item.OverlayCategories = map[scriptpkg.OverlayCategory]scriptpkg.Toggle{
		scriptpkg.OverlayCategoryPhrases: scriptpkg.ToggleEnabled,
	}
	if got := sceneVisualSourceErrors(visualTestEnvelope(true, item)); len(got) != 0 {
		t.Fatalf("errors = %v, want the inherited phrase lane to count", got)
	}
}

func TestSceneImagesCountAsVisualSource(t *testing.T) {
	item := visualTestItem(scriptpkg.ScriptSegment{ID: "s1", Kind: "narration", Topic: "topic"})
	item.Output.GenerateSceneImages = scriptpkg.ToggleEnabled
	item.ScriptParams.ImagesPerScene = 2
	if got := sceneVisualSourceErrors(visualTestEnvelope(true, item)); len(got) != 0 {
		t.Fatalf("errors = %v, want scene images to count", got)
	}
}
