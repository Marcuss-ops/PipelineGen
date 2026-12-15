package payloadcheck

import (
	"strings"
	"testing"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func TestSubmissionErrorsRejectsHookInSegments(t *testing.T) {
	env := &scriptpkg.GenerationEnvelopeV2{Items: []scriptpkg.GenerationItemV2{{
		ID: "ep01",
		ScriptParams: scriptpkg.ScriptSpec{Segments: []scriptpkg.ScriptSegment{{
			ID:      "hook-01",
			Kind:    "clip",
			Topic:   "apertura",
			ClipIDs: []string{"clip-1"},
		}}},
	}}}
	errs := SubmissionErrors(env)
	joined := strings.Join(errs, "\n")
	if !strings.Contains(joined, "HOOK_SEGMENT_UNSUPPORTED") {
		t.Fatalf("expected HOOK_SEGMENT_UNSUPPORTED, got: %v", errs)
	}
	if !strings.Contains(joined, "items[0].intro") || !strings.Contains(joined, "original_clip") {
		t.Fatalf("expected the supported intro contract in the message, got: %v", errs)
	}
}

func TestSubmissionErrorsAllowsSupportedIntroForms(t *testing.T) {
	cases := map[string]scriptpkg.GenerationItemV2{
		"no_voiceover cutaway": {
			ID: "ep01",
			ScriptParams: scriptpkg.ScriptSpec{Segments: []scriptpkg.ScriptSegment{{
				ID:          "hook-01",
				Kind:        "clip",
				Topic:       "apertura",
				ClipIDs:     []string{"clip-1"},
				NoVoiceover: true,
				AudioMode:   scriptpkg.FixedPlaybackOriginalClip,
			}}},
		},
		"protected intro section": {
			ID: "ep01",
			Intro: &scriptpkg.FixedSection{
				ClipIDs:  []string{"clip-1"},
				Playback: scriptpkg.FixedPlaybackPolicy{AudioMode: scriptpkg.FixedPlaybackOriginalClip},
			},
		},
	}
	for name, item := range cases {
		t.Run(name, func(t *testing.T) {
			errs := SubmissionErrors(&scriptpkg.GenerationEnvelopeV2{Items: []scriptpkg.GenerationItemV2{item}})
			if joined := strings.Join(errs, "\n"); strings.Contains(joined, "HOOK_SEGMENT_UNSUPPORTED") {
				t.Fatalf("unexpected HOOK_SEGMENT_UNSUPPORTED: %v", errs)
			}
		})
	}
}

func TestSubmissionErrorsRejectsInvalidCutawayAudioMode(t *testing.T) {
	env := &scriptpkg.GenerationEnvelopeV2{Items: []scriptpkg.GenerationItemV2{{
		ID: "ep01",
		ScriptParams: scriptpkg.ScriptSpec{Segments: []scriptpkg.ScriptSegment{{
			ID:          "intro-clip-01",
			Topic:       "apertura",
			ClipIDs:     []string{"clip-1"},
			NoVoiceover: true,
			AudioMode:   scriptpkg.FixedPlaybackAudioMode("voiceover"),
		}}},
	}}}
	if joined := strings.Join(SubmissionErrors(env), "\n"); !strings.Contains(joined, "HOOK_SEGMENT_UNSUPPORTED") {
		t.Fatalf("expected invalid audio_mode to be refused, got: %v", joined)
	}
}
