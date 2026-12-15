package texttracks

// ass_content_test.go — determinism + fail-closed contract for the canonical
// ASS content generator (CompileASSContent), the single owner of ASS content
// generation shared by the durable materializer and clip.render's subtitle
// compiler. Identical cues + style must ALWAYS produce identical bytes.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset/detail"
)

func testCues() []detail.TimedCue {
	return []detail.TimedCue{
		{StartMs: 0, EndMs: 3280, Text: "hello"},
		{StartMs: 3280, EndMs: 6000, Text: "world"},
	}
}

func TestCompileASSContent_Deterministic(t *testing.T) {
	first, err := CompileASSContent(testCues(), "shorts-v1")
	if err != nil {
		t.Fatalf("CompileASSContent: %v", err)
	}
	second, err := CompileASSContent(testCues(), "shorts-v1")
	if err != nil {
		t.Fatalf("CompileASSContent (2nd): %v", err)
	}
	if first != second {
		t.Fatalf("determinism violated: identical cues+style produced different bytes")
	}
	if !strings.HasPrefix(first, "[Script Info]") {
		t.Fatalf("expected ASS [Script Info] header, got: %q", first[:min(len(first), 40)])
	}
	if !strings.Contains(first, "Style: shorts-v1,") {
		t.Fatalf("expected style line with shorts-v1, got:\n%s", first)
	}
	if strings.Count(first, "Dialogue:") != 2 {
		t.Fatalf("expected 2 Dialogue lines, got:\n%s", first)
	}
}

func TestCompileASSContent_StyleChangesBytes(t *testing.T) {
	base, _ := CompileASSContent(testCues(), "shorts-v1")
	other, _ := CompileASSContent(testCues(), "shorts-v2")
	if base == other {
		t.Fatalf("different styles must produce different bytes")
	}
}

func TestCompileASSContent_EmptyCuesFailsClosed(t *testing.T) {
	if _, err := CompileASSContent(nil, "shorts-v1"); err == nil {
		t.Fatalf("expected error for empty cues, got nil")
	}
}

func TestCompileASSContent_PoppinsPresetStrongerShadow(t *testing.T) {
	content, err := CompileASSContent(testCues(), "matt-damon-benchmark-v1-poppins")
	if err != nil {
		t.Fatalf("CompileASSContent: %v", err)
	}
	// Style row must carry the Poppins font name and the stronger ASS shadow.
	// Format: Name, Fontname, Fontsize, ..., BorderStyle, Outline, Shadow, ...
	if !strings.Contains(content, "Style: matt-damon-benchmark-v1-poppins,Poppins,58,") {
		t.Fatalf("expected Poppins style row, got:\n%s", content)
	}
	if !strings.Contains(content, ",1,0,0,0,100,100,0,0,1,4.0,6,") {
		t.Fatalf("expected Poppins outline 4.0 + shadow 6 in the style row, got:\n%s", content)
	}
}

func TestResolveFontPreset_PoppinsHasStrongerShadowThanMontserrat(t *testing.T) {
	poppins := ResolveFontPreset("matt-damon-benchmark-v1-poppins")
	if poppins.FontName != "Poppins" || poppins.Shadow <= 3 {
		t.Fatalf("poppins preset = %+v; want FontName Poppins with shadow > 3", poppins)
	}
	montserrat := ResolveFontPreset("shorts-v1")
	if montserrat.FontName != "Montserrat" || montserrat.Shadow >= poppins.Shadow {
		t.Fatalf("montserrat fallback = %+v; want default shadow strictly smaller than poppins", montserrat)
	}
}

func TestResolveFontPreset_YoungFamilyIsDistinct(t *testing.T) {
	base := ResolveFontPreset("subs-young")
	if base.FontName != "Poppins" || base.FontSize != 54 {
		t.Fatalf("subs-young preset = %+v; want Poppins @ 54", base)
	}

	pop := ResolveFontPreset("subs-young-pop")
	if pop.FontName != "Poppins" || pop.FontSize <= base.FontSize || pop.Shadow <= base.Shadow {
		t.Errorf("subs-young-pop = %+v; want a bolder/larger Poppins variant than %+v", pop, base)
	}

	clean := ResolveFontPreset("subs-young-clean")
	if clean.FontName != "Montserrat" || clean.Shadow >= base.Shadow {
		t.Errorf("subs-young-clean = %+v; want the lighter Montserrat variant", clean)
	}

	// Centring is an alignment axis owned by CompileASSContent, not a
	// typography change: the center variant keeps the base preset.
	if center := ResolveFontPreset("subs-young-center"); center != base {
		t.Errorf("subs-young-center = %+v; want the base young typography %+v", center, base)
	}

	// No young id may silently fall back to the montserrat default just
	// because the substring order changed.
	fallback := ResolveFontPreset("shorts-v1")
	for _, id := range []string{"subs-young", "subs-young-pop", "subs-young-clean", "subs-young-center"} {
		if got := ResolveFontPreset(id); got == fallback {
			t.Errorf("ResolveFontPreset(%q) fell back to the default preset %+v", id, got)
		}
	}
}

func TestCompileASSContent_YoungVariantsDifferAndCenterAligns(t *testing.T) {
	base, err := CompileASSContent(testCues(), "subs-young")
	if err != nil {
		t.Fatalf("CompileASSContent(subs-young): %v", err)
	}
	if !strings.Contains(base, "Style: subs-young,Poppins,54,") {
		t.Fatalf("expected the young style row, got:\n%s", base)
	}
	// Bold, outline 4.0, shadow 5, alignment 2 (bottom-center), safe-area
	// marginV 96 for two lines at 1080p.
	if !strings.Contains(base, ",1,4.0,5,2,10,10,96,1") {
		t.Fatalf("expected bottom-center safe-area alignment for the base young preset, got:\n%s", base)
	}

	center, err := CompileASSContent(testCues(), "subs-young-center")
	if err != nil {
		t.Fatalf("CompileASSContent(subs-young-center): %v", err)
	}
	// Alignment 5 (true screen center) is derived from the "center" token.
	if !strings.Contains(center, ",1,4.0,5,5,10,10,96,1") {
		t.Fatalf("expected centered alignment for subs-young-center, got:\n%s", center)
	}

	clean, err := CompileASSContent(testCues(), "subs-young-clean")
	if err != nil {
		t.Fatalf("CompileASSContent(subs-young-clean): %v", err)
	}
	if clean == base || clean == center {
		t.Fatalf("young variants must produce distinct ASS bytes")
	}
}

func TestCompileASSContent_ValidatesThroughValidateASSFile(t *testing.T) {
	content, err := CompileASSContent(testCues(), "")
	if err != nil {
		t.Fatalf("CompileASSContent: %v", err)
	}
	path := filepath.Join(t.TempDir(), "subtitles.ass")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	// Default style applied; last cue ends at 6000ms — within a 6250ms clip.
	if err := ValidateASSFile(path, 6250); err != nil {
		t.Fatalf("ValidateASSFile: %v", err)
	}
	// Beyond duration + 250ms tolerance → fail closed.
	if err := ValidateASSFile(path, 5000); err == nil {
		t.Fatalf("expected validation error when last cue exceeds clip duration, got nil")
	}
}

func TestResolveFontPreset_OswaldIsHonored(t *testing.T) {
	preset := ResolveFontPreset("vidrush-default-oswald")
	if preset.FontName != "Oswald" {
		t.Fatalf("oswald preset = %+v; want FontName Oswald", preset)
	}
	content, err := CompileASSContent(testCues(), "vidrush-default-oswald")
	if err != nil {
		t.Fatalf("CompileASSContent: %v", err)
	}
	if !strings.Contains(content, "Style: vidrush-default-oswald,Oswald,58,") {
		t.Fatalf("expected Oswald style row, got:\n%s", content)
	}
}

func TestCompileASSContent_DecodesHTMLEntities(t *testing.T) {
	cues := []detail.TimedCue{{StartMs: 0, EndMs: 1000, Text: "&gt; &gt; hello &amp; goodbye"}}
	content, err := CompileASSContent(cues, "vidrush-default-oswald")
	if err != nil {
		t.Fatalf("CompileASSContent: %v", err)
	}
	if strings.Contains(content, "&gt;") || strings.Contains(content, "&amp;") {
		t.Fatalf("expected decoded ASS text, got:\n%s", content)
	}
	if !strings.Contains(content, "> > hello & goodbye") {
		t.Fatalf("expected decoded speaker markers, got:\n%s", content)
	}
}

// TestCompileASSContent_NeverExceedsTwoLines pins the hard on-screen budget on
// the writer itself: a lane that skips short-form normalization must still get
// at most two Dialogue lines, without losing any word.
func TestCompileASSContent_NeverExceedsTwoLines(t *testing.T) {
	long := "questo è un testo molto lungo che normalmente si aprirebbe in quattro o cinque righe una sotto l'altra e non si leggerebbe più niente"
	cues := []detail.TimedCue{{StartMs: 0, EndMs: 7000, Text: long}}
	content, err := CompileASSContent(cues, "shorts-v1")
	if err != nil {
		t.Fatalf("CompileASSContent: %v", err)
	}
	lines := 0
	for _, line := range strings.Split(content, "\n") {
		if !strings.HasPrefix(line, "Dialogue:") {
			continue
		}
		lines = strings.Count(line, `\N`) + 1
	}
	if lines > MaxShortFormLines {
		t.Fatalf("Dialogue wraps to %d lines, want <= %d:\n%s", lines, MaxShortFormLines, content)
	}
	for _, word := range strings.Fields(long) {
		if !strings.Contains(content, word) {
			t.Fatalf("bounded wrap dropped word %q:\n%s", word, content)
		}
	}
}

func TestShortFormPolicy_MaxLinesIsCapped(t *testing.T) {
	p := ShortFormPolicy{MaxLines: 5}.withDefaults()
	if p.MaxLines != MaxShortFormLines {
		t.Fatalf("MaxLines = %d, want hard cap %d", p.MaxLines, MaxShortFormLines)
	}
}
