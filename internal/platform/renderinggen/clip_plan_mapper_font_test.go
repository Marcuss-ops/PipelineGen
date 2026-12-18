package renderinggen

import (
	"encoding/json"
	"strings"
	"testing"

	cliprender "github.com/Marcuss-ops/PipelineGen/internal/capabilities/cliprender"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/fontface"
)

// TestMapClipPlanToOverlayPlan_CarriesSubtitleFontRef pins the typography
// handoff: burn mode must send the resolved font ASSET (id + sha + url), not
// only its family name. Without it the worker rasterized the cues with the
// first .ttf it materialized, so a requested family was silently ignored.
// TestFontAssetIDResolvesFamilyAliases pins the family vocabulary clip
// subtitles can select. The mapper folds `_`, `-` and case so a payload can
// name the same face the overlay docs use (`inter_bold`, `oswald`, …).
func TestFontAssetIDResolvesFamilyAliases(t *testing.T) {
	cases := map[string]string{
		"oswald":                  FontOswald,
		"Oswald":                  FontOswald,
		"inter_bold":              FontInterBold,
		"inter-bold":              FontInterBold,
		"inter bold":              FontInterBold,
		"dejavu_sans":             FontDejaVuSans,
		"playfair_display_italic": FontPlayfairDisplayItalic,
		"bricolage_grotesque":     FontBricolageGrotesque,
		"abril_fatface":           FontAbrilFatface,
		"montserrat_bold":         FontMontserratBold,
		"poppins":                 FontPoppinsBold,
	}
	for family, want := range cases {
		got, err := fontAssetID(&scriptpkg.VideoVisualStyleSpec{Font: family})
		if err != nil {
			t.Fatalf("font %q: %v", family, err)
		}
		if got != want {
			t.Errorf("font %q resolves to %q, want %q", family, got, want)
		}
	}
}

// TestSubtitleFontVocabularyMatchesKernel pins the closed vocabulary the submit
// gate validates against to the table the renderer actually resolves. Either
// side can add or rename a family only together with the other.
func TestSubtitleFontVocabularyMatchesKernel(t *testing.T) {
	for _, family := range scriptpkg.BurnableSubtitleFontFamilies {
		if _, err := fontAssetID(&scriptpkg.VideoVisualStyleSpec{Font: family}); err != nil {
			t.Errorf("kernel burnable family %q does not resolve in the renderer: %v", family, err)
		}
	}
	for _, family := range fontface.Families() {
		if !scriptpkg.IsBurnableSubtitleFont(family) {
			t.Errorf("renderer family %q is missing from BurnableSubtitleFontFamilies", family)
		}
	}
}

// TestFontAssetIDRejectsUnknownFamily closes the silent fallback: a typo can no
// longer render Montserrat while the payload asked for another face.
func TestFontAssetIDRejectsUnknownFamily(t *testing.T) {
	_, err := fontAssetID(&scriptpkg.VideoVisualStyleSpec{Font: "Comic Sans"})
	if err == nil || !strings.Contains(err.Error(), "Comic Sans") {
		t.Fatalf("unknown family error = %v, want a named rejection", err)
	}
}

// TestFontAssetIDResolvesLegacyPresetFacesToRealFiles pins ticket #147: the
// four legacy presets no longer collapse onto Montserrat. Each family maps to
// its own shipped face file.
func TestFontAssetIDResolvesLegacyPresetFacesToRealFiles(t *testing.T) {
	want := map[string]string{
		"Impact":     FontImpact,
		"Anton":      FontAnton,
		"Bebas Neue": FontBebasNeue,
		"Roboto":     FontRobotoBold,
	}
	for family, wantID := range want {
		got, err := fontAssetID(&scriptpkg.VideoVisualStyleSpec{Font: family})
		if err != nil || got != wantID {
			t.Fatalf("legacy font %q resolves to %q (err=%v), want %q", family, got, err, wantID)
		}
		ref, err := ResolveFontAsset(got)
		if err != nil {
			t.Fatalf("resolve %s: %v", got, err)
		}
		if len(ref.Hash) != 64 || ref.LocalPath == "" {
			t.Fatalf("%s is not a certified real file: %+v", got, ref)
		}
	}
}

// TestMapClipPlanToOverlayPlanRejectsUnknownSubtitleFont pins the fail-closed
// boundary where the payload actually becomes a render plan.
func TestMapClipPlanToOverlayPlanRejectsUnknownSubtitleFont(t *testing.T) {
	plan := mapperPlan(t, &scriptpkg.VideoVisualStyleSpec{
		Font: "Comic Sans", Color: "#FFFFFF", FontSizePX: 58, Position: "bottom_center",
	})
	if _, err := MapClipPlanToOverlayPlan(plan); err == nil || !strings.Contains(err.Error(), "Comic Sans") {
		t.Fatalf("map error = %v, want a named unsupported-font rejection", err)
	}
}

// TestMapClipPlanToOverlayPlan_CarriesSubtitleBackground pins the caption
// plate handoff: a subtitle style background must reach the worker as the
// resolved black rounded plate, not be dropped by the style projection.
func TestMapClipPlanToOverlayPlan_CarriesSubtitleBackground(t *testing.T) {
	background := &scriptpkg.VideoTextBackgroundSpec{}
	background.ApplyDefaults()
	plan := mapperPlan(t, &scriptpkg.VideoVisualStyleSpec{
		Font: "Inter", Color: "#FFFFFF", FontSizePX: 58, Position: "bottom_center",
		Background: background,
	})
	raw, err := MapClipPlanToOverlayPlan(plan)
	if err != nil {
		t.Fatalf("map plan: %v", err)
	}
	var doc struct {
		Subtitles *struct {
			Style *struct {
				Background *struct {
					Color   string    `json:"color"`
					Opacity *float64  `json:"opacity"`
					Radius  float64   `json:"radius"`
					Padding []float64 `json:"padding"`
				} `json:"background"`
			} `json:"style"`
		} `json:"subtitles"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("decode overlay plan: %v", err)
	}
	if doc.Subtitles == nil || doc.Subtitles.Style == nil || doc.Subtitles.Style.Background == nil {
		t.Fatal("subtitle background must survive the overlay-plan mapping")
	}
	got := doc.Subtitles.Style.Background
	if got.Color != "#000000" || got.Opacity == nil || *got.Opacity != 0.65 || got.Radius != 12 ||
		len(got.Padding) != 2 || got.Padding[0] != 14 || got.Padding[1] != 8 {
		t.Fatalf("subtitle background = %+v, want the default classic plate", got)
	}
}

func TestMapClipPlanToOverlayPlan_CarriesSubtitleFontRef(t *testing.T) {
	plan := mapperPlan(t, &scriptpkg.VideoVisualStyleSpec{
		Font: "Inter", Color: "#FFFFFF", FontSizePX: 58, Position: "bottom_center",
	})
	raw, err := MapClipPlanToOverlayPlan(plan)
	if err != nil {
		t.Fatalf("map plan: %v", err)
	}
	var doc struct {
		Subtitles *struct {
			Mode    string           `json:"mode"`
			FontRef *overlayAssetRef `json:"font_ref"`
		} `json:"subtitles"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("decode overlay plan: %v", err)
	}
	if doc.Subtitles == nil || doc.Subtitles.FontRef == nil {
		t.Fatal("burn mode must carry the subtitle font_ref")
	}
	ref := doc.Subtitles.FontRef
	if ref.AssetID != FontInter || ref.SHA256 == "" || ref.URL == "" {
		t.Fatalf("font_ref = %+v, want the resolved Inter asset", ref)
	}

	// Sidecar subtitles never rasterize, so they must not force a font.
	sidecar := plan
	sidecar.Subtitles = &cliprender.PlanSubtitles{
		Mode:   cliprender.SubtitlesModeSidecar,
		Path:   plan.Subtitles.Path,
		SHA256: plan.Subtitles.SHA256,
	}
	sidecar.PlanSHA256 = ""
	if err := sidecar.Seal(); err != nil {
		t.Fatalf("seal sidecar plan: %v", err)
	}
	raw, err = MapClipPlanToOverlayPlan(sidecar)
	if err != nil {
		t.Fatalf("map sidecar plan: %v", err)
	}
	doc.Subtitles = nil
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("decode sidecar plan: %v", err)
	}
	if doc.Subtitles == nil || doc.Subtitles.FontRef != nil {
		t.Fatal("sidecar mode must not carry a burn font_ref")
	}
}
