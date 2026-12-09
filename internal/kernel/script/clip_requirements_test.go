package script

import (
	"reflect"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
)

// TestCollectClipRequirementsMergesBindings pins the rule the CLI and the
// server preflight both depend on: one entry per clip, speech required if ANY
// binding needs subtitles, scenes in binding order, and the protected
// intro/outro media never requiring speech.
func TestCollectClipRequirementsMergesBindings(t *testing.T) {
	env := &GenerationEnvelopeV2{
		Items: []GenerationItemV2{
			{
				Source: SourceSpec{ClipIDs: []string{"clip-source"}},
				ScriptParams: ScriptSpec{
					Segments: []ScriptSegment{
						{ID: "scene-1", ClipIDs: []string{"clip-a"}},
						{ID: "scene-2", ClipIDs: []string{"clip-a", "clip-b"}},
						{ID: "scene-3", ClipIDs: []string{"clip-mute"}, NoVoiceover: true},
					},
				},
				Intro: &FixedSection{ClipIDs: []string{"clip-intro"}},
				Outro: &FixedSection{ClipIDs: []string{"clip-mute"}},
			},
		},
	}
	got := CollectClipRequirements(env)
	want := []ClipRequirement{
		{ClipID: "clip-source", NeedSpeech: true},
		{ClipID: "clip-a", NeedSpeech: true, Scenes: []string{"scene-1", "scene-2"}},
		{ClipID: "clip-b", NeedSpeech: true, Scenes: []string{"scene-2"}},
		{ClipID: "clip-mute", NeedSpeech: false, Scenes: []string{"scene-3"}},
		{ClipID: "clip-intro", NeedSpeech: false},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("requirements = %+v, want %+v", got, want)
	}
}

// TestCollectClipRequirementsDedupesWhitespace guards the small normalisation
// that used to be CLI-only: " clip-a " and "clip-a" are the same asset, and an
// empty id is not a clip at all.
func TestCollectClipRequirementsDedupesWhitespace(t *testing.T) {
	env := &GenerationEnvelopeV2{
		Items: []GenerationItemV2{
			{
				ScriptParams: ScriptSpec{
					Segments: []ScriptSegment{
						{ID: "scene-1", ClipIDs: []string{" clip-a ", "", "   "}},
					},
				},
			},
		},
	}
	got := CollectClipRequirements(env)
	if len(got) != 1 || got[0].ClipID != "clip-a" {
		t.Fatalf("requirements = %+v, want a single trimmed clip-a", got)
	}
}

func TestCollectClipRequirementsNilEnvelope(t *testing.T) {
	if got := CollectClipRequirements(nil); got != nil {
		t.Fatalf("requirements = %+v, want nil", got)
	}
}

// TestClipRequirementCarriesSubtitleLanguages pins the language set the HTTP
// preflight probes: output.languages is deduplicated, and an item without an
// explicit list falls back to its own language (ticket 16, P0-4).
func TestClipRequirementCarriesSubtitleLanguages(t *testing.T) {
	env := &GenerationEnvelopeV2{
		Items: []GenerationItemV2{
			{
				Language: "it",
				Output: OutputSpec{
					Languages: []string{" it ", "en", "it"},
					Render:    VideoRenderSpec{Subtitles: &VideoSubtitlesSpec{Enabled: true}},
				},
				ScriptParams: ScriptSpec{Segments: []ScriptSegment{
					{ID: "s1", ClipIDs: []string{"clip-a"}},
				}},
			},
			{
				Language: "fr",
				ScriptParams: ScriptSpec{Segments: []ScriptSegment{
					{ID: "s2", ClipIDs: []string{"clip-a"}},
				}},
			},
		},
	}
	got := CollectClipRequirements(env)
	if len(got) != 1 {
		t.Fatalf("requirements = %+v, want one clip", got)
	}
	if !reflect.DeepEqual(got[0].SubtitleLanguages, []string{"it", "en", "fr"}) {
		t.Fatalf("languages = %v, want [it en fr]", got[0].SubtitleLanguages)
	}
}

// TestClipRequirementSubtitlesDisabledCarriesNoLanguages keeps a muted render
// from probing a language it will never burn.
func TestClipRequirementSubtitlesDisabledCarriesNoLanguages(t *testing.T) {
	env := &GenerationEnvelopeV2{Items: []GenerationItemV2{{
		Language: "it",
		Output: OutputSpec{
			Languages: []string{"it"},
			Render:    VideoRenderSpec{Subtitles: &VideoSubtitlesSpec{Enabled: false}},
		},
		ScriptParams: ScriptSpec{Segments: []ScriptSegment{{ID: "s1", ClipIDs: []string{"clip-a"}}}},
	}}}
	got := CollectClipRequirements(env)
	if len(got) != 1 || len(got[0].SubtitleLanguages) != 0 {
		t.Fatalf("requirements = %+v, want no subtitle languages", got)
	}
}

// TestClipRequirementPairsWindowStartWithLongestDuration forbids mixing the
// longest duration with another binding's offset: the pair must describe one
// real window.
func TestClipRequirementPairsWindowStartWithLongestDuration(t *testing.T) {
	env := &GenerationEnvelopeV2{Items: []GenerationItemV2{{
		Language: "it",
		ScriptParams: ScriptSpec{Segments: []ScriptSegment{
			{ID: "beat", ClipIDs: []string{"clip-a"}, DurationMS: 14_000, TargetWords: 40},
		}},
		MediaPlan: media.MediaPlanSpec{Intro: &media.VisualSlotPlan{Clips: []media.VisualClip{
			{AssetID: "clip-a", StartMs: 390_000, DurationMs: 58_000},
		}}},
	}}}
	got := CollectClipRequirements(env)
	if len(got) != 1 {
		t.Fatalf("requirements = %+v, want one clip", got)
	}
	if got[0].StartMS != 390_000 || got[0].DurationMS != 58_000 {
		t.Fatalf("window = %d+%d, want start 390000 duration 58000", got[0].StartMS, got[0].DurationMS)
	}
}
