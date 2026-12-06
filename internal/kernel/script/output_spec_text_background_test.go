package script

import "testing"

func TestVideoTextBackgroundDefaultsAreTheClassicCaptionPlate(t *testing.T) {
	background := &VideoTextBackgroundSpec{}
	background.ApplyDefaults()

	if background.Color != DefaultVideoTextBackgroundColor {
		t.Fatalf("color = %q, want %q", background.Color, DefaultVideoTextBackgroundColor)
	}
	if background.Opacity == nil || *background.Opacity != DefaultVideoTextBackgroundOpacity {
		t.Fatalf("opacity = %v, want %v", background.Opacity, DefaultVideoTextBackgroundOpacity)
	}
	if background.Radius == nil || *background.Radius != DefaultVideoTextBackgroundRadius {
		t.Fatalf("radius = %v, want %v", background.Radius, DefaultVideoTextBackgroundRadius)
	}
	if len(background.Padding) != 2 || background.Padding[0] != 14 || background.Padding[1] != 8 {
		t.Fatalf("padding = %v, want [14 8]", background.Padding)
	}
	if err := background.Validate(); err != nil {
		t.Fatalf("default plate must validate: %v", err)
	}
}

func TestVideoTextBackgroundRejectsMalformedPlates(t *testing.T) {
	opacity := 0.65
	radius := 12.0
	cases := []struct {
		name       string
		background *VideoTextBackgroundSpec
	}{
		{"bad color", &VideoTextBackgroundSpec{Color: "black", Opacity: &opacity, Radius: &radius}},
		{"opacity above one", &VideoTextBackgroundSpec{Color: "#000000", Opacity: floatPtr(1.2), Radius: &radius}},
		{"negative radius", &VideoTextBackgroundSpec{Color: "#000000", Opacity: &opacity, Radius: floatPtr(-1)}},
		{"three paddings", &VideoTextBackgroundSpec{Color: "#000000", Opacity: &opacity, Radius: &radius, Padding: []float64{1, 2, 3}}},
		{"negative padding", &VideoTextBackgroundSpec{Color: "#000000", Opacity: &opacity, Radius: &radius, Padding: []float64{-1, 2}}},
	}
	for _, tc := range cases {
		if err := tc.background.Validate(); err == nil {
			t.Fatalf("%s: Validate() accepted a malformed plate", tc.name)
		}
	}
}

func TestVideoRenderNormalizeDefaultsBothTextPlates(t *testing.T) {
	spec := VideoRenderSpec{
		Subtitles: &VideoSubtitlesSpec{
			Enabled: true,
			Style:   &VideoVisualStyleSpec{Background: &VideoTextBackgroundSpec{}},
		},
		Watermark: &VideoWatermarkSpec{
			Enabled: true,
			Text:    "Velox",
			Style:   &VideoVisualStyleSpec{Background: &VideoTextBackgroundSpec{}},
		},
	}
	spec.Normalize()

	for name, background := range map[string]*VideoTextBackgroundSpec{
		"subtitles": spec.Subtitles.Style.Background,
		"watermark": spec.Watermark.Style.Background,
	} {
		if background == nil || background.Color != "#000000" || background.Opacity == nil ||
			*background.Opacity != 0.65 || background.Radius == nil || *background.Radius != 12 {
			t.Fatalf("%s plate not normalized: %+v", name, background)
		}
	}
}

func floatPtr(value float64) *float64 { return &value }
