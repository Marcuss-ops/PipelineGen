package texttracks

import (
	"bufio"
	"bytes"
	"fmt"
	"html"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset/detail"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/delivery"
)

// assWrapChars is the single owner of the ASS line width. The short-form
// caption normalizer budgets captions against the same width so a normalized
// cue can never re-wrap into more lines than the policy allows.
const assWrapChars = 40

type SubtitleMaterializerInput struct {
	AssetID string
	// DriveFilename is the source clip filename when known. Keeping the
	// basename in the sidecar name makes the association obvious in Drive;
	// AssetID remains the deterministic fallback for legacy callers.
	DriveFilename   string
	LanguageCode    string
	TextTrackID     int64
	ClipDurationMs  int64
	TimedCues       []detail.TimedCue
	SubtitleStyleID string
	ClipContentHash string
	DriveFolderID   string
	// DriveSubpath is the child path appended under DriveFolderID. nil keeps
	// the canonical "Ass Sub" child; an empty (non-nil) slice publishes the
	// artifact directly into DriveFolderID, which is how a subtitle artifact
	// is co-located with the transcript sidecar in the same per-video folder.
	DriveSubpath []string
}

type SubtitleMaterializerOutput struct {
	LocalPath       string
	ContentSHA256   string
	CuesHash        string
	TextHash        string
	CoveredDuration int64
	ValidationError string
	CueCount        int
	LastCueEndMs    int64
}

type SubtitleArtifactMaterializer struct {
	repo      detail.SubtitleArtifactRepository
	root      string
	publisher delivery.Publisher
}

func NewSubtitleArtifactMaterializer(repo detail.SubtitleArtifactRepository, rootPath string, publisher delivery.Publisher) *SubtitleArtifactMaterializer {
	if rootPath == "" {
		rootPath = "data/media/subtitles"
	}
	return &SubtitleArtifactMaterializer{
		repo:      repo,
		root:      rootPath,
		publisher: publisher,
	}
}

// FontPreset is the burned-subtitle projection. Its single owner is
// kernel/script/subtitle_presets.go: this package no longer keeps a second
// table that could disagree with the generation-time style (ticket
// cliprender-styles-20261211/02).
type FontPreset = scriptpkg.ASSFontPreset

// ResolveFontPreset maps a style ID or preset alias to burned typography.
// Resolution is EXACT at kernel level; the long-form lane keeps the
// documented Montserrat default for historical free-form IDs, while the
// clip.render boundary rejects an unknown style_id before it gets here.
func ResolveFontPreset(styleID string) FontPreset {
	return scriptpkg.ASSFontPresetFor(styleID)
}

// CompileASSContent is the canonical, deterministic ASS content generator
// shared by the durable materializer and clip.render's subtitle compiler.
// Identical cues + style ALWAYS produce identical bytes; it generates no
// absolute paths. Fail-closed: empty cues are a typed error, never an
// empty/placeholder ASS (speech recognition is never regenerated just to
// build subtitles).
//
// It is the PRESET-ONLY adapter: callers that carry a resolved
// VideoVisualStyleSpec use CompileASSContentWithStyle so the sidecar and the
// burned plan describe the same typography (color, size, outline, shadow).
func CompileASSContent(cues []detail.TimedCue, styleID string) (string, error) {
	return CompileASSContentWithStyle(cues, styleID, nil)
}

// CompileASSContentWithStyle compiles the ASS document from the canonical
// cues AND the resolved visual style. The explicit style wins over the preset
// for every property ASS can represent natively (font, size, fill color,
// outline color/width, shadow, alignment); properties ASS cannot represent
// (rounded plate, blur, renderer animations) stay burn-only and are
// documented in docs/operations/subtitles.md instead of being silently
// dropped.
func CompileASSContentWithStyle(cues []detail.TimedCue, styleID string, style *scriptpkg.VideoVisualStyleSpec) (string, error) {
	return CompileASSContentWithStyleAndCanvas(cues, styleID, style, DefaultSubtitleCanvas())
}

// CompileASSContentWithStyleAndCanvas is the single compiler: it budgets lines
// against the REAL font pixels inside the canvas safe-area box, splits any
// overflowing cue into consecutive cues (never dropping or cutting words), and
// rejects text that still cannot fit.
func CompileASSContentWithStyleAndCanvas(cues []detail.TimedCue, styleID string, style *scriptpkg.VideoVisualStyleSpec, canvas SubtitleCanvas) (string, error) {
	if len(cues) == 0 {
		return "", fmt.Errorf("ass_materializer: timed_cues is empty")
	}
	if styleID == "" {
		styleID = "vidrush-default"
	}
	layout := resolveSubtitleLayout(styleID, style, canvas)
	policy := layout.Policy()
	expanded := make([]detail.TimedCue, 0, len(cues))
	for _, c := range cues {
		if strings.TrimSpace(c.Text) == "" {
			continue
		}
		pieces := splitCue(c, policy)
		if len(pieces) == 0 {
			pieces = []detail.TimedCue{c}
		}
		expanded = append(expanded, pieces...)
	}
	var sb strings.Builder
	writeASSHeaderBlock(&sb, canvas)
	writeASSStyleBlockWithStyle(&sb, styleID, style)
	sb.WriteString("[Events]\n")
	sb.WriteString("Format: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\n")

	// Reserve enough centiseconds for one delivery frame after splitting.
	// Walk backwards first so a clipped tail borrows available space on
	// its left, rather than escaping the requested source window.
	minMS := int64((100*media.CanonicalFPSDen+media.CanonicalFPSNum-1)/media.CanonicalFPSNum) * 10
	for i := len(expanded) - 1; i >= 0; i-- {
		start, end := normalizeASSWindow(expanded[i].StartMs, expanded[i].EndMs)
		if i+1 < len(expanded) {
			end = min(end, expanded[i+1].StartMs)
		}
		expanded[i].StartMs = max(int64(0), min(start, end-minMS))
		expanded[i].EndMs = end
	}
	var lastEndMs int64
	for _, c := range expanded {
		startMs, endMs := normalizeASSWindow(c.StartMs, c.EndMs)
		// Source tracks can contain overlapping cue windows. ASS validation is
		// intentionally strict, so serialize the windows at centisecond
		// precision while preserving their deterministic order.
		if startMs < lastEndMs {
			startMs = lastEndMs
		}
		endMs = max(endMs, startMs+minMS)
		startStr := formatASSTime(startMs)
		endStr := formatASSTime(endMs)
		// Clean dialogue text from line breaks/returns to keep ASS format valid
		text := strings.ReplaceAll(c.Text, "\n", " ")
		text = strings.ReplaceAll(text, "\r", "")
		// Transcript sidecars store HTML entities (for example `&gt;` for a
		// speaker marker). ASS is plain text, so decode them before writing.
		text = html.UnescapeString(text)
		lines, overflow := layout.Wrap(text)
		if overflow || len(lines) == 0 || len(lines) > MaxShortFormLines {
			return "", fmt.Errorf("ass_materializer: cue %q cannot fit %d lines inside %.0fpx at %s %.0fpx without cutting a word",
				text, MaxShortFormLines, layout.BoxWidthPX(), layout.FontFamily, layout.FontSizePX)
		}
		rendered := strings.Join(lines, `\N`)
		fmt.Fprintf(&sb, "Dialogue: 0,%s,%s,%s,,0,0,0,,%s\n", startStr, endStr, styleID, rendered)
		lastEndMs = endMs
	}

	return sb.String(), nil
}

// resolveSubtitleLayout projects the resolved style onto the pixel budget.
func resolveSubtitleLayout(styleID string, style *scriptpkg.VideoVisualStyleSpec, canvas SubtitleCanvas) SubtitleLayout {
	preset := ResolveFontPreset(styleID)
	layout := DefaultSubtitleLayout()
	layout.CanvasWidth = canvas.Width
	layout.CanvasHeight = canvas.Height
	layout.FontFamily = preset.FontName
	layout.FontSizePX = float64(preset.FontSize)
	if style != nil {
		if family := strings.TrimSpace(style.Font); family != "" {
			layout.FontFamily = family
		}
		size := style.FontSizePX
		if size <= 0 {
			size = style.Size
		}
		if size > 0 {
			layout.FontSizePX = size
		}
	}
	return layout.normalized()
}

// writeASSHeaderBlock writes the canonical [Script Info] section. One owner:
// CompileASSContent and RepairASSContent both use it, so a repaired artifact
// declares exactly the same playback resolution and script type as a generated
// one.
func writeASSHeaderBlock(sb *strings.Builder, canvas SubtitleCanvas) {
	if canvas.Width <= 0 || canvas.Height <= 0 {
		canvas = DefaultSubtitleCanvas()
	}
	sb.WriteString("[Script Info]\n")
	sb.WriteString("Title: PipelineGen Auto Subtitles\n")
	sb.WriteString("ScriptType: v4.00+\n")
	sb.WriteString("WrapStyle: 0\n")
	fmt.Fprintf(sb, "PlayResX: %d\n", canvas.Width)
	fmt.Fprintf(sb, "PlayResY: %d\n\n", canvas.Height)
}

// writeASSStyleBlock writes the canonical [V4+ Styles] section for one style
// id. OutlineColour is black and Outline is the preset's positive width, so a
// repaired subtitle keeps the requested black-outline styling instead of
// silently losing it.
func writeASSStyleBlock(sb *strings.Builder, styleID string) {
	writeASSStyleBlockWithStyle(sb, styleID, nil)
}

// writeASSStyleBlockWithStyle is the single style-block writer. The preset is
// the base; the resolved style overrides what ASS can express. An explicit
// stroke declaration owns OutlineColour/Outline (ASS has one outline), and an
// explicit shadow without stroke keeps the preset outline but adopts the
// shadow offset.
func writeASSStyleBlockWithStyle(sb *strings.Builder, styleID string, style *scriptpkg.VideoVisualStyleSpec) {
	if styleID == "" {
		styleID = "vidrush-default"
	}
	preset := ResolveFontPreset(styleID)

	fontName := preset.FontName
	fontSize := preset.FontSize
	bold := preset.Bold
	outline := preset.Outline
	shadow := preset.Shadow
	marginV := preset.MarginV
	primary := "&H00FFFFFF"
	outlineColor := "&H00000000"
	position := ""

	shadowAlpha := assShadowAlphaOctet(scriptpkg.SubtitleDefaultShadowOpacity)
	shadowColorHex := scriptpkg.SubtitleDefaultShadowColor
	if style != nil {
		if family := strings.TrimSpace(style.Font); family != "" {
			fontName = family
		}
		size := style.FontSizePX
		if size <= 0 {
			size = style.Size
		}
		if size > 0 {
			fontSize = int(size + 0.5)
		}
		if style.Color != "" {
			if converted, ok := assColor(style.Color); ok {
				primary = converted
			}
		}
		if style.Stroke != nil {
			if converted, ok := assColor(style.Stroke.Color); ok {
				outlineColor = converted
			}
			// An explicit stroke width is honoured verbatim, including 0
			// (no contour). It is never replaced by the preset outline.
			if style.Stroke.Width >= 0 {
				outline = style.Stroke.Width
			}
		} else if style.Shadow != nil {
			if converted, ok := assColor(style.Shadow.Color); ok {
				outlineColor = converted
			}
		}
		if style.Shadow != nil {
			// Same for the shadow offset: an explicit 0 has no drop shadow.
			if style.Shadow.OffsetY >= 0 {
				shadow = int(style.Shadow.OffsetY + 0.5)
			}
			if style.Shadow.Color != "" {
				shadowColorHex = style.Shadow.Color
			}
			if style.Shadow.Opacity >= 0 {
				shadowAlpha = assShadowAlphaOctet(style.Shadow.Opacity)
			}
		}
		if style.Position != "" {
			position = style.Position
		}
	}
	backColour := "&H00000000"
	if converted, ok := assColor(shadowColorHex); ok {
		// ASS colour is &HAABBGGRR: the alpha octet is transparency (FF =
		// fully transparent), so opacity 0.60 maps to alpha 0x66.
		backColour = "&H" + shadowAlpha + converted[len("&H00"):]
	}

	sb.WriteString("[V4+ Styles]\n")
	sb.WriteString("Format: Name, Fontname, Fontsize, PrimaryColour, SecondaryColour, OutlineColour, BackColour, Bold, Italic, Underline, StrikeOut, ScaleX, ScaleY, Spacing, Angle, BorderStyle, Outline, Shadow, Alignment, MarginL, MarginR, MarginV, Encoding\n")
	alignment := 2 // bottom-center: the existing default for short-form clips.
	// Centring is an alignment axis, not a typography change. It is selected by
	// the resolved style position, or by the historical style-id spelling
	// (…-center), so old payloads keep their centred captions.
	if strings.Contains(strings.ToLower(strings.TrimSpace(position)), "middle") {
		alignment = 5
	} else if strings.Contains(strings.ToLower(strings.TrimSpace(styleID)), "center") {
		alignment = 5
	}
	fmt.Fprintf(sb, "Style: %s,%s,%d,%s,&H000000FF,%s,%s,%d,0,0,0,100,100,0,0,1,%.1f,%d,%d,10,10,%d,1\n\n",
		styleID, fontName, fontSize, primary, outlineColor, backColour, bold, outline, shadow, alignment, marginV)
}

// assShadowAlphaOctet converts a shadow opacity (0..1) into ASS's alpha
// octet (00 = opaque, FF = transparent).
func assShadowAlphaOctet(opacity float64) string {
	if opacity < 0 {
		opacity = 0
	}
	if opacity > 1 {
		opacity = 1
	}
	alpha := int((1-opacity)*255 + 0.5)
	return fmt.Sprintf("%02X", alpha)
}

// assColor converts a #RRGGBB color into ASS's &HAABBGGRR spelling. Invalid
// input reports ok=false so the caller keeps the preset color instead of
// emitting an unparseable style line.
func assColor(hex string) (string, bool) {
	trimmed := strings.TrimSpace(hex)
	if len(trimmed) == 7 && trimmed[0] == '#' {
		trimmed = trimmed[1:]
	}
	if len(trimmed) != 6 {
		return "", false
	}
	r, err1 := strconv.ParseUint(trimmed[0:2], 16, 8)
	g, err2 := strconv.ParseUint(trimmed[2:4], 16, 8)
	b, err3 := strconv.ParseUint(trimmed[4:6], 16, 8)
	if err1 != nil || err2 != nil || err3 != nil {
		return "", false
	}
	return fmt.Sprintf("&H00%02X%02X%02X", b, g, r), true
}

func wrapASSText(text string, maxRunes int) string {
	if maxRunes <= 0 || utf8.RuneCountInString(text) <= maxRunes {
		return text
	}
	words := strings.Fields(text)
	if len(words) == 0 {
		return text
	}
	var lines []string
	line := ""
	for _, word := range words {
		if utf8.RuneCountInString(word) > maxRunes {
			if line != "" {
				lines = append(lines, line)
			}
			runes := []rune(word)
			for len(runes) > maxRunes {
				lines = append(lines, string(runes[:maxRunes]))
				runes = runes[maxRunes:]
			}
			line = string(runes)
			continue
		}
		candidate := word
		if line != "" {
			candidate = line + " " + word
		}
		if utf8.RuneCountInString(candidate) > maxRunes {
			lines = append(lines, line)
			line = word
		} else {
			line = candidate
		}
	}
	if line != "" {
		lines = append(lines, line)
	}
	return strings.Join(lines, `\N`)
}

// normalizeASSWindow accounts for ASS's centisecond timestamp precision.
// Very short source cues can otherwise round to the same timestamp and
// produce an invalid Dialogue line. The one-centisecond minimum keeps the
// artifact valid while preserving the cue's deterministic ordering.
func normalizeASSWindow(startMs, endMs int64) (int64, int64) {
	if startMs < 0 {
		startMs = 0
	}
	if endMs < startMs {
		endMs = startMs
	}
	startMs = (startMs / 10) * 10
	endMs = (endMs / 10) * 10
	if endMs <= startMs {
		endMs = startMs + 10
	}
	return startMs, endMs
}

func formatASSTime(ms int64) string {
	if ms < 0 {
		ms = 0
	}
	h := ms / 3600000
	m := (ms % 3600000) / 60000
	s := (ms % 60000) / 1000
	c := (ms % 1000) / 10
	return fmt.Sprintf("%d:%02d:%02d.%02d", h, m, s, c)
}

// ValidateASSFile is the canonical ASS structural validator (single owner).
// clip.render's subtitle compiler validates its scratch artifact through
// this before sealing the plan — the plan never references an invalid ASS.
func ValidateASSFile(path string, clipDurationMs int64) error {
	content, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := ValidateASSContent(content, clipDurationMs); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

// ValidateASSContent is the in-memory form of the canonical ASS validator.
// Callers that generate content validate the bytes BEFORE writing them, so a
// malformed artifact is reported against the actual section/dialogue problem
// instead of failing later with a truncated-file symptom.
//
// Section headers are matched case-insensitively and a leading UTF-8 BOM is
// ignored: both are valid ASS spellings written by other tools, and treating
// them as "missing [Script Info]" produced a false asset-level failure on
// clips whose ASS was otherwise well-formed. [V4 Styles] is accepted as the
// legitimate ASS v4 spelling of [V4+ Styles].
func ValidateASSContent(content []byte, clipDurationMs int64) error {
	report, err := scanASS(content)
	if err != nil {
		return err
	}
	if !report.hasScriptInfo {
		return fmt.Errorf("missing [Script Info] section (%s; first non-empty line: %q)", report.describeSections(), report.firstLine)
	}
	if !report.hasStyles {
		return fmt.Errorf("missing [V4+ Styles] section (%s; first non-empty line: %q)", report.describeSections(), report.firstLine)
	}
	if !report.hasEvents {
		return fmt.Errorf("missing [Events] section (%s; first non-empty line: %q)", report.describeSections(), report.firstLine)
	}
	if !report.hasDialogue {
		return fmt.Errorf("missing Dialogue lines (%s)", report.describeSections())
	}
	if clipDurationMs > 0 && report.lastEndMs > clipDurationMs+250 {
		return fmt.Errorf("last cue end (%d ms) exceeds clip duration (%d ms + 250ms tolerance)", report.lastEndMs, clipDurationMs)
	}
	return nil
}

type assSectionReport struct {
	hasScriptInfo bool
	hasStyles     bool
	hasEvents     bool
	hasDialogue   bool
	firstLine     string
	lastEndMs     int64
	sections      []string
}

func (r assSectionReport) describeSections() string {
	if len(r.sections) == 0 {
		return "no ASS sections found"
	}
	return "sections present: " + strings.Join(r.sections, ", ")
}

func (r *assSectionReport) addSection(name string) {
	for _, existing := range r.sections {
		if existing == name {
			return
		}
	}
	r.sections = append(r.sections, name)
}

// scanASS is the single structural scan shared by validation and repair. It
// reads section headers case-insensitively (ASS is not case-sensitive about
// them) and strips a UTF-8 BOM from every trimmed line, which in practice only
// affects the first one.
func scanASS(content []byte) (assSectionReport, error) {
	report := assSectionReport{lastEndMs: -1}
	scanner := bufio.NewScanner(bytes.NewReader(content))
	maxTokenSize := len(content)
	if maxTokenSize < 64*1024 {
		maxTokenSize = 64 * 1024
	}
	scanner.Buffer(make([]byte, 64*1024), maxTokenSize)
	lineNum := 0
	for scanner.Scan() {
		lineNum++
		line := stripASSBOM(strings.TrimSpace(scanner.Text()))
		if line == "" {
			continue
		}
		if report.firstLine == "" {
			report.firstLine = line
		}
		if !utf8.ValidString(line) {
			return report, fmt.Errorf("invalid UTF-8 at line %d", lineNum)
		}
		switch {
		case strings.EqualFold(line, "[Script Info]"):
			report.hasScriptInfo = true
			report.addSection("[Script Info]")
		case strings.EqualFold(line, "[V4+ Styles]"), strings.EqualFold(line, "[V4 Styles]"):
			report.hasStyles = true
			report.addSection("[V4+ Styles]")
		case strings.EqualFold(line, "[Events]"):
			report.hasEvents = true
			report.addSection("[Events]")
		default:
			payload, ok := assRowPayload(line, "Dialogue")
			if !ok {
				continue
			}
			report.hasDialogue = true
			parts := strings.SplitN(payload, ",", 10)
			if len(parts) < 10 {
				return report, fmt.Errorf("malformed Dialogue line at %d", lineNum)
			}
			startStr := parts[1]
			endStr := parts[2]
			text := parts[9]
			if strings.TrimSpace(text) == "" {
				return report, fmt.Errorf("empty Dialogue text at line %d", lineNum)
			}
			rendered := strings.ReplaceAll(text, `\n`, `\N`)
			if lines := strings.Count(rendered, `\N`) + 1; lines > MaxShortFormLines {
				return report, fmt.Errorf("Dialogue at line %d renders %d lines (max %d)", lineNum, lines, MaxShortFormLines)
			}
			startMs, err := parseASSTime(startStr)
			if err != nil {
				return report, fmt.Errorf("invalid start time %q at line %d: %w", startStr, lineNum, err)
			}
			endMs, err := parseASSTime(endStr)
			if err != nil {
				return report, fmt.Errorf("invalid end time %q at line %d: %w", endStr, lineNum, err)
			}
			if startMs < 0 || endMs < 0 {
				return report, fmt.Errorf("negative timestamp at line %d", lineNum)
			}
			if startMs >= endMs {
				return report, fmt.Errorf("start time >= end time at line %d", lineNum)
			}
			fps := media.DefaultAssemblyMediaContract().FPS
			startFrame, _, _ := media.FrameCoverageMS(startMs, fps)
			endFrame, _, valid := media.FrameCoverageMS(endMs, fps)
			if !valid || endFrame <= startFrame {
				return report, fmt.Errorf("ASS cue %d..%d has a zero/negative frame duration at line %d", startFrame, endFrame, lineNum)
			}
			if startMs < report.lastEndMs {
				return report, fmt.Errorf("cues not sorted or overlap at line %d", lineNum)
			}
			report.lastEndMs = endMs
		}
	}
	if err := scanner.Err(); err != nil {
		return report, err
	}
	return report, nil
}

func stripASSBOM(line string) string {
	return strings.TrimPrefix(line, "\ufeff")
}

// assRowPayload returns the text after "<key>:" for an ASS event row. The
// prefix is matched case-insensitively because ASS writers are not consistent
// about the key casing.
func assRowPayload(line, key string) (string, bool) {
	colon := strings.IndexByte(line, ':')
	if colon < 0 || !strings.EqualFold(strings.TrimSpace(line[:colon]), key) {
		return "", false
	}
	return strings.TrimSpace(line[colon+1:]), true
}

// RepairASSContent prepends the canonical missing sections to an ASS document
// that already carries Dialogue rows, preserving the existing style and cue
// text. It returns repaired=false when the document is already structurally
// complete or has no cues to preserve. The repair is deliberately limited to
// missing sections: it never rewrites an existing style, so a caller's black
// outline and font size survive.
func RepairASSContent(content []byte, styleID string) ([]byte, bool) {
	report, err := scanASS(content)
	if err != nil || !report.hasDialogue {
		return content, false
	}
	needHeader := !report.hasScriptInfo
	needStyles := !report.hasStyles
	needEvents := !report.hasEvents
	if !needHeader && !needStyles && !needEvents {
		return content, false
	}

	body := bytes.TrimPrefix(content, []byte{0xEF, 0xBB, 0xBF})
	// Insert each missing section at its own boundary instead of prepending
	// everything: Events must sit immediately before the first Dialogue, and a
	// style block must follow [Script Info], otherwise a repaired document can
	// pass the structural check but still be read in the wrong section.
	if needEvents {
		body = insertBeforeFirstDialogue(body, "[Events]\nFormat: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\n")
	}
	if needStyles {
		var styles strings.Builder
		writeASSStyleBlock(&styles, styleID)
		body = insertAfterScriptInfo(body, styles.String())
	}
	if needHeader {
		var out strings.Builder
		writeASSHeaderBlock(&out, DefaultSubtitleCanvas())
		out.Write(body)
		body = []byte(out.String())
	}
	if len(body) > 0 && body[len(body)-1] != '\n' {
		body = append(body, '\n')
	}
	return body, true
}

// insertAfterScriptInfo places block after the [Script Info] section's last
// line. With no [Script Info] section it inserts at the top; the caller then
// prepends the header, which yields header→styles→rest.
func insertAfterScriptInfo(body []byte, block string) []byte {
	lines := strings.SplitAfter(string(body), "\n")
	insertAt := 0
	scriptIdx := -1
	for i, line := range lines {
		if strings.EqualFold(strings.TrimSpace(stripASSBOM(line)), "[Script Info]") {
			scriptIdx = i
			break
		}
	}
	if scriptIdx >= 0 {
		insertAt = scriptIdx + 1
		for insertAt < len(lines) {
			trimmed := strings.TrimSpace(stripASSBOM(lines[insertAt]))
			if strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]") {
				break
			}
			insertAt++
		}
	}
	var out strings.Builder
	out.WriteString(strings.Join(lines[:insertAt], ""))
	out.WriteString(block)
	out.WriteString(strings.Join(lines[insertAt:], ""))
	return []byte(out.String())
}

// insertBeforeFirstDialogue places block immediately before the first
// Dialogue row (or at the end when there is none; callers only repair a
// document that has cues).
func insertBeforeFirstDialogue(body []byte, block string) []byte {
	lines := strings.SplitAfter(string(body), "\n")
	insertAt := len(lines)
	for i, line := range lines {
		if _, ok := assRowPayload(strings.TrimSpace(stripASSBOM(line)), "Dialogue"); ok {
			insertAt = i
			break
		}
	}
	var out strings.Builder
	out.WriteString(strings.Join(lines[:insertAt], ""))
	out.WriteString(block)
	out.WriteString(strings.Join(lines[insertAt:], ""))
	return []byte(out.String())
}

// RepairASSFile repairs path in place and re-validates it. It is the safety
// net for a reused subtitle artifact that predates the canonical generator.
func RepairASSFile(path, styleID string, clipDurationMs int64) (bool, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	repaired, changed := RepairASSContent(content, styleID)
	if !changed {
		return false, nil
	}
	if err := WriteASSArtifact(path, repaired); err != nil {
		return false, err
	}
	if err := ValidateASSFile(path, clipDurationMs); err != nil {
		return false, err
	}
	return true, nil
}

// WriteASSArtifact atomically replaces path with content. Subtitles are
// compiled concurrently for different clips, and an output directory can be
// reused by a retry; writing in place exposed a reader to a truncated file
// (a partial write has no [Script Info] header yet). A temp file in the same
// directory plus rename makes every reader observe either the old complete
// artifact or the new complete one, never a prefix.
func WriteASSArtifact(path string, content []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".ass-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := func() { _ = os.Remove(tmpName) }
	if _, err := tmp.Write(content); err != nil {
		_ = tmp.Close()
		cleanup()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return err
	}
	if err := os.Chmod(tmpName, 0o644); err != nil {
		cleanup()
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		cleanup()
		return err
	}
	return nil
}

func parseASSTime(t string) (int64, error) {
	var h, m, s, c int64
	_, err := fmt.Sscanf(t, "%d:%02d:%02d.%02d", &h, &m, &s, &c)
	if err != nil {
		return 0, err
	}
	return h*3600000 + m*60000 + s*1000 + c*10, nil
}
