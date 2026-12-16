package cliprender

import (
	"encoding/json"
	"strings"
	"testing"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func TestStyleCatalogLoadsTheShippedPresets(t *testing.T) {
	catalog, err := LoadStyleCatalog()
	if err != nil {
		t.Fatalf("LoadStyleCatalog: %v", err)
	}
	want := []string{
		"albano-black-box", "albano-blue-box", "albano-red-box", "albano-white-box", "albano-yellow-box",
		"clean-blur", "dark-card", "editorial", "full-frame",
		"fx-anamorphic", "fx-black-white", "fx-bloom", "fx-blur", "fx-bulge", "fx-chromatic", "fx-crt",
		"fx-datamosh", "fx-distort", "fx-dream", "fx-film-look", "fx-fisheye", "fx-glitch",
		"fx-glow", "fx-grain", "fx-halftone", "fx-mosaic", "fx-noise", "fx-radial-blur",
		"fx-retro-tv", "fx-ripple", "fx-scanlines", "fx-sharpen", "fx-twirl", "fx-vhs", "fx-vignette",
		"grid-dots", "grid-lines",
		"light-leak-anamorphic", "light-leak-film", "light-leak-warm",
		"minimal", "retro-grain", "white-card",
	}
	got := catalog.IDs()
	if len(got) != len(want) {
		t.Fatalf("catalog ids = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("catalog ids = %v, want %v", got, want)
		}
	}
	for _, style := range catalog.List() {
		if style.Version != 1 {
			t.Errorf("%s: version = %d, want 1", style.ID, style.Version)
		}
		if len(style.Digest) != 64 || strings.Trim(style.Digest, "0123456789abcdef") != "" {
			t.Errorf("%s: digest %q is not a SHA-256 hex string", style.ID, style.Digest)
		}
	}
	if _, err := catalog.Resolve("clean-blur", 2); err == nil {
		t.Fatal("unknown style version must fail closed")
	}
	if _, err := catalog.Resolve("not-a-style", 0); err == nil {
		t.Fatal("unknown style id must fail closed")
	}
}

// TestStyleCatalogPresetsAreVisible pins the other half of the perceptibility
// gate: a certified preset must never warn. A warning on a shipped look means
// its floor in kernel/script is wrong, not that the look is bad
// (ticket effects-subs-plate-20261213/02).
func TestStyleCatalogPresetsAreVisible(t *testing.T) {
	catalog, err := LoadStyleCatalog()
	if err != nil {
		t.Fatalf("LoadStyleCatalog: %v", err)
	}
	for _, style := range catalog.List() {
		for _, effect := range style.Output.Effects {
			if warnings := scriptpkg.EffectPerceptibilityWarnings(effect); len(warnings) > 0 {
				t.Errorf("%s: effect %+v warns: %v", style.ID, effect, warnings)
			}
		}
		if warnings := scriptpkg.GridPerceptibilityWarnings(style.Output.Grid); len(warnings) > 0 {
			t.Errorf("%s: grid warns: %v", style.ID, warnings)
		}
	}
}

func TestResolveRequestStyleExpandsAndHonoursExplicitOverrides(t *testing.T) {
	catalog, err := LoadStyleCatalog()
	if err != nil {
		t.Fatalf("LoadStyleCatalog: %v", err)
	}
	req := &RenderRequest{
		SourceAssetID: "clip:albano",
		StyleID:       "clean-blur",
		// A Go literal has no presence map; a non-zero value counts as explicit.
		Output: &OutputSpec{ForegroundScalePercent: 90},
	}
	resolved, err := ResolveRequestStyle(req, catalog)
	if err != nil {
		t.Fatalf("ResolveRequestStyle: %v", err)
	}
	req = resolved
	if req.Style == nil || req.Style.ID != "clean-blur" || req.Style.Version != 1 || req.Style.Digest == "" {
		t.Fatalf("style provenance = %+v", req.Style)
	}
	if req.Output.ForegroundScalePercent != 90 {
		t.Errorf("explicit foreground_scale_percent = %d, want 90 (override must win)", req.Output.ForegroundScalePercent)
	}
	if req.Background == nil || req.Background.Mode != BackgroundModeBlurSource || req.Background.BlurPX != 28 || req.Background.Zoom != 1.06 {
		t.Fatalf("preset background = %+v", req.Background)
	}
	if req.Output.SourceFrame == nil || req.Output.SourceFrame.ClipRadiusPX != 30 {
		t.Fatalf("preset source_frame = %+v", req.Output.SourceFrame)
	}
	if req.Output.Grid == nil || req.Output.Grid.SpacingPX != 96 {
		t.Fatalf("preset grid = %+v", req.Output.Grid)
	}
	if !req.Subtitles.Enabled || req.Subtitles.StyleID != "poppins" {
		t.Fatalf("preset subtitles = %+v", req.Subtitles)
	}
	if req.Subtitles.Style == nil || req.Subtitles.Style.Font != "Poppins" || req.Subtitles.Style.FontSizePX != 54 {
		t.Fatalf("preset subtitle style = %+v", req.Subtitles.Style)
	}
	req.Normalize()
	if err := req.Validate(); err != nil {
		t.Fatalf("expanded request did not validate: %v", err)
	}
}

func TestResolveRequestStylePresenceDisablesPresetParts(t *testing.T) {
	catalog, err := LoadStyleCatalog()
	if err != nil {
		t.Fatalf("LoadStyleCatalog: %v", err)
	}
	raw := []byte(`{
		"source_asset_id": "clip:albano",
		"style_id": "clean-blur",
		"output": {"foreground_scale_percent": 0, "grid": null},
		"subtitles": {"enabled": false}
	}`)
	var req RenderRequest
	decoder := json.NewDecoder(strings.NewReader(string(raw)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&req); err != nil {
		t.Fatalf("decode: %v", err)
	}
	resolved, err := ResolveRequestStyle(&req, catalog)
	if err != nil {
		t.Fatalf("ResolveRequestStyle: %v", err)
	}
	req = *resolved
	if req.Output.Grid != nil {
		t.Errorf("explicit grid:null must remove the preset grid, got %+v", req.Output.Grid)
	}
	if req.Output.ForegroundScalePercent != 0 {
		t.Errorf("explicit foreground_scale_percent 0 must survive resolution, got %d", req.Output.ForegroundScalePercent)
	}
	if req.Subtitles.Enabled {
		t.Error("explicit subtitles.enabled=false must win over the preset")
	}
	if req.Background == nil || req.Background.Mode != BackgroundModeBlurSource {
		t.Errorf("unrelated preset fields must still apply, background = %+v", req.Background)
	}
}

func TestResolveRequestStyleRejectsUnknownStyle(t *testing.T) {
	catalog, err := LoadStyleCatalog()
	if err != nil {
		t.Fatalf("LoadStyleCatalog: %v", err)
	}
	req := &RenderRequest{SourceAssetID: "clip:x", StyleID: "does-not-exist"}
	if _, err := ResolveRequestStyle(req, catalog); err == nil {
		t.Fatal("unknown style_id must fail before the render")
	}
}

func TestRebaseCuesClipsAndShiftsTheTrimWindow(t *testing.T) {
	cues := []Cue{
		{StartMs: 11000, EndMs: 14000, Text: "a"},
		{StartMs: 15000, EndMs: 18000, Text: "b"},
		{StartMs: 21000, EndMs: 24000, Text: "c"},
		{StartMs: 25000, EndMs: 27000, Text: "d"},
	}
	got := rebaseCues(cues, &TrimSpec{StartMS: 12500, EndMS: 22500})
	if len(got) != 3 {
		t.Fatalf("rebased cues = %+v, want 3", got)
	}
	want := []struct{ start, end int64 }{{0, 1500}, {2500, 5500}, {8500, 10000}}
	for i, window := range want {
		if got[i].StartMs != window.start || got[i].EndMs != window.end {
			t.Errorf("cue %d = [%d,%d), want [%d,%d)", i, got[i].StartMs, got[i].EndMs, window.start, window.end)
		}
	}
}
