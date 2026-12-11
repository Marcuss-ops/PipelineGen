package cliprender

import (
	"testing"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// TestDefaultSubtitleStyleComesFromTheCanonicalRegistry removes the third
// hardcoded 58 px: the request fallback must be the ASS projection of the
// documented default preset.
func TestDefaultSubtitleStyleComesFromTheCanonicalRegistry(t *testing.T) {
	preset := scriptpkg.ASSFontPresetFor(scriptpkg.DefaultASSSubtitlePresetID)
	req := &RenderRequest{Subtitles: &SubtitlesSpec{Enabled: true}}
	req.Normalize()
	style := req.Subtitles.Style
	if style == nil {
		t.Fatal("enabled subtitles without a style must receive the default style")
	}
	if style.Font != preset.FontName || style.FontSizePX != float64(preset.FontSize) {
		t.Fatalf("default subtitle style = font %q size %v, want registry projection %q/%d",
			style.Font, style.FontSizePX, preset.FontName, preset.FontSize)
	}
	if !scriptpkg.IsValidSubtitlePreset(scriptpkg.DefaultASSSubtitlePresetID) {
		t.Fatalf("default preset %q is not a canonical registry id", scriptpkg.DefaultASSSubtitlePresetID)
	}
}

// TestCanonicalSubtitleRegistryProjectionsAgree is the ticket-16 parity gate:
// every canonical id is valid, the generation projection and the ASS projection
// agree on the family and both are produced by the one registry.
func TestCanonicalSubtitleRegistryProjectionsAgree(t *testing.T) {
	ids := scriptpkg.KnownSubtitlePresetIDs()
	if len(ids) == 0 {
		t.Fatal("canonical subtitle registry is empty")
	}
	for _, id := range ids {
		if !scriptpkg.IsValidSubtitlePreset(id) {
			t.Errorf("%q is exposed by KnownSubtitlePresetIDs but rejected by IsValidSubtitlePreset", id)
			continue
		}
		generation, ok := scriptpkg.SubtitlePresetStyle(id)
		if !ok {
			t.Errorf("%q has no generation projection", id)
			continue
		}
		ass := scriptpkg.ASSFontPresetFor(id)
		if ass.FontName != generation.Font {
			t.Errorf("%q: ASS font %q != generation font %q", id, ass.FontName, generation.Font)
		}
		if ass.FontSize <= 0 || generation.FontSizePX <= 0 {
			t.Errorf("%q: non-positive size (ASS %d, generation %v)", id, ass.FontSize, generation.FontSizePX)
		}
	}
	for _, required := range []string{"oswald", "poppins", "montserrat"} {
		if !scriptpkg.IsValidSubtitlePreset(required) {
			t.Errorf("required canonical preset %q is missing", required)
		}
	}
}
