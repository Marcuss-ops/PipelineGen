package payloadcheck

import (
	"strings"
	"testing"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func clipSegmentEnvelope(segment scriptpkg.ScriptSegment) *scriptpkg.GenerationEnvelopeV2 {
	return &scriptpkg.GenerationEnvelopeV2{
		Items: []scriptpkg.GenerationItemV2{{
			ID:           "gratteri",
			ScriptParams: scriptpkg.ScriptSpec{Segments: []scriptpkg.ScriptSegment{segment}},
		}},
	}
}

// TestSemanticErrorsRejectsUndeclaredClipVoiceover pins Ticket 04's preflight
// guard: kind:"clip" + clip_ids with no narration decision inherits
// segment_words and silently grows a long voiceover over the original audio
// (clip-originale-19..23 in v1–v4).
func TestSemanticErrorsRejectsUndeclaredClipVoiceover(t *testing.T) {
	errs := SemanticErrors(clipSegmentEnvelope(scriptpkg.ScriptSegment{
		ID:      "clip-originale-19",
		Kind:    "clip",
		ClipIDs: []string{"c19"},
	}))
	if len(errs) != 1 || !strings.Contains(errs[0], "CLIP_SEGMENT_VOICEOVER_UNDECLARED") {
		t.Fatalf("errors=%v, want one CLIP_SEGMENT_VOICEOVER_UNDECLARED", errs)
	}
}

// TestSemanticErrorsAcceptsDeclaredClipSegments pins the three ways a caller
// can declare the intent, so the gate cannot fire on a deliberate narration.
func TestSemanticErrorsAcceptsDeclaredClipSegments(t *testing.T) {
	cases := map[string]scriptpkg.ScriptSegment{
		"cutaway":         {ID: "clip-a", Kind: "clip", ClipIDs: []string{"c1"}, NoVoiceover: true},
		"explicit_budget": {ID: "clip-b", Kind: "clip", ClipIDs: []string{"c2"}, TargetWords: 18},
		"explicit_text":   {ID: "clip-c", Kind: "clip", ClipIDs: []string{"c3"}, SourceText: "Il testimone ricostruisce la vicenda."},
	}
	for name, segment := range cases {
		t.Run(name, func(t *testing.T) {
			for _, err := range SemanticErrors(clipSegmentEnvelope(segment)) {
				if strings.Contains(err, "CLIP_SEGMENT_VOICEOVER_UNDECLARED") {
					t.Fatalf("declared segment rejected: %s", err)
				}
			}
		})
	}
}
