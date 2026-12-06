package scriptgeneration

import (
	"testing"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// Ticket 11: verbatim source text is final narration. When the payload omits
// duration_ms, the scene must get a deterministic speech window instead of
// reaching COMPILING_AUDIO with "has no usable duration".
func TestApplyExplicitSegmentDurationEstimatesVerbatimText(t *testing.T) {
	const text = "La richiesta della Procura di Caltanissetta arriva dopo mesi di indagini e riguarda piu persone."
	req := GenerateRequest{
		SourceLanguage: "it",
		ScriptParams: scriptpkg.ScriptSpec{
			SourceTextVerbatim: true,
			Segments:           []scriptpkg.ScriptSegment{{ID: "contesto-01", SourceText: text}},
		},
	}
	scene := Scene{ID: "contesto-01", Index: 0}
	applyExplicitSegmentDuration(req, &scene)

	want := scriptpkg.EstimateSpeechDurationMS(text, 0)
	if want <= 0 {
		t.Fatalf("estimate produced %d for a %d-word text", want, len(text))
	}
	if scene.DurationMS != want {
		t.Fatalf("scene duration = %dms, want the estimated %dms", scene.DurationMS, want)
	}

	// Explicit duration always wins over the estimate.
	explicit := Scene{ID: "contesto-01", Index: 0}
	req.ScriptParams.Segments[0].DurationMS = 9_000
	applyExplicitSegmentDuration(req, &explicit)
	if explicit.DurationMS != 9_000 {
		t.Fatalf("explicit duration overwritten: %dms", explicit.DurationMS)
	}
}

// Ticket 11: without duration_ms the clip needs a deterministic window too,
// or the later timeline compile rejects the clip for having no usable
// duration. The window is the narration estimate; the asset total is left to
// the resolver, which is the only component that measured it.
func TestApplySegmentClipBindingsEstimatesVerbatimWindow(t *testing.T) {
	const text = "La difesa contesta la datazione del documento e chiede un accertamento tecnico."
	req := GenerateRequest{
		SourceLanguage: "it",
		ScriptParams: scriptpkg.ScriptSpec{
			SourceTextVerbatim: true,
			Segments: []scriptpkg.ScriptSegment{{
				ID: "contesto-02", SourceText: text, ClipIDs: []string{"clip-1"},
			}},
		},
	}
	scenes := []Scene{{ID: "contesto-02", Index: 0}}
	applySegmentClipBindings(req, scenes)

	want := scriptpkg.EstimateSpeechDurationMS(text, 0)
	if want <= 0 {
		t.Fatalf("estimate produced %d", want)
	}
	if len(scenes[0].Clips) != 1 {
		t.Fatalf("clips = %d, want the bound segment clip", len(scenes[0].Clips))
	}
	clip := scenes[0].Clips[0]
	if clip.SourceOutMS != want || clip.SourceInMS != 0 {
		t.Fatalf("window = [%d,%d], want [0,%d]", clip.SourceInMS, clip.SourceOutMS, want)
	}
	if !clip.SourceWindowEstimated {
		t.Fatal("estimated window must not be treated as an explicit caller cut")
	}
	if clip.DurationUS != 0 {
		t.Fatalf("clip duration = %d, want it left to the resolver", clip.DurationUS)
	}
	if scenes[0].DurationMS != want {
		t.Fatalf("scene duration = %dms, want the %dms narration estimate", scenes[0].DurationMS, want)
	}
}

func TestApplyExplicitSegmentDurationLeavesGeneratedTextAlone(t *testing.T) {
	// Generated segments carry a prompt in SourceText, not final narration; a
	// word-count estimate there would reintroduce a planned duration masquerading
	// as a measured one.
	req := GenerateRequest{
		SourceLanguage: "it",
		ScriptParams: scriptpkg.ScriptSpec{
			SourceTextVerbatim: false,
			Segments:           []scriptpkg.ScriptSegment{{ID: "scene-1", SourceText: "Scrivi un contesto di cento parole sul tema."}},
		},
	}
	scene := Scene{ID: "scene-1", Index: 0}
	applyExplicitSegmentDuration(req, &scene)
	if scene.DurationMS != 0 {
		t.Fatalf("generated scene received an estimated window of %dms", scene.DurationMS)
	}
}
