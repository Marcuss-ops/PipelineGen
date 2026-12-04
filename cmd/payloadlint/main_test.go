package main

import (
	"strings"
	"testing"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func compilationEnvelope(segments []scriptpkg.ScriptSegment, subtitles *scriptpkg.VideoSubtitlesSpec, grid *scriptpkg.VideoClipGridSpec) *scriptpkg.GenerationEnvelopeV2 {
	item := scriptpkg.GenerationItemV2{ID: "compilation-1"}
	item.ScriptParams.Segments = segments
	item.Output.Render.Subtitles = subtitles
	item.Output.Render.Grid = grid
	return &scriptpkg.GenerationEnvelopeV2{Items: []scriptpkg.GenerationItemV2{item}}
}

func compilationTemplateItem() ([]scriptpkg.ScriptSegment, *scriptpkg.VideoSubtitlesSpec, *scriptpkg.VideoClipGridSpec) {
	return []scriptpkg.ScriptSegment{
			{ID: "clip-originale-01", NoVoiceover: true, ClipIDs: []string{"clip-a"}},
			{ID: "contesto-01", TargetWords: 25, MinWords: 15, MaxWords: 35},
		},
		&scriptpkg.VideoSubtitlesSpec{Enabled: true, Mode: "burn", StyleID: "subs-young"},
		&scriptpkg.VideoClipGridSpec{Scope: "foreground", Style: "lines", SpacingPX: 96, Color: "#7FA8C8", Opacity: 0.08}
}

// TestCompilationErrorsAcceptsTheCanonicalShape certifies the delivered v2h/v2d
// compilation shape: original-audio cutaways, 15–35 word bridge narration,
// burned subtitles and an active grid.
func TestCompilationErrorsAcceptsTheCanonicalShape(t *testing.T) {
	segments, subtitles, grid := compilationTemplateItem()
	if errs := compilationErrors(compilationEnvelope(segments, subtitles, grid)); len(errs) != 0 {
		t.Fatalf("canonical compilation reported %v", errs)
	}
}

// TestCompilationErrorsRejectsTheV11Shape pins ticket 22: the v11 payload was
// structurally valid but produced a narrated documentary instead of a
// compilation (no cutaways, no short bridges, subtitles disabled).
func TestCompilationErrorsRejectsTheV11Shape(t *testing.T) {
	segments := []scriptpkg.ScriptSegment{
		{ID: "n1", TargetWords: 90, MinWords: 50, MaxWords: 110},
		{ID: "n2", TargetWords: 150, MinWords: 100, MaxWords: 180},
	}
	errs := compilationErrors(compilationEnvelope(segments, &scriptpkg.VideoSubtitlesSpec{Enabled: false}, nil))
	for _, marker := range []string{
		"COMPILATION_NO_CUTAWAY",
		"COMPILATION_NO_BRIDGE",
		"COMPILATION_SUBTITLES_DISABLED",
		"COMPILATION_NO_GRID",
	} {
		if !containsFinding(errs, marker) {
			t.Fatalf("missing %s in %v", marker, errs)
		}
	}
}

// TestCompilationErrorsRejectsACutawayWithoutAClip pins the fail-closed edge: a
// no_voiceover beat without clip_ids has nothing to show.
func TestCompilationErrorsRejectsACutawayWithoutAClip(t *testing.T) {
	segments, subtitles, grid := compilationTemplateItem()
	segments[0].ClipIDs = nil
	if errs := compilationErrors(compilationEnvelope(segments, subtitles, grid)); !containsFinding(errs, "COMPILATION_CUTAWAY_WITHOUT_CLIP") {
		t.Fatalf("missing COMPILATION_CUTAWAY_WITHOUT_CLIP in %v", errs)
	}
}

// TestCompilationErrorsRejectsATooShortBridge pins the raccordo band.
func TestCompilationErrorsRejectsATooShortBridge(t *testing.T) {
	segments, subtitles, grid := compilationTemplateItem()
	segments[1].MinWords = 5
	if errs := compilationErrors(compilationEnvelope(segments, subtitles, grid)); !containsFinding(errs, "COMPILATION_BRIDGE_TOO_SHORT") {
		t.Fatalf("missing COMPILATION_BRIDGE_TOO_SHORT in %v", errs)
	}
}

func containsFinding(findings []string, marker string) bool {
	for _, finding := range findings {
		if strings.Contains(finding, marker) {
			return true
		}
	}
	return false
}
