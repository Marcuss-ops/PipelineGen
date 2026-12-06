package script

// output_spec_text_background.go owns the optional rounded plate behind a
// video text layer (clip subtitles / watermark). PipelineGen transports the
// caller's intent; RenderingGen lowers it to a native shape layer behind the
// glyphs. The defaults describe the classic CapCut caption plate: black, 65%
// opaque, 12 px corners and a 14x8 px padding.

import (
	"fmt"
	"math"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/color"
)

const (
	// DefaultVideoTextBackgroundColor is the plate colour when the caller only
	// opts into the box.
	DefaultVideoTextBackgroundColor = "#000000"
	// DefaultVideoTextBackgroundOpacity keeps the source readable through the
	// plate while preserving caption contrast.
	DefaultVideoTextBackgroundOpacity = 0.65
	// DefaultVideoTextBackgroundRadius is the classic rounded-corner radius.
	DefaultVideoTextBackgroundRadius = 12.0
)

// DefaultVideoTextBackgroundPadding is the default [x,y] padding around the
// glyph run. It is a function, not a shared slice, so callers cannot mutate
// the package default.
func DefaultVideoTextBackgroundPadding() []float64 {
	return []float64{14, 8}
}

// VideoTextBackgroundSpec is the optional plate behind a text layer. A nil
// block keeps the layer plate-free; a present block defaults every omitted
// field to the classic caption plate.
//
// JSON shape:
//
//	"background": {"color": "#000000", "opacity": 0.65,
//	               "radius": 12, "padding": [14, 8]}
type VideoTextBackgroundSpec struct {
	// Color is the plate fill as #RRGGBB. Empty defaults to black.
	Color string `json:"color,omitempty"`
	// Opacity is the plate alpha in [0,1]. Nil defaults to 0.65.
	Opacity *float64 `json:"opacity,omitempty"`
	// Radius is the corner radius in output pixels. Nil defaults to 12;
	// an explicit 0 keeps square corners.
	Radius *float64 `json:"radius,omitempty"`
	// Padding is at most [x,y] in output pixels. Empty defaults to [14,8].
	Padding []float64 `json:"padding,omitempty"`
}

// ApplyDefaults fills every omitted field with the classic caption plate. It
// is idempotent and called at the request boundary, so the fingerprint and the
// sealed plan carry the same resolved values.
func (b *VideoTextBackgroundSpec) ApplyDefaults() {
	if b == nil {
		return
	}
	if strings.TrimSpace(b.Color) == "" {
		b.Color = DefaultVideoTextBackgroundColor
	}
	if b.Opacity == nil {
		opacity := DefaultVideoTextBackgroundOpacity
		b.Opacity = &opacity
	}
	if b.Radius == nil {
		radius := DefaultVideoTextBackgroundRadius
		b.Radius = &radius
	}
	if len(b.Padding) == 0 {
		b.Padding = DefaultVideoTextBackgroundPadding()
	}
}

// Validate is the fail-closed contract gate for a text plate. It runs at the
// request boundary so a malformed plate is a rejected render, never a silently
// missing box.
func (b *VideoTextBackgroundSpec) Validate() error {
	if b == nil {
		return nil
	}
	if !color.IsHexRGB(b.Color) {
		return fmt.Errorf("color %q must be #RRGGBB", b.Color)
	}
	if b.Opacity == nil || math.IsNaN(*b.Opacity) || *b.Opacity < 0 || *b.Opacity > 1 {
		return fmt.Errorf("opacity must be within [0,1]")
	}
	if b.Radius == nil || math.IsNaN(*b.Radius) || *b.Radius < 0 || *b.Radius > 512 {
		return fmt.Errorf("radius must be within [0,512] pixels")
	}
	if len(b.Padding) > 2 {
		return fmt.Errorf("padding must be [x] or [x,y]")
	}
	for _, value := range b.Padding {
		if math.IsNaN(value) || value < 0 || value > 512 {
			return fmt.Errorf("padding values must be within [0,512] pixels")
		}
	}
	return nil
}
