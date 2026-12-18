// subtitle_layout.go owns the pixel-accurate caption line budget.
//
// The previous contract wrapped captions at a fixed 40-character count, then
// the ASS writer WIDENED that count until the text fit two lines. Forty
// characters of Poppins, Oswald or Bebas Neue do not occupy the same pixels,
// and widening the wrap is what produced four-line walls on screen. This file
// measures every candidate line with the real shipped font (fontface) inside
// the subtitle safe-area box, so a caption is accepted only when it really
// fits MaxShortFormLines lines.
package texttracks

import (
	"strings"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/fontface"
)

// SubtitleSideMarginPX mirrors RenderingGen's SubtitleSideMarginPX: the
// subtitle box is the canvas width minus this margin on both sides.
const SubtitleSideMarginPX = 120

// SubtitleLayout is the geometric + typographic budget of burned captions.
type SubtitleLayout struct {
	CanvasWidth  int
	CanvasHeight int
	SideMarginPX float64
	FontFamily   string
	FontSizePX   float64
	MaxLines     int
}

// DefaultSubtitleLayout is the canonical 1080p horizontal layout.
func DefaultSubtitleLayout() SubtitleLayout {
	return SubtitleLayout{
		CanvasWidth: 1920, CanvasHeight: 1080,
		SideMarginPX: SubtitleSideMarginPX,
		FontFamily:   "Montserrat", FontSizePX: 58,
		MaxLines: MaxShortFormLines,
	}
}

func (l SubtitleLayout) normalized() SubtitleLayout {
	d := DefaultSubtitleLayout()
	if l.CanvasWidth <= 0 {
		l.CanvasWidth = d.CanvasWidth
	}
	if l.CanvasHeight <= 0 {
		l.CanvasHeight = d.CanvasHeight
	}
	if l.SideMarginPX <= 0 {
		l.SideMarginPX = d.SideMarginPX
	}
	if strings.TrimSpace(l.FontFamily) == "" {
		l.FontFamily = d.FontFamily
	}
	if l.FontSizePX <= 0 {
		l.FontSizePX = d.FontSizePX
	}
	if l.MaxLines <= 0 || l.MaxLines > MaxShortFormLines {
		l.MaxLines = MaxShortFormLines
	}
	return l
}

// BoxWidthPX is the usable text width in pixels.
func (l SubtitleLayout) BoxWidthPX() float64 {
	l = l.normalized()
	w := float64(l.CanvasWidth) - 2*l.SideMarginPX
	if w < 1 {
		return 1
	}
	return w
}

// FontAssetID is the real font asset the renderer will burn for this layout.
func (l SubtitleLayout) FontAssetID() string {
	l = l.normalized()
	return string(scriptpkg.SubtitleFontAssetForStyle(&scriptpkg.VideoVisualStyleSpec{Font: l.FontFamily}))
}

// MeasureLine returns the real pixel width of one caption line.
func (l SubtitleLayout) MeasureLine(line string) (float64, bool) {
	l = l.normalized()
	return fontface.MeasureLine(l.FontAssetID(), l.FontSizePX, line)
}

// Wrap wraps text to the real pixel width of the box and reports whether the
// result exceeds MaxLines or contains an unbreakable over-wide word.
func (l SubtitleLayout) Wrap(text string) ([]string, bool) {
	l = l.normalized()
	return fontface.WrapToWidth(l.FontAssetID(), l.FontSizePX, l.BoxWidthPX(), text, l.MaxLines)
}

// Policy returns the ShortFormPolicy that carries this pixel layout.
func (l SubtitleLayout) Policy() ShortFormPolicy {
	p := DefaultShortFormPolicy()
	layout := l.normalized()
	p.Layout = &layout
	p.MaxLines = layout.MaxLines
	return p
}
