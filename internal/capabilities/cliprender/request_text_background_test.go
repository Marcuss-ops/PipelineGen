package cliprender

import (
	"strings"
	"testing"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func TestValidateSubtitlesStyleBackgroundRejectsMalformed(t *testing.T) {
	opacity := 0.65
	radius := 12.0
	cases := []struct {
		name       string
		background *scriptpkg.VideoTextBackgroundSpec
	}{
		{"bad color", &scriptpkg.VideoTextBackgroundSpec{Color: "black", Opacity: &opacity, Radius: &radius}},
		{"opacity above one", &scriptpkg.VideoTextBackgroundSpec{Color: "#000000", Opacity: floatPtr(1.5), Radius: &radius}},
		{"radius above ceiling", &scriptpkg.VideoTextBackgroundSpec{Color: "#000000", Opacity: &opacity, Radius: floatPtr(513)}},
		{"padding above ceiling", &scriptpkg.VideoTextBackgroundSpec{Color: "#000000", Opacity: &opacity, Radius: &radius, Padding: []float64{513, 8}}},
	}
	for _, tc := range cases {
		style := &scriptpkg.VideoVisualStyleSpec{Background: tc.background}
		err := validateTextBackground(style, "subtitles.style.background")
		if err == nil || !strings.Contains(err.Error(), "subtitles.style.background") {
			t.Fatalf("%s: error = %v, want a path-scoped validation error", tc.name, err)
		}
	}
}

func TestNormalizeDefaultsSubtitleBackground(t *testing.T) {
	request := &RenderRequest{
		Subtitles: &SubtitlesSpec{
			Enabled: true,
			Style:   &scriptpkg.VideoVisualStyleSpec{Background: &scriptpkg.VideoTextBackgroundSpec{}},
		},
	}
	request.Normalize()

	background := request.Subtitles.Style.Background
	// The classic plate defaults are [14,8]. The renderer scales the visible
	// side margin with the measured line, so the request keeps the declared
	// padding verbatim.
	if background == nil || background.Color != "#000000" || background.Opacity == nil ||
		*background.Opacity != 0.65 || background.Radius == nil || *background.Radius != 12 ||
		len(background.Padding) != 2 || background.Padding[0] != 14 || background.Padding[1] != 8 {
		t.Fatalf("normalized subtitle background = %+v", background)
	}
	if err := validateTextBackground(request.Subtitles.Style, "subtitles.style.background"); err != nil {
		t.Fatalf("normalized background must validate: %v", err)
	}
}

func floatPtr(value float64) *float64 { return &value }
