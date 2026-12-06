package payloadcheck

import (
	"strings"
	"testing"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// ticket02Envelope reproduces the 2026-12-06 v26 shape: the epilogue bindings
// carry the correct segment_id but the index of the middle of the script.
func ticket02Envelope(bindings ...scriptpkg.StockBindingInput) *scriptpkg.GenerationEnvelopeV2 {
	segments := make([]scriptpkg.ScriptSegment, 0, 50)
	for i := 0; i < 44; i++ {
		segments = append(segments, scriptpkg.ScriptSegment{ID: "clip-" + itoa(i)})
	}
	segments = append(segments,
		scriptpkg.ScriptSegment{ID: "epilogo-riflessione-01"},
		scriptpkg.ScriptSegment{ID: "epilogo-riflessione-02"},
		scriptpkg.ScriptSegment{ID: "epilogo-finale"},
	)
	return &scriptpkg.GenerationEnvelopeV2{Items: []scriptpkg.GenerationItemV2{{
		ID:           "contorno",
		ScriptParams: scriptpkg.ScriptSpec{Segments: segments},
		Output:       scriptpkg.OutputSpec{StockBindings: bindings},
	}}}
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	var digits []byte
	for i > 0 {
		digits = append([]byte{byte('0' + i%10)}, digits...)
		i /= 10
	}
	return string(digits)
}

func hasCode(findings []string, code string) bool {
	for _, finding := range findings {
		if strings.Contains(finding, code) {
			return true
		}
	}
	return false
}

// A stale index next to a correct segment_id must be refused before the run
// pays for script, TTS and renders. The runtime would otherwise bind the
// epilogue's stock clip to scene 22.
func TestSubmissionErrorsRejectsStockBindingIndexMismatch(t *testing.T) {
	env := ticket02Envelope(scriptpkg.StockBindingInput{
		Index: 22, IndexSet: true, SegmentID: "epilogo-riflessione-01", FolderID: "folder",
	})
	findings := SubmissionErrors(env)
	if !hasCode(findings, "STOCK_BINDING_INDEX_MISMATCH") {
		t.Fatalf("mismatch not reported: %v", findings)
	}
	if !strings.Contains(findings[0], "position 44") {
		t.Fatalf("finding does not name the real position: %v", findings)
	}
}

func TestSubmissionErrorsAcceptsConsistentStockBinding(t *testing.T) {
	env := ticket02Envelope(scriptpkg.StockBindingInput{
		Index: 44, IndexSet: true, SegmentID: "epilogo-riflessione-01", FolderID: "folder",
	})
	if findings := SubmissionErrors(env); len(findings) != 0 {
		t.Fatalf("consistent binding rejected: %v", findings)
	}
}

func TestSubmissionErrorsRejectsUnboundStockSegment(t *testing.T) {
	env := ticket02Envelope(scriptpkg.StockBindingInput{SegmentID: "epilogo-inesistente", FolderID: "folder"})
	if findings := SubmissionErrors(env); !hasCode(findings, "STOCK_BINDING_UNBOUND") {
		t.Fatalf("unbound segment_id not reported: %v", findings)
	}
}

func TestSubmissionErrorsRejectsStockBindingOutsideSegments(t *testing.T) {
	env := ticket02Envelope(scriptpkg.StockBindingInput{Index: 99, IndexSet: true, FolderID: "folder"})
	if findings := SubmissionErrors(env); !hasCode(findings, "STOCK_BINDING_INDEX_OUT_OF_RANGE") {
		t.Fatalf("out-of-range index not reported: %v", findings)
	}
}

func TestSubmissionErrorsRejectsDuplicateStockTarget(t *testing.T) {
	env := ticket02Envelope(
		scriptpkg.StockBindingInput{Index: 44, FolderID: "a"},
		scriptpkg.StockBindingInput{SegmentID: "epilogo-riflessione-01", FolderID: "b"},
	)
	if findings := SubmissionErrors(env); !hasCode(findings, "STOCK_BINDING_DUPLICATE") {
		t.Fatalf("duplicate target not reported: %v", findings)
	}
}

// scene_id names a runtime scene the payload does not declare, so a binding
// that only carries scene_id stays accepted; segment_id is the identity the
// preflight can prove.
func TestSubmissionErrorsLeavesSceneIDOnlyBindingAlone(t *testing.T) {
	env := ticket02Envelope(scriptpkg.StockBindingInput{Index: 0, IndexSet: true, SceneID: "scene-0", FolderID: "f"})
	if findings := SubmissionErrors(env); len(findings) != 0 {
		t.Fatalf("scene_id-only binding rejected: %v", findings)
	}
}
