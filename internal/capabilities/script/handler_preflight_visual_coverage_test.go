package script

import (
	"net/http"
	"strings"
	"testing"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// Postmortem ticket 04: the canary1 shape (1,810-word epilogue bound to one
// 62 s clip, no stock binding) must fail in preflight with the stable code
// before any job or render exists.
func TestScriptPreflightRejectsEpilogueExceedingBoundClip(t *testing.T) {
	ready := true
	reader := fakeAssetReader{facts: map[string]AssetPreflightFact{
		"yt_jdr5-Qx479g_592_654_v1": {
			ClipID: "yt_jdr5-Qx479g_592_654_v1", MediaType: "video",
			LifecycleState: "ACTIVE", AssetState: "READY", DurationMS: 62_000, TextTracks: 1,
			VideoAssemblyReady: &ready,
			LocalPath:          "data/media/clips/general/yt_jdr5-Qx479g_592_654_v1.mp4", HasLocalFile: true,
		},
	}}
	body := `{
	  "version": 3,
	  "items": [{
	    "id": "garlasco-ep01",
	    "language": "it",
	    "title": "Garlasco Ep.01",
	    "source": {"type": "text", "topic": "epilogo", "source_text": "testo"},
	    "script_params": {
	      "target_words": 1810,
	      "segments": [{
	        "id": "epilogo-finale", "kind": "narration", "topic": "epilogo",
	        "target_words": 1810, "clip_ids": ["yt_jdr5-Qx479g_592_654_v1"]
	      }]
	    }
	  }]
	}`
	rec := postPreflight(t, reader, body)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	got := rec.Body.String()
	for _, want := range []string{"SCENE_TTS_EXCEEDS_VISUAL_SOURCE", "epilogo-finale", "1810", "62s", "yt_jdr5-Qx479g_592_654_v1"} {
		if !strings.Contains(got, want) {
			t.Fatalf("body missing %q: %s", want, got)
		}
	}
}

func TestSceneVisualCoverageExemptsStockBoundSegment(t *testing.T) {
	env := &scriptpkg.GenerationEnvelopeV2{Items: []scriptpkg.GenerationItemV2{{
		ID: "item",
		ScriptParams: scriptpkg.ScriptSpec{Segments: []scriptpkg.ScriptSegment{{
			ID: "epilogo-finale", Kind: "narration", TargetWords: 1810,
			ClipIDs: []string{"short-clip"},
		}}},
		Output: scriptpkg.OutputSpec{StockBindings: []scriptpkg.StockBindingInput{{
			SceneID: "epilogo-finale", SegmentID: "epilogo-finale", FolderID: "stock-folder",
		}}},
	}}}
	report := preflightReport{Assets: []assetPreflightCheck{{ClipID: "short-clip", DurationMS: 62_000, OK: true}}}
	collectSceneVisualCoverage(env, &report)
	if len(report.Errors) != 0 {
		t.Fatalf("stock-bound segment was rejected: %v", report.Errors)
	}
}

func TestFinalPreflightWarnsOnTightNarrationWithoutRejecting(t *testing.T) {
	env := &scriptpkg.GenerationEnvelopeV2{FinalJob: true, Items: []scriptpkg.GenerationItemV2{{ID: "it", ScriptParams: scriptpkg.ScriptSpec{Segments: []scriptpkg.ScriptSegment{{ID: "epilogo", TargetWords: 118, ClipIDs: []string{"clip"}}}}}}}
	report := preflightReport{Assets: []assetPreflightCheck{{ClipID: "clip", DurationMS: 45000, OK: true}}}
	collectSceneVisualCoverage(env, &report)
	if len(report.Errors) != 0 || len(report.Warnings) != 1 || !strings.Contains(report.Warnings[0], "47200ms") {
		t.Fatalf("%v / %v", report.Errors, report.Warnings)
	}
}
