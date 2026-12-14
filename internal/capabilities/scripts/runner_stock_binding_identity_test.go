package scriptgeneration

import (
	"strings"
	"testing"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// ticketStockScenes is the 2026-12-06 shape: clip + contesto body scenes
// followed by epilogues. The epilogue segment IDs are the only stable
// identity; the positional index in the failing payload (22-27) belonged to
// the middle of the script.
func ticketStockScenes() []Scene {
	return []Scene{
		{ID: "clip-00", Index: 0},
		{ID: "contesto-01", Index: 1},
		{ID: "epilogo-riflessione-01", Index: 2},
		{ID: "epilogo-finale-02", Index: 3},
	}
}

func mixedStockRequest(bindings ...scriptpkg.StockBindingInput) GenerateRequest {
	return GenerateRequest{MediaMode: scriptpkg.MediaModeMixed, StockBindings: bindings}
}

// A binding that names a segment must land on that segment even though its
// position differs from the payload index — this is the v29/v30 fix.
func TestApplyDurableStockBindingsBindsEpilogueBySegmentID(t *testing.T) {
	scenes := ticketStockScenes()
	req := mixedStockRequest(scriptpkg.StockBindingInput{
		Index: 2, IndexSet: true, SegmentID: "epilogo-riflessione-01",
		FolderID: "folder-epilogo", StartMs: 1000, EndMs: 6000,
	})
	if err := applyDurableStockBindings(req, scenes); err != nil {
		t.Fatalf("bind epilogue by segment_id: %v", err)
	}
	if scenes[2].Stock == nil || scenes[2].Stock.FolderID != "folder-epilogo" {
		t.Fatalf("epilogue did not receive its binding: %#v", scenes[2].Stock)
	}
	if scenes[2].DurationMS != 5000 {
		t.Fatalf("epilogue duration = %dms, want 5000ms", scenes[2].DurationMS)
	}
}

// Ticket 11: a verbatim epilogue owns the scene length. The stock window is
// only the per-placement source, so a 4s window must not truncate 34s of
// narration (2026-12-06 validation run).
func TestApplyDurableStockBindingsKeepsVerbatimNarrationOverStockWindow(t *testing.T) {
	text := strings.Repeat("Questa e una frase completa della narrazione. ", 5)
	scenes := []Scene{{ID: "epilogo-01", Text: map[Language]string{"it": text}}}
	req := GenerateRequest{
		MediaMode:      scriptpkg.MediaModeMixed,
		SourceLanguage: "it",
		ScriptParams: scriptpkg.ScriptSpec{
			SourceTextVerbatim: true,
			Segments:           []scriptpkg.ScriptSegment{{ID: "epilogo-01", SourceText: text}},
		},
		StockBindings: []scriptpkg.StockBindingInput{{
			SegmentID: "epilogo-01", FolderID: "folder-epilogo", StartMs: 0, EndMs: 4000,
		}},
	}
	if err := applyDurableStockBindings(req, scenes); err != nil {
		t.Fatalf("bind verbatim epilogue: %v", err)
	}
	want := scriptpkg.EstimateSpeechDurationMS(text, 0)
	if scenes[0].DurationMS != want {
		t.Fatalf("scene duration = %dms, want the %dms narration estimate", scenes[0].DurationMS, want)
	}
}

// The v26 payload named the epilogue but kept index 22. Resolving by identity
// while dropping the contradiction would hide the defect, so it is an error.
func TestApplyDurableStockBindingsRejectsStaleIndexForSegmentID(t *testing.T) {
	scenes := ticketStockScenes()
	req := mixedStockRequest(scriptpkg.StockBindingInput{
		Index: 1, IndexSet: true, SegmentID: "epilogo-riflessione-01", FolderID: "folder-epilogo",
	})
	err := applyDurableStockBindings(req, scenes)
	if err == nil {
		t.Fatal("stale index accepted for segment_id binding")
	}
	if !strings.Contains(err.Error(), "index 1") || !strings.Contains(err.Error(), "position 2") {
		t.Fatalf("error does not name index and position: %v", err)
	}
	if scenes[2].Stock != nil {
		t.Fatal("rejected binding was applied anyway")
	}
}

func TestApplyDurableStockBindingsRejectsUnboundSegmentID(t *testing.T) {
	scenes := ticketStockScenes()
	req := mixedStockRequest(scriptpkg.StockBindingInput{SegmentID: "epilogo-inesistente", FolderID: "f"})
	err := applyDurableStockBindings(req, scenes)
	if err == nil || !strings.Contains(err.Error(), "epilogo-inesistente") {
		t.Fatalf("unbound segment_id error = %v", err)
	}
}

func TestApplyDurableStockBindingsRejectsOutOfRangeIndex(t *testing.T) {
	scenes := ticketStockScenes()
	req := mixedStockRequest(scriptpkg.StockBindingInput{Index: 22, IndexSet: true, FolderID: "f"})
	err := applyDurableStockBindings(req, scenes)
	if err == nil || !strings.Contains(err.Error(), "outside the 4 body scenes") {
		t.Fatalf("out-of-range index error = %v", err)
	}
}

func TestApplyDurableStockBindingsRejectsDuplicateTarget(t *testing.T) {
	scenes := ticketStockScenes()
	req := mixedStockRequest(
		scriptpkg.StockBindingInput{Index: 0, FolderID: "a"},
		scriptpkg.StockBindingInput{SegmentID: "clip-00", FolderID: "b"},
	)
	err := applyDurableStockBindings(req, scenes)
	if err == nil || !strings.Contains(err.Error(), "both target scene") {
		t.Fatalf("duplicate target error = %v", err)
	}
}

func TestApplyDurableStockBindingToSceneRejectsStaleIndex(t *testing.T) {
	req := mixedStockRequest(scriptpkg.StockBindingInput{
		Index: 0, IndexSet: true, SegmentID: "epilogo-riflessione-01", FolderID: "f",
	})
	scene := Scene{ID: "epilogo-riflessione-01"}
	err := applyDurableStockBindingToScene(req, &scene, 2)
	if err == nil {
		t.Fatal("streaming path accepted a stale index")
	}
	if scene.Stock != nil {
		t.Fatal("streaming path applied a rejected binding")
	}
}

func TestValidateStockBindingsAppliedDetectsLostBinding(t *testing.T) {
	scenes := ticketStockScenes()
	req := mixedStockRequest(scriptpkg.StockBindingInput{SegmentID: "epilogo-finale-02", FolderID: "f"})
	if err := ValidateStockBindingsApplied(req, scenes); err == nil || !strings.Contains(err.Error(), "carries no stock binding") {
		t.Fatalf("lost binding not detected: %v", err)
	}
	scenes[3].Stock = &scriptpkg.StockBinding{FolderID: "f"}
	if err := ValidateStockBindingsApplied(req, scenes); err != nil {
		t.Fatalf("valid projection rejected: %v", err)
	}
}
