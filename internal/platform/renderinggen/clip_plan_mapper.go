// Package renderinggen — clip_plan_mapper.go
//
// MapClipPlanToOverlayPlan converts a fully-validated ClipRenderPlanV1 into
// the renderinggen.overlay-plan.v1 JSON consumed by the RenderingGen worker.
//
// This is the ONLY place where PipelineGen serialises a clip render job for
// the queue. ClipRenderExecutor.Render() must call this function instead of
// json.Marshal(plan); the worker must never receive a raw ClipRenderPlanV1.
//
// Design notes
//   - The mapper is the sole owner of the schema_version field value.
//   - All semantic decisions (scale, background mode, subtitle mode, audio
//     mode) are already final in the ClipRenderPlanV1; the mapper translates
//     them verbatim into the overlay-plan vocabulary.
//   - The typed visual style blocks (subtitles + watermark) travel with the
//     plan VERBATIM. Dropping them here would let the worker fall back to its
//     own defaults and silently diverge from the requested style.
//   - Asset refs use the content-addressable hash as the logical path so
//     RenderingGen workers can materialise them from the object store
//     regardless of the originating machine's filesystem layout.
//   - duration_ms is derived from the source clip duration carried in the
//     plan's Output contract. When the caller has not set it explicitly the
//     mapper emits 0 and lets the compiler derive it from items; for clip
//     render jobs with items:[] the caller MUST set DurationMS.
package renderinggen

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/assets/texttracks"
	cliprender "github.com/Marcuss-ops/PipelineGen/internal/capabilities/cliprender"
	kernelmedia "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// SemanticSchema is the overlay-plan contract version owned by RenderingGen.
// Keep it in sync with RenderingGen/renderinggen/internal/overlay/compiler.go.
const SemanticSchema = "renderinggen.overlay-plan.v1"

// overlayPlan is the wire type for the renderinggen.overlay-plan.v1 contract.
const subtitleLineHeightFactor = 1.25

// subtitleBoxHeightPX derives the burned-caption box from the resolved font
// size and the short-form line budget. The box is an input to the worker's
// placement math (SubtitleStyleAsset), so a one-line box pushed multi-line
// captions out of their safe area and made their keyline look inflated.
func subtitleBoxHeightPX(fontSizePX float64) int {
	if fontSizePX <= 0 {
		fontSizePX = 54
	}
	lines := texttracks.DefaultShortFormPolicy().MaxLines
	return int(math.Ceil(fontSizePX*subtitleLineHeightFactor)) * lines
}

func marshalStyle(in *scriptpkg.VideoVisualStyleSpec) *styleBlock {
	if in == nil {
		return nil
	}
	out := &styleBlock{
		Font:         in.Font,
		Position:     in.Position,
		Size:         in.Size,
		Color:        in.Color,
		FontSizePX:   in.FontSizePX,
		WidthPX:      in.WidthPX,
		HeightPX:     in.HeightPX,
		ScalePercent: in.ScalePercent,
	}
	// An explicit caller stroke always wins, including a width-only stroke:
	// the ASS writer honours a width without a colour, and dropping it here
	// collapsed the requested contour to the thin derived keyline (barely
	// visible, plate or no plate). A missing colour falls back to the shadow
	// colour, then black. This block is independent of Background below, so a
	// caption keeps its stroke whether or not it carries a plate.
	if in.Stroke != nil {
		strokeColor := strings.TrimSpace(in.Stroke.Color)
		if strokeColor == "" && in.Shadow != nil {
			strokeColor = strings.TrimSpace(in.Shadow.Color)
		}
		if strokeColor == "" {
			strokeColor = defaultStrokeColor
		}
		width := in.Stroke.Width
		if width <= 0 {
			width = derivedKeylineWidth(in)
		}
		out.Stroke = &strokeBlock{Color: strokeColor, Width: width}
	} else if in.Shadow != nil && strings.TrimSpace(in.Shadow.Color) != "" {
		out.Stroke = &strokeBlock{Color: in.Shadow.Color, Width: derivedKeylineWidth(in)}
	}
	if in.Shadow != nil {
		shadow := &shadowBlock{
			Color:   in.Shadow.Color,
			Opacity: in.Shadow.Opacity,
			BlurPX:  in.Shadow.BlurPX,
			OffsetX: in.Shadow.OffsetX,
			OffsetY: in.Shadow.OffsetY,
		}
		// A shadow block carrying only a colour used to emit an invisible
		// shadow. Give it a small readable offset so a declared shadow is a
		// visible shadow on both plate and plate-free captions.
		if strings.TrimSpace(shadow.Color) != "" {
			if shadow.Opacity <= 0 {
				shadow.Opacity = defaultShadowOpacity
			}
			if shadow.BlurPX <= 0 && shadow.OffsetX == 0 && shadow.OffsetY == 0 {
				shadow.OffsetY = defaultShadowOffsetYPX
			}
		}
		out.Shadow = shadow
	}
	if in.TransitionIn != nil {
		out.TransitionIn = &transitionBlock{
			Preset:     in.TransitionIn.Preset,
			DurationMS: in.TransitionIn.DurationMS,
		}
	}
	if in.Background != nil {
		background := &backgroundBlock{
			Color:   in.Background.Color,
			Padding: append([]float64(nil), in.Background.Padding...),
		}
		if background.Color == "" {
			background.Color = scriptpkg.DefaultVideoTextBackgroundColor
		}
		if in.Background.Opacity != nil {
			opacity := *in.Background.Opacity
			background.Opacity = &opacity
		} else {
			opacity := scriptpkg.DefaultVideoTextBackgroundOpacity
			background.Opacity = &opacity
		}
		if in.Background.Radius != nil {
			background.Radius = *in.Background.Radius
		} else {
			background.Radius = scriptpkg.DefaultVideoTextBackgroundRadius
		}
		if len(background.Padding) == 0 {
			background.Padding = scriptpkg.DefaultVideoTextBackgroundPadding()
		}
		out.Background = background
	}
	return out
}

type overlayAudio struct {
	Mode       string `json:"mode,omitempty"`
	Codec      string `json:"codec,omitempty"`
	SampleRate int    `json:"sample_rate,omitempty"`
	Channels   int    `json:"channels,omitempty"`
	// AssetRefs names a pre-mixed master track instead of the source stream.
	// RenderingGen materializes it and muxes it without touching the video.
	AssetRefs []overlayAssetRef `json:"asset_refs,omitempty"`
}

// Semantic contract slots for a rendered video overlay item. They mirror the
// RenderingGen compiler's video-overlay kind/template (registry.go) — the
// single spelling both sides share.
const (
	// SemanticKindVideoOverlay is the semantic kind of a pre-rendered overlay
	// segment composited inside the same Chronon render pass.
	SemanticKindVideoOverlay = "video_overlay"
	// SemanticTemplateVideoOverlay is the registry template_id backing it.
	SemanticTemplateVideoOverlay = "VIDEO_OVERLAY"
	// SemanticKindLightLeak is the asset-less light leak item: the renderer
	// draws the glow from the registered light_leak_v1 motion itself.
	SemanticKindLightLeak = "light_leak"
	// SemanticTemplateLightLeak is the registry template_id backing it.
	SemanticTemplateLightLeak = "LIGHT_LEAK"
)

// overlayItem is the wire projection of one RenderingGen semantic item. The
// field set mirrors semanticItem in RenderingGen's compiler, whose decoder
// rejects unknown fields and requires the non-omitempty keys to be present —
// so every slot is emitted explicitly, even when empty.
type overlayItem struct {
	ID         string `json:"id"`
	Kind       string `json:"kind"`
	TemplateID string `json:"template_id"`
	// PresetID/MotionID are ABSENT when empty: the published overlay-plan.v1
	// contract declares them with minLength 1, so emitting "" would fail
	// schema validation. A preset-less item (the rendered video overlay
	// carries its own pixels) legitimately omits both.
	PresetID     string            `json:"preset_id,omitempty"`
	MotionID     string            `json:"motion_id,omitempty"`
	MotionParams map[string]any    `json:"motion_params"`
	Text         string            `json:"text"`
	StartMS      int64             `json:"start_ms"`
	EndMS        int64             `json:"end_ms"`
	Params       map[string]any    `json:"params"`
	Assets       []overlayAssetRef `json:"asset_refs"`
}

// overlayAssetRef references a content-addressed asset. The LogicalPath is
// the hash-addressed key used by the RenderingGen object store materialiser
// (format: "sha256/<hex>/<filename>"), NOT a local VPS path.
type overlayAssetRef struct {
	AssetID   string `json:"asset_id"`
	SHA256    string `json:"sha256"`
	URL       string `json:"url,omitempty"`
	MediaType string `json:"media_type,omitempty"`
}

// hashAddressedPath returns the logical path used both by the concrete plan
// and by workspace materialization. The bytes remain addressed by SHA-256 in
// the queue/object store; this path is only the Chronon-mounted filename.
func hashAddressedPath(assetID, filename string) string {
	id := strings.TrimSpace(assetID)
	if id == "" {
		id = "asset"
	}
	return "assets/semantic/" + id + "/" + filename
}

// MapClipPlanToOverlayPlan converts a sealed ClipRenderPlanV1 into the
// renderinggen.overlay-plan.v1 JSON wire representation — the single-job
// shape, audio block included (the worker muxes the source stream).
//
// The caller must have called plan.Validate() before invoking this function;
// the mapper itself performs a lightweight re-check and returns an error if
// the plan is structurally invalid.
func MapClipPlanToOverlayPlan(plan cliprender.ClipRenderPlanV1) ([]byte, error) {
	// A video-only plan (the final-job assembly lane) must not declare an
	// audio block: the profile it is certified under requires zero audio
	// streams, and the worker would mux the source track into a container the
	// assembler cannot copy. The profile is the single owner of that decision.
	return mapClipPlanToOverlayPlan(plan, plan.Output.ContractID != kernelmedia.OverlayVideoOnlyProfileID)
}

// MapClipPlanToOverlayPlanVideoOnly is the CHUNK-CHILD shape of the same
// sealed plan: identical except the audio block is omitted, so the child
// renders a silent, copy-eligible segment and the chunk family's anchor muxes
// the source audio exactly once over the assembled video (audio-aware
// assembly; see docs/operations/TICKET-CHUNK-AUDIO-AWARE-ASSEMBLY.md). The
// overlay-plan.v1 schema declares audio as optional, so the child document is
// contract-valid without any schema change.
func MapClipPlanToOverlayPlanVideoOnly(plan cliprender.ClipRenderPlanV1) ([]byte, error) {
	return mapClipPlanToOverlayPlan(plan, false)
}

func mapClipPlanToOverlayPlan(plan cliprender.ClipRenderPlanV1, includeAudio bool) ([]byte, error) {
	if plan.Version != cliprender.PlanVersion {
		return nil, fmt.Errorf("clip plan mapper: unsupported plan version %q", plan.Version)
	}
	if plan.RunID == "" {
		return nil, fmt.Errorf("clip plan mapper: plan has no run_id")
	}
	if plan.Source.AssetID == "" || plan.Source.SHA256 == "" {
		return nil, fmt.Errorf("clip plan mapper: source asset_id and sha256 are required")
	}
	if plan.Output.Width <= 0 || plan.Output.Height <= 0 || plan.Output.FPSNum <= 0 || plan.Output.FPSDen <= 0 {
		return nil, fmt.Errorf("clip plan mapper: output canvas dimensions and fps are required")
	}

	op := overlayPlan{
		SchemaVersion:           SemanticSchema,
		PlanID:                  plan.RunID,
		VideoID:                 plan.Source.AssetID,
		Width:                   plan.Output.Width,
		Height:                  plan.Output.Height,
		FPSNum:                  plan.Output.FPSNum,
		FPSDen:                  plan.Output.FPSDen,
		OutputProfileID:         plan.Output.ContractID,
		RequiredExtradataSHA256: plan.Output.RequiredExtradataSHA256,
		Source: &overlaySource{
			AssetID: plan.Source.AssetID,
			Path:    hashAddressedPath(plan.Source.AssetID, "source.mp4"),
			SHA256:  plan.Source.SHA256,
		},
		// The declared card treatment of the clip travels verbatim: dropping it
		// would make the worker render a bare clip while the producer believes
		// the frame was requested.
		SourceFrame: mapSourceFrame(plan.Output.SourceFrame),
		ClipEffects: mapClipEffects(plan.Output.Effects),
		ClipGrid:    mapClipGrid(plan.Output.Grid),
		// items is always emitted as an explicit empty array, never null,
		// so the RenderingGen schema validator sees a valid JSON array.
		Items: []json.RawMessage{},
	}
	// A chunk child is a video-only assembly input, not an assembly-ready
	// clip: declare the profile that certifies that shape. Keeping the
	// anchor's VELOX_ASSEMBLY_READY_V1 here made every chunk fail canonical
	// output with "audio streams=0, want 1" even though the child is
	// deliberately silent. V3 pins the same canvas/codec plus the canonical
	// timebase and avcC the packet-copy assembler needs, and requires no audio.
	if !includeAudio {
		op.OutputProfileID = kernelmedia.OverlayVideoOnlyProfileID
	}

	// Foreground scale: 0 and 100 both mean "full canvas" in ClipRenderPlanV1;
	// only emit the field when it is a real scale-down.
	if plan.Output.ForegroundScalePercent > 0 && plan.Output.ForegroundScalePercent < 100 {
		op.ForegroundScale = plan.Output.ForegroundScalePercent
	}

	if plan.DurationMS <= 0 {
		return nil, fmt.Errorf("clip plan mapper: duration_ms must be positive")
	}
	op.DurationMS = plan.DurationMS

	// Background (its own file: the block IS a renderer-shape decision).
	background, err := mapBackground(plan)
	if err != nil {
		return nil, err
	}
	op.Background = background

	// Subtitles
	if plan.Subtitles != nil {
		subStyle := marshalStyle(plan.Subtitles.Style)
		if subStyle == nil {
			subStyle = &styleBlock{}
		}
		if subStyle.Color == "" {
			subStyle.Color = "#FFFFFF"
		}
		if subStyle.FontSizePX <= 0 {
			if subStyle.Size > 0 {
				subStyle.FontSizePX = subStyle.Size
			} else {
				subStyle.FontSizePX = 54
			}
		}
		if subStyle.Position == "" {
			subStyle.Position = "bottom_center"
		}
		if subStyle.HeightPX <= 0 {
			subStyle.HeightPX = subtitleBoxHeightPX(subStyle.FontSizePX)
		}
		subs := &overlaySubtitles{
			Mode:    plan.Subtitles.Mode,
			StyleID: plan.Subtitles.StyleID,
			// The typed style block MUST be carried verbatim: the worker-side
			// compiler has no other owner for subtitle geometry/color/shadow.
			Style: subStyle,
			AssetRefs: []overlayAssetRef{{
				AssetID:   plan.Subtitles.SHA256, // use hash as stable ID
				SHA256:    plan.Subtitles.SHA256,
				URL:       hashAddressedPath(plan.Subtitles.SHA256, "subtitles.ass"),
				MediaType: "text/x-ass",
			}},
		}
		// Burn mode needs the actual font bytes: the worker lowers ASS cues to
		// GPU text layers and rasterizes them with THIS font. Emitting only the
		// family name let the worker pick the first materialized .ttf, so a
		// requested "Inter"/"Anton"/"Poppins" produced an arbitrary face.
		if plan.Subtitles.Mode == cliprender.SubtitlesModeBurn {
			fontID, fontErr := fontAssetID(plan.Subtitles.Style)
			if fontErr != nil {
				return nil, fmt.Errorf("clip plan mapper: subtitle font: %w", fontErr)
			}
			font, fontErr := ResolveFontAsset(fontID)
			if fontErr != nil {
				return nil, fmt.Errorf("clip plan mapper: subtitle font %q: %w", fontID, fontErr)
			}
			mediaType := "font/ttf"
			if strings.HasSuffix(strings.ToLower(font.LogicalPath), ".otf") {
				mediaType = "font/otf"
			}
			subs.FontRef = &overlayAssetRef{AssetID: fontID, SHA256: font.Hash, URL: font.LogicalPath, MediaType: mediaType}
		}
		op.Subtitles = subs
	}

	// Watermark
	if plan.Watermark != nil {
		wmStyle := marshalStyle(plan.Watermark.Style)
		if wmStyle == nil {
			wmStyle = &styleBlock{}
		}
		if wmStyle.Color == "" {
			wmStyle.Color = "#FFFFFF"
		}
		if wmStyle.FontSizePX <= 0 {
			if wmStyle.Size > 0 {
				wmStyle.FontSizePX = wmStyle.Size
			} else {
				wmStyle.FontSizePX = 42
			}
		}
		wm := &overlayWatermark{
			Text:     plan.Watermark.Text,
			Position: plan.Watermark.Position,
			Style:    wmStyle,
		}
		// Single owner: Normalize owns watermark defaults (40/100 margin,
		// 1.0 opacity). Mapper emits verbatim without re-defaulting so
		// 0 remains representable and drift is impossible.
		margin := plan.Watermark.MarginPX
		wm.MarginPX = &margin
		opacity := plan.Watermark.Opacity
		wm.Opacity = &opacity
		if plan.Watermark.SHA256 != "" {
			wm.AssetRefs = []overlayAssetRef{{
				AssetID:   plan.Watermark.AssetID,
				SHA256:    plan.Watermark.SHA256,
				URL:       hashAddressedPath(plan.Watermark.SHA256, "watermark.png"),
				MediaType: "image/png",
			}}
		}
		if wm.Text != "" && len(wm.AssetRefs) == 0 {
			fontID, fontErr := fontAssetID(plan.Watermark.Style)
			if fontErr != nil {
				return nil, fmt.Errorf("clip plan mapper: watermark font: %w", fontErr)
			}
			font, err := ResolveFontAsset(fontID)
			if err != nil {
				return nil, fmt.Errorf("clip plan mapper: watermark font: %w", err)
			}
			wm.FontRef = &overlayAssetRef{AssetID: fontID, SHA256: font.Hash, URL: font.LogicalPath, MediaType: "font/ttf"}
		}
		op.Watermark = wm
	}

	// Audio — omitted for chunk children (includeAudio=false): the child is a
	// silent segment and the family anchor muxes the source stream exactly
	// once over the assembled video. The audio-less document is schema-valid
	// (overlay-plan.v1 declares audio as optional).
	if includeAudio {
		audio := &overlayAudio{
			Mode:       plan.Audio.Mode,
			Codec:      plan.Audio.Codec,
			SampleRate: plan.Audio.SampleRate,
			Channels:   plan.Audio.Channels,
		}
		if ext := plan.Audio.ExternalAudio; ext != nil {
			assetID := strings.TrimSpace(ext.AssetID)
			if assetID == "" {
				assetID = ext.SHA256
			}
			audio.AssetRefs = []overlayAssetRef{{
				AssetID:   assetID,
				SHA256:    ext.SHA256,
				URL:       hashAddressedPath(assetID, "audio.m4a"),
				MediaType: "audio/mp4",
			}}
		}
		op.Audio = audio
	}

	// Entity overlays — one pre-rendered segment PER certified overlay.render
	// artifact, each composited INSIDE the same Chronon render pass. Emitting
	// every segment as its own semantic item is what removes the second full
	// transcode: the clip is encoded once, with each overlay timed on the
	// timeline (Chronon samples a segment at frame - layer_start). Dropping all
	// but one segment here is what used to silently lose a scene's second and
	// third overlay.
	if plan.Overlay != nil {
		for index, segment := range plan.Overlay.Segments {
			assetID := overlaySegmentAssetID(&segment)
			item := overlayItem{
				ID:           overlaySegmentItemID(assetID, index),
				Kind:         SemanticKindVideoOverlay,
				TemplateID:   SemanticTemplateVideoOverlay,
				MotionParams: map[string]any{},
				Params:       map[string]any{"fit": "cover"},
				StartMS:      segment.StartMS,
				EndMS:        segment.EndMS,
				Assets: []overlayAssetRef{{
					AssetID:   assetID,
					SHA256:    segment.SHA256,
					URL:       hashAddressedPath(assetID, "overlay.mp4"),
					MediaType: "video/mp4",
				}},
			}
			rawItem, err := json.Marshal(item)
			if err != nil {
				return nil, fmt.Errorf("clip plan mapper: marshal overlay item: %w", err)
			}
			op.Items = append(op.Items, json.RawMessage(rawItem))
		}
	}

	// Clip-tail light leak: an asset-less item the renderer lowers from the
	// registered light_leak_v1 motion. The window already ends on the clip's
	// last frame (sealed plan), so the item reproduces the requested closing
	// animation without any pixels from the producer.
	if plan.LightLeak != nil {
		item := overlayItem{
			ID:           "clip-light-leak",
			Kind:         SemanticKindLightLeak,
			TemplateID:   SemanticTemplateLightLeak,
			MotionID:     plan.LightLeak.MotionID,
			MotionParams: map[string]any{},
			Params:       map[string]any{},
			StartMS:      plan.LightLeak.StartMS,
			EndMS:        plan.LightLeak.EndMS,
			Assets:       []overlayAssetRef{},
		}
		rawItem, err := json.Marshal(item)
		if err != nil {
			return nil, fmt.Errorf("clip plan mapper: marshal light leak item: %w", err)
		}
		op.Items = append(op.Items, json.RawMessage(rawItem))
	}

	raw, err := json.Marshal(op)
	if err != nil {
		return nil, fmt.Errorf("clip plan mapper: marshal overlay plan: %w", err)
	}
	return raw, nil
}

func mapClipGrid(grid *cliprender.ClipGridSpec) *clipGridBlock {
	if grid == nil {
		return nil
	}
	b := &clipGridBlock{
		Scope:     grid.Scope,
		Style:     grid.Style,
		SpacingPX: grid.SpacingPX,
		Color:     grid.Color,
		Opacity:   grid.Opacity,
	}
	if grid.LineWidthPX > 0 {
		lw := grid.LineWidthPX
		b.LineWidthPX = &lw
	}
	if grid.DotRadiusPX > 0 {
		dr := grid.DotRadiusPX
		b.DotRadiusPX = &dr
	}
	return b
}

// mapClipEffects transports the typed clip-render effects verbatim. The wire
// shape is OWNED by cliprender.ClipEffectSpec; re-declaring it as an open map
// here would let a producer field drift past the JSON tags and would turn a
// typo into an ignored parameter instead of a compile error.
func mapClipEffects(effects []cliprender.ClipEffectSpec) []cliprender.ClipEffectSpec {
	if len(effects) == 0 {
		return nil
	}
	return append([]cliprender.ClipEffectSpec(nil), effects...)
}

func watermarkFontAsset() (assetRef, error) {
	return ResolveFontAsset(FontMontserratBold)
}

// fontAssetByFamily is the SINGLE mapping from the payload's font family to a
// registered font asset. Only families with a checked-in asset are listed: a
// miss is rejected instead of rendering a typography the payload did not ask
// for or shipping a face the renderer cannot resolve.
var fontAssetByFamily = map[string]string{
	"poppins":                 FontPoppinsBold,
	"poppins bold":            FontPoppinsBold,
	"montserrat":              FontMontserratBold,
	"montserrat bold":         FontMontserratBold,
	"inter":                   FontInter,
	"inter bold":              FontInterBold,
	"manrope":                 FontManrope,
	"dm sans":                 FontDMSans,
	"dmsans":                  FontDMSans,
	"instrument sans":         FontInstrumentSans,
	"plus jakarta sans":       FontPlusJakartaSans,
	"jakarta":                 FontPlusJakartaSans,
	"sora":                    FontSora,
	"space grotesk":           FontSpaceGrotesk,
	"outfit":                  FontOutfit,
	"urbanist":                FontUrbanist,
	"bricolage grotesque":     FontBricolageGrotesque,
	"playfair display":        FontPlayfairDisplayItalic,
	"playfair display italic": FontPlayfairDisplayItalic,
	"google sans":             FontGoogleSans,
	"changa one":              FontChangaOne,
	"dm serif display":        FontDMSerifDisplay,
	"dm serif display italic": FontDMSerifDisplayItalic,
	"sf pro display":          FontSFProDisplay,
	"dejavu sans":             FontDejaVuSans,
	"oswald":                  FontOswald,
	"abril fatface":           FontAbrilFatface,
	// Legacy subtitle presets name faces whose .ttf is not bundled. The mapper
	// has always rendered them with Montserrat; keep that projection explicit
	// so a genuinely unknown family is rejected instead of silently matching
	// the fallback.
	"impact":     FontMontserratBold,
	"anton":      FontMontserratBold,
	"bebas":      FontMontserratBold,
	"bebas neue": FontMontserratBold,
	"roboto":     FontMontserratBold,
}

// normalizeFontFamilyName folds the separators payloads use for the same face
// (`inter_bold`, `inter-bold`, `Inter Bold`) onto one lookup key.
func normalizeFontFamilyName(family string) string {
	folded := strings.ToLower(strings.TrimSpace(family))
	folded = strings.NewReplacer("_", " ", "-", " ").Replace(folded)
	return strings.Join(strings.Fields(folded), " ")
}

func fontAssetID(style *scriptpkg.VideoVisualStyleSpec) (string, error) {
	if style == nil || strings.TrimSpace(style.Font) == "" {
		return FontMontserratBold, nil
	}
	family := normalizeFontFamilyName(style.Font)
	if id, ok := fontAssetByFamily[family]; ok {
		return id, nil
	}
	// A legacy caller may append a suffix to a known Poppins style id. This is
	// still an explicit family match, not a catch-all fallback.
	if strings.Contains(family, "poppins") {
		return FontPoppinsBold, nil
	}
	families := make([]string, 0, len(fontAssetByFamily))
	for name := range fontAssetByFamily {
		families = append(families, name)
	}
	sort.Strings(families)
	return "", fmt.Errorf("unsupported clip font family %q (supported: %s)", style.Font, strings.Join(families, ", "))
}

func watermarkFontAssetForStyle(style *scriptpkg.VideoVisualStyleSpec) (assetRef, error) {
	id, err := fontAssetID(style)
	if err != nil {
		return assetRef{}, err
	}
	return ResolveFontAsset(id)
}

func poppinsFontAsset() (assetRef, error) {
	return ResolveFontAsset(FontPoppinsBold)
}
