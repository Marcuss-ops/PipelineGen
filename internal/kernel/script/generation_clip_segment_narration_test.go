package script

import (
	"errors"
	"strings"
	"testing"
)

// In a clips-source item every segment is a clip. A kind=clip segment without
// source_text would inherit the item-level segment_words budget and be sent to
// Gemma/TTS, turning an editorial cutaway into invented narration over footage
// the operator selected. The ingress must refuse it before any provider call;
// on 2026-12-03 this class reached scene_ready_wait and failed the run after
// paying the whole script phase.
func TestValidateRejectsClipSegmentWithoutExplicitNarration(t *testing.T) {
	env := &GenerationEnvelopeV2{Version: EnvelopeVersionCanonical, Items: []GenerationItemV2{{
		ID:        "clip",
		MediaMode: MediaModeClipOnly,
		Source:    SourceSpec{Type: SourceClips, ClipIDs: []string{"clip-1"}},
		ScriptParams: ScriptSpec{
			TargetWords: 100,
			Segments: []ScriptSegment{{
				ID: "seg-1", Kind: "clip", Topic: "topic", ClipIDs: []string{"clip-1"},
			}},
		},
	}}}

	err := env.Validate()
	var invalid *PlanInvalidError
	if !errors.As(err, &invalid) {
		t.Fatalf("Validate error = %v, want PlanInvalidError", err)
	}
	details := strings.Join(invalid.Details, " ")
	if !strings.Contains(details, "kind=clip without source_text must set no_voiceover=true") {
		t.Fatalf("details = %v, want the clip-narration contract diagnostic", invalid.Details)
	}
}

// The same cutaway is admissible once it states that it owns no narration.
func TestValidateAcceptsClipCutawayWithNoVoiceover(t *testing.T) {
	env := &GenerationEnvelopeV2{Version: EnvelopeVersionCanonical, Items: []GenerationItemV2{{
		ID:        "clip",
		MediaMode: MediaModeClipOnly,
		Source:    SourceSpec{Type: SourceClips, ClipIDs: []string{"clip-1"}},
		ScriptParams: ScriptSpec{
			TargetWords: 100,
			Segments: []ScriptSegment{{
				ID: "seg-1", Kind: "clip", Topic: "topic", ClipIDs: []string{"clip-1"}, NoVoiceover: true,
			}},
		},
	}}}
	if err := env.Validate(); err != nil {
		t.Fatalf("silent clip cutaway should be admitted: %v", err)
	}
}
