package scriptgeneration

import (
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// Ticket 01, acceptance 3: a durable result must say whether a scene's
// narration was generated or supplied by the operator, even when the payload
// also declares a model.
func TestMaterializeVerbatimSourceTextScenesMarksOperatorText(t *testing.T) {
	req := GenerateRequest{
		Source:         Source{Type: SourceText, SourceText: "ignored"},
		SourceLanguage: "it",
		ScriptParams: scriptpkg.ScriptSpec{Segments: []scriptpkg.ScriptSegment{
			{ID: "contesto-01", SourceText: "Testo scritto dall'operatore."},
		}},
	}
	scenes, err := materializeVerbatimSourceTextScenes(req)
	if err != nil {
		t.Fatalf("materialize verbatim: %v", err)
	}
	if len(scenes) != 1 || scenes[0].TextSource != contract.SceneTextSourceVerbatim {
		t.Fatalf("verbatim text_source = %q, want %q", scenes[0].TextSource, contract.SceneTextSourceVerbatim)
	}
}

func TestMaterializeGeneratedScenesMarksGeneratedText(t *testing.T) {
	req := GenerateRequest{
		Source:         Source{Type: SourceText, SourceText: "Primo paragrafo.\n\nSecondo paragrafo."},
		SourceLanguage: "it",
		ScriptParams: scriptpkg.ScriptSpec{SegmentWords: 30, Segments: []scriptpkg.ScriptSegment{
			{ID: "a", Topic: "a", SourceText: "Primo paragrafo."},
			{ID: "b", Topic: "b", SourceText: "Secondo paragrafo."},
		}},
	}
	scenes := materializeGeneratedScenes(req, []Scene{{ID: "scene-0", Text: map[Language]string{"it": "Primo paragrafo. Secondo paragrafo."}}})
	if len(scenes) != 2 {
		t.Fatalf("materialized scenes = %d, want 2", len(scenes))
	}
	for _, scene := range scenes {
		if scene.TextSource != contract.SceneTextSourceGenerated {
			t.Fatalf("scene %q text_source = %q, want %q", scene.ID, scene.TextSource, contract.SceneTextSourceGenerated)
		}
	}
}
