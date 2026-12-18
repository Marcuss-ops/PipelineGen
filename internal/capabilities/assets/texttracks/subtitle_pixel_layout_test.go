package texttracks

import (
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset/detail"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// parseASSRows returns the dialogue rows split into fields and the style line.
func parseASSRows(t *testing.T, content string) (fields [][]string, style string) {
	t.Helper()
	for _, line := range strings.Split(content, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "Style:") {
			style = line
		}
		if strings.HasPrefix(line, "Dialogue:") {
			rows := strings.SplitN(strings.TrimPrefix(line, "Dialogue:"), ",", 10)
			if len(rows) != 10 {
				t.Fatalf("malformed dialogue line %q", line)
			}
			fields = append(fields, rows)
		}
	}
	return fields, style
}

// TestPixelLayoutNeverExceedsTwoRealLines is the CR-05 acceptance fixture:
// for every supported display face, on horizontal AND vertical canvases, the
// compiled ASS carries only cue rows that measure inside the real safe box
// with at most two lines, no word dropped and no overlapping windows.
func TestPixelLayoutNeverExceedsTwoRealLines(t *testing.T) {
	faces := []string{"Montserrat", "Poppins", "Oswald", "Inter", "Impact", "Anton", "Bebas Neue", "Roboto"}
	const longText = "Questa è una frase molto lunga che prima diventava un muro di quattro righe sul video e ora deve essere divisa in blocchi leggibili"
	canvases := []SubtitleCanvas{{Width: 1920, Height: 1080}, {Width: 1080, Height: 1920}}
	for _, font := range faces {
		for _, canvas := range canvases {
			style := &scriptpkg.VideoVisualStyleSpec{Font: font, FontSizePX: 54, Color: "#FFFFFF", Position: "bottom_center"}
			cues := []detail.TimedCue{{StartMs: 0, EndMs: 6000, Text: longText}}
			content, err := CompileASSContentWithStyleAndCanvas(cues, "unknown-free-style", style, canvas)
			if err != nil {
				t.Fatalf("%s %dx%d: compile: %v", font, canvas.Width, canvas.Height, err)
			}
			if err := ValidateASSContent([]byte(content), 7000); err != nil {
				t.Fatalf("%s %dx%d: validate: %v", font, canvas.Width, canvas.Height, err)
			}
			if !strings.Contains(content, "PlayResX: "+strconv.Itoa(canvas.Width)) ||
				!strings.Contains(content, "PlayResY: "+strconv.Itoa(canvas.Height)) {
				t.Fatalf("%s %dx%d: ASS header does not declare the real canvas", font, canvas.Width, canvas.Height)
			}
			layout := SubtitleLayout{CanvasWidth: canvas.Width, CanvasHeight: canvas.Height, FontFamily: font, FontSizePX: 54, MaxLines: 2}
			rows, styleRow := parseASSRows(t, content)
			if len(rows) < 2 {
				t.Fatalf("%s %dx%d: long phrase produced %d cue(s), want split", font, canvas.Width, canvas.Height, len(rows))
			}
			if !strings.Contains(styleRow, ",2,10,10,") {
				t.Fatalf("%s: style is not bottom-centre aligned: %q", font, styleRow)
			}
			var words []string
			var prevEnd int64
			for _, row := range rows {
				body := row[9]
				if lines := strings.Count(body, `\N`) + 1; lines > 2 {
					t.Fatalf("%s %dx%d: cue renders %d lines: %q", font, canvas.Width, canvas.Height, lines, body)
				}
				for _, line := range strings.Split(body, `\N`) {
					w, ok := layout.MeasureLine(line)
					if !ok {
						t.Fatalf("%s: line %q unmeasurable", font, line)
					}
					if w > layout.BoxWidthPX() {
						t.Fatalf("%s %dx%d: line %q is %.1fpx, box is %.0fpx", font, canvas.Width, canvas.Height, line, w, layout.BoxWidthPX())
					}
					words = append(words, strings.Fields(line)...)
				}
				start := mustASSTime(t, row[1])
				end := mustASSTime(t, row[2])
				if start < prevEnd {
					t.Fatalf("%s: overlapping cues: next start %d < previous end %d", font, start, prevEnd)
				}
				prevEnd = end
			}
			if strings.Join(words, " ") != longText {
				t.Fatalf("%s %dx%d: words changed by layout:\n got %q\nwant %q", font, canvas.Width, canvas.Height, strings.Join(words, " "), longText)
			}
		}
	}
}

func TestPixelLayoutVerticalBoxSplitsMoreThanHorizontal(t *testing.T) {
	style := &scriptpkg.VideoVisualStyleSpec{Font: "Poppins", FontSizePX: 58, Color: "#FFFFFF", Position: "bottom_center"}
	cues := []detail.TimedCue{{StartMs: 0, EndMs: 5000, Text: "Questa frase lunga serve a dimostrare che il riquadro verticale è più stretto di quello orizzontale"}}
	horiz, err := CompileASSContentWithStyleAndCanvas(cues, "poppins", style, SubtitleCanvas{Width: 1920, Height: 1080})
	if err != nil {
		t.Fatal(err)
	}
	vert, err := CompileASSContentWithStyleAndCanvas(cues, "poppins", style, SubtitleCanvas{Width: 1080, Height: 1920})
	if err != nil {
		t.Fatal(err)
	}
	hRows, _ := parseASSRows(t, horiz)
	vRows, _ := parseASSRows(t, vert)
	if len(vRows) <= len(hRows) {
		t.Fatalf("vertical box produced %d cues, horizontal %d: the pixel box width was ignored", len(vRows), len(hRows))
	}
}

func TestPixelLayoutRejectsThreeLineDialogue(t *testing.T) {
	content := "[Script Info]\nScriptType: v4.00+\n\n[V4+ Styles]\nFormat: Name\nStyle: x\n\n[Events]\nFormat: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\nDialogue: 0,0:00:00.00,0:00:02.00,x,,0,0,0,,una riga\\Ndue righe\\Ntre righe\n"
	if err := ValidateASSContent([]byte(content), 5000); err == nil || !strings.Contains(err.Error(), "renders 3 lines") {
		t.Fatalf("3-line dialogue validation error = %v, want line-limit rejection", err)
	}
}

func TestPixelLayoutFailsClosedOnUnbreakableOverwideWord(t *testing.T) {
	style := &scriptpkg.VideoVisualStyleSpec{Font: "Anton", FontSizePX: 58, Color: "#FFFFFF", Position: "bottom_center"}
	word := strings.Repeat("W", 120)
	_, err := CompileASSContentWithStyleAndCanvas([]detail.TimedCue{{StartMs: 0, EndMs: 2000, Text: word}}, "anton", style, SubtitleCanvas{Width: 1080, Height: 1920})
	if err == nil || !strings.Contains(err.Error(), "without cutting a word") {
		t.Fatalf("unbreakable overwide word error = %v, want fail-closed rejection", err)
	}
}

func mustASSTime(t *testing.T, raw string) int64 {
	t.Helper()
	parts := strings.Split(strings.TrimSpace(raw), ":")
	if len(parts) != 3 {
		t.Fatalf("bad ASS timestamp %q", raw)
	}
	sec := strings.Split(parts[2], ".")
	if len(sec) != 2 {
		t.Fatalf("bad ASS timestamp %q", raw)
	}
	var h, m, s, cs int64
	for _, part := range []struct {
		dst *int64
		raw string
	}{{&h, parts[0]}, {&m, parts[1]}, {&s, sec[0]}, {&cs, sec[1]}} {
		for _, r := range part.raw {
			if r < '0' || r > '9' {
				t.Fatalf("bad ASS timestamp %q", raw)
			}
			*part.dst = *part.dst*10 + int64(r-'0')
		}
	}
	return ((h*60+m)*60+s)*1000 + cs*10
}

var _ = utf8.RuneCountInString
