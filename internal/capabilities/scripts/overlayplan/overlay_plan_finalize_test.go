package overlayplan

import (
	"strings"
	"testing"

	capabilityoverlay "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays"
	capmodel "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays/model"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func TestClassifyYearCardsRequiresTypedYearAndPreservesMotion(t *testing.T) {
	plan := &capmodel.OverlayPlan{
		Items: []capmodel.OverlayItem{{
			ID: "metric-didone-column-rise__2023__date_number__01", Kind: "number",
			TemplateID: metricStatCardTemplate, Text: "2023", MotionID: "metric_didone_column_rise", Params: map[string]any{"fact_type": "year"},
		}},
	}

	classifyYearCards(plan)
	item := plan.Items[0]
	if item.TemplateID != timelineDateCardTemplate {
		t.Fatalf("year template = %q, want %q", item.TemplateID, timelineDateCardTemplate)
	}
	if item.MotionID != "metric_didone_column_rise" {
		t.Fatalf("classification changed planner motion to %q", item.MotionID)
	}

	untyped := &capmodel.OverlayPlan{Items: []capmodel.OverlayItem{{
		Kind: "number", TemplateID: metricStatCardTemplate, Text: "1995", MotionID: "metric_didone_column_rise",
	}}}
	classifyYearCards(untyped)
	if got := untyped.Items[0].TemplateID; got != metricStatCardTemplate {
		t.Fatalf("untyped number card promoted to %q", got)
	}

	exact := &capmodel.OverlayPlan{Items: []capmodel.OverlayItem{{
		SceneID: "scene-1", Kind: "number", TemplateID: metricStatCardTemplate, Text: "2001", MotionID: "planner_motion",
	}}}
	classifyYearCards(exact, []scriptpkg.AnimationDirective{{
		SceneRef: "scene-1", Target: scriptpkg.AnimationTargetDate, Mode: scriptpkg.AnimationDirectiveExact, Content: "2001",
	}})
	if got := exact.Items[0].TemplateID; got != timelineDateCardTemplate || exact.Items[0].MotionID != "planner_motion" {
		t.Fatalf("exact date directive classification = (%q, %q), want date template with preserved motion", got, exact.Items[0].MotionID)
	}
}

func TestRequestedPhraseOverlayLimitHonorsExplicitDisable(t *testing.T) {
	if got := requestedPhraseOverlayLimit(OverlayCanvasSpec{OverlayCategories: map[scriptpkg.OverlayCategory]scriptpkg.Toggle{
		scriptpkg.OverlayCategoryPhrases: scriptpkg.ToggleDisabled,
	}}); got >= 0 {
		t.Fatalf("explicitly disabled phrase lane returned limit %d; want disabled sentinel", got)
	}
	if got := requestedPhraseOverlayLimit(OverlayCanvasSpec{}); got != 0 {
		t.Fatalf("omitted phrase policy returned %d; want default sentinel 0", got)
	}
	if got := requestedPhraseOverlayLimit(OverlayCanvasSpec{MaxPhraseOverlays: 10}); got != 10 {
		t.Fatalf("explicit phrase limit returned %d; want 10", got)
	}
}

func TestValidateExactAnimationDirectivesRequiresUniqueVisibleLeaf(t *testing.T) {
	directive := scriptpkg.AnimationDirective{
		SceneRef: "scene-01", Target: scriptpkg.AnimationTargetDate,
		Mode: scriptpkg.AnimationDirectiveExact, MotionID: "date_typewriter_timeline_feed", Content: "2000",
	}
	plan := &capmodel.OverlayPlan{Items: []capmodel.OverlayItem{{
		ID: "chain-1", SceneID: "scene-01", Kind: "mixed_chain",
	}}}
	plan.Items[0].SetChainSegments([]capmodel.ChainSegment{{Kind: "date", Text: "2000", MotionID: "date_typewriter_timeline_feed"}})
	if err := ValidateExactAnimationDirectives(plan, []scriptpkg.AnimationDirective{directive}); err != nil {
		t.Fatalf("matching exact directive rejected: %v", err)
	}
	plan.Items[0].SetChainSegments([]capmodel.ChainSegment{{Kind: "date", Text: "2000", MotionID: "other_motion"}})
	if err := ValidateExactAnimationDirectives(plan, []scriptpkg.AnimationDirective{directive}); err == nil || !strings.Contains(err.Error(), `visible_candidates=[item[0].segment[0] kind="date" text="2000" motion="other_motion"]`) || !strings.Contains(err.Error(), `scene_plan_items=[item[0] id="chain-1" kind="mixed_chain" text="" motion="" item[0].segment[0] kind="date" text="2000" motion="other_motion"]`) {
		t.Fatalf("wrong motion should fail exact directive, got %v", err)
	}
}

func TestValidateExactAnimationDirectivesRejectsAmbiguousContent(t *testing.T) {
	directive := scriptpkg.AnimationDirective{
		SceneRef: "scene-01", Target: scriptpkg.AnimationTargetDate,
		Mode: scriptpkg.AnimationDirectiveExact, MotionID: "date_typewriter_timeline_feed",
	}
	plan := &capmodel.OverlayPlan{Items: []capmodel.OverlayItem{
		{ID: "date-1", SceneID: "scene-01", Kind: "date", Text: "1992", MotionID: directive.MotionID},
		{ID: "date-2", SceneID: "scene-01", Kind: "date", Text: "2000", MotionID: directive.MotionID},
	}}
	if err := ValidateExactAnimationDirectives(plan, []scriptpkg.AnimationDirective{directive}); err == nil || !strings.Contains(err.Error(), "matched 2") {
		t.Fatalf("ambiguous exact directive should fail, got %v", err)
	}
}

func TestValidateExactAnimationDirectivesRequiresRequestedChainOrder(t *testing.T) {
	directives := []scriptpkg.AnimationDirective{
		{SceneRef: "scene-04", Target: scriptpkg.AnimationTargetDate, Mode: scriptpkg.AnimationDirectiveExact, MotionID: "date_typewriter_timeline_feed", Content: "1992", ChainSequenceID: "timeline-recap", SequenceIndex: 0},
		{SceneRef: "scene-04", Target: scriptpkg.AnimationTargetDate, Mode: scriptpkg.AnimationDirectiveExact, MotionID: "date_typewriter_timeline_feed", Content: "2000", ChainSequenceID: "timeline-recap", SequenceIndex: 1},
	}
	plan := &capmodel.OverlayPlan{Items: []capmodel.OverlayItem{{ID: "timeline", SceneID: "scene-04", Kind: "mixed_chain"}}}
	plan.Items[0].SetChainSegments([]capmodel.ChainSegment{
		{Kind: "date", Text: "1992", MotionID: directives[0].MotionID},
		{Kind: "date", Text: "2000", MotionID: directives[1].MotionID},
	})
	if err := ValidateExactAnimationDirectives(plan, directives); err != nil {
		t.Fatalf("requested sequence rejected: %v", err)
	}
	plan.Items[0].SetChainSegments([]capmodel.ChainSegment{
		{Kind: "date", Text: "1992", MotionID: directives[0].MotionID},
		{Kind: "date", Text: "1996", MotionID: directives[1].MotionID},
	})
	if err := validateExactChainSequences(plan, directives); err == nil || !strings.Contains(err.Error(), "1992 -> 2000") {
		t.Fatalf("nearby replacement must fail the explicit sequence, got %v", err)
	}
}

func TestEditorialGateConfigExcludesFixedMediaFromSceneDensityFloor(t *testing.T) {
	result := &contract.GenerateResult{Scenes: []contract.Scene{
		{ID: "scene-intro", ExecutionMode: scriptpkg.SceneExecutionFixedMedia},
		{ID: "scene-01", ExecutionMode: scriptpkg.SceneExecutionGenerated, Text: map[contract.Language]string{"en": "Narrated scene"}},
	}}
	cfg := editorialGateConfig(result, "en", OverlayCanvasSpec{MinVisualMomentsPerScene: 10}, &capmodel.OverlayPlan{})
	if len(cfg.SceneIDs) != 1 || cfg.SceneIDs[0] != "scene-01" {
		t.Fatalf("density scene IDs = %v, want only generated scene-01", cfg.SceneIDs)
	}
	if len(cfg.SourceTexts) != 1 || cfg.SourceTexts[0] != "Narrated scene" {
		t.Fatalf("source texts = %v, want only narrated scene text", cfg.SourceTexts)
	}
}

func TestFinalizeSealedOverlayPlanCarriesForegroundScale(t *testing.T) {
	plan := capmodel.OverlayPlan{
		SchemaVersion: capmodel.SchemaVersionPlan,
		PlanID:        "scale-plan",
		VideoID:       "scale-video",
		Width:         1920,
		Height:        1080,
		FPSNum:        25,
		FPSDen:        1,
		DurationMS:    1000,
	}
	sealed, err := finalizeSealedOverlayPlan(plan, &contract.GenerateResult{}, "it", nil, OverlayCanvasSpec{ForegroundScalePercent: 75})
	if err != nil {
		t.Fatal(err)
	}
	if sealed.ForegroundScalePercent != 75 {
		t.Fatalf("foreground scale = %d, want 75", sealed.ForegroundScalePercent)
	}

	full, err := finalizeSealedOverlayPlan(plan, &contract.GenerateResult{}, "it", nil, OverlayCanvasSpec{ForegroundScalePercent: 100})
	if err != nil {
		t.Fatal(err)
	}
	if full.ForegroundScalePercent != 0 {
		t.Fatalf("full-canvas scale = %d, want the legacy empty field", full.ForegroundScalePercent)
	}
}

func TestNormalizeLegacyChainSegmentTemplates(t *testing.T) {
	brand := capmodel.OverlayItem{
		ID: "brand", Kind: string(capmodel.KindBrandText), TemplateID: "logo_default",
	}
	normalizeLegacyChainSegmentTemplates(&brand)
	if brand.TemplateID != "IMPORTANT_PHRASE" {
		t.Fatalf("legacy standalone brand template = %q, want IMPORTANT_PHRASE", brand.TemplateID)
	}

	chain := capmodel.OverlayItem{
		ID: "mixed", Kind: capmodel.KindMixedChain, TemplateID: capmodel.TemplateMixedChain,
	}
	chain.SetChainSegments([]capmodel.ChainSegment{
		{Kind: "brand_text", TemplateID: "logo_default", Text: "Tyson", StartUS: 0, DurationUS: 1_000_000},
		{Kind: "text_phrase", TemplateID: "IMPORTANT_PHRASE", Text: "Phrase", StartUS: 1_000_000, DurationUS: 1_000_000},
	})

	normalizeLegacyChainSegmentTemplates(&chain)
	segments, ok := chain.Segments()
	if !ok || segments[0].TemplateID != "IMPORTANT_PHRASE" {
		t.Fatalf("legacy brand template was not normalized: ok=%v segments=%+v", ok, segments)
	}
	if segments[1].TemplateID != "IMPORTANT_PHRASE" {
		t.Fatalf("canonical phrase template changed unexpectedly: %+v", segments[1])
	}
}

// ITCLOSE-06: the planner chooses a visible family for plain phrase cards
// (short = Oswald, long = Playfair) and marks the item with phrase_family.
// The run-level overlay_style projection runs after the seal and must leave
// those two families distinct instead of flattening both to the run font.
func TestApplyPayloadOverlayStyleExplicitFontOverridesPlannerPhraseFamily(t *testing.T) {
	fontSize := 72.0
	glowSize := 6.0
	canvas := OverlayCanvasSpec{Style: &scriptpkg.OverlayStyleSpec{
		FontFamily: "bricolage_grotesque",
		Size:       &scriptpkg.OverlaySizeSpec{FontSize: &fontSize},
		Color:      []float64{1, 1, 1, 1},
		GlowSize:   &glowSize,
		GlowColor:  "#111111",
	}}
	items := []capmodel.OverlayItem{
		{
			ID:         "short",
			Kind:       "text_phrase",
			TemplateID: "IMPORTANT_PHRASE",
			Params: map[string]any{
				"phrase_family": "short_phrase",
				"font_family":   "oswald",
				"font_size_px":  96.0,
			},
		},
		{
			ID:         "long",
			Kind:       "text_phrase",
			TemplateID: "IMPORTANT_PHRASE",
			Params:     map[string]any{},
		},
	}

	ApplyPayloadOverlayStyleToItems(items, canvas)

	if got := items[0].Params["font_family"]; got != "bricolage_grotesque" {
		t.Fatalf("explicit run font did not reach short phrase: font_family=%v", got)
	}
	if got := items[0].Params["font_size_px"]; got != 72.0 {
		t.Fatalf("explicit run font size did not reach short phrase: font_size_px=%v", got)
	}
	if got := items[0].Params["fill"]; got != "#FFFFFF" {
		t.Fatalf("planner phrase discarded run-level fill: fill=%v", got)
	}
	if got := items[0].Params["glow_color"]; got != "#111111" {
		t.Fatalf("planner phrase discarded run-level glow color: glow_color=%v", got)
	}
	if got := items[0].Style["fill"]; got != "#FFFFFF" {
		t.Fatalf("planner phrase discarded run-level effective fill: %v", got)
	}
	if got := items[1].Params["font_family"]; got != "bricolage_grotesque" {
		t.Fatalf("unlocked phrase must receive the run-level font: font_family=%v", got)
	}
}

func TestApplyPayloadOverlayStyleWithoutRunFontKeepsPlannerPhraseFamily(t *testing.T) {
	items := []capmodel.OverlayItem{{
		ID: "short", Kind: "text_phrase", TemplateID: "IMPORTANT_PHRASE",
		Params: map[string]any{"phrase_family": "short_phrase", "font_family": "oswald", "font_size_px": 96.0},
	}}
	ApplyPayloadOverlayStyleToItems(items, OverlayCanvasSpec{Style: &scriptpkg.OverlayStyleSpec{Color: []float64{1, 1, 1, 1}}})
	if got := items[0].Params["font_family"]; got != "oswald" {
		t.Fatalf("omitted run font must preserve planner phrase family: font_family=%v", got)
	}
}

func TestApplyPayloadOverlayStylePinsStrokeColorAcrossPhraseMotion(t *testing.T) {
	stroke := 3.0
	items := []capmodel.OverlayItem{{
		ID: "phrase", SceneID: "scene-1", Kind: "text_phrase", TemplateID: "IMPORTANT_PHRASE",
		Params: map[string]any{"stroke_color": "#FFFFFF", "stroke_size": 2.0},
	}}
	ApplyPayloadOverlayStyleToItems(items, OverlayCanvasSpec{Style: &scriptpkg.OverlayStyleSpec{
		Color: []float64{1, 1, 1, 1}, StrokeColor: "#000000", StrokeSize: &stroke,
	}})
	if got := items[0].Params["stroke_color"]; got != "#000000" {
		t.Fatalf("stroke_color = %v, want payload-pinned #000000", got)
	}
}

func TestDropDateCardAlreadyPresentInPhrase(t *testing.T) {
	items := []capmodel.OverlayItem{
		{ID: "date-2022", SceneID: "scene-1", Kind: "number", TemplateID: timelineDateCardTemplate, Text: "2022", StartUS: 1_000_000, DurationUS: 5_000_000},
		{ID: "phrase-autumn", SceneID: "scene-1", Kind: "text_phrase", TemplateID: "IMPORTANT_PHRASE", Text: "nell'autunno del 2022", StartUS: 1_000_000, DurationUS: 5_000_000},
	}
	got := dropDuplicatedNumericFacts(items)
	if len(got) != 1 || got[0].ID != "phrase-autumn" {
		t.Fatalf("overlays = %+v, want the phrase that already contains the date and no duplicate date card", got)
	}
}

func TestDropShortDateWhenRicherDateAlreadyVisible(t *testing.T) {
	items := []capmodel.OverlayItem{
		{ID: "year-2026", SceneID: "scene-1", Kind: "number", TemplateID: timelineDateCardTemplate, Text: "2026", StartUS: 1_000_000, DurationUS: 5_000_000},
		{ID: "month-2026", SceneID: "scene-1", Kind: "number", TemplateID: timelineDateCardTemplate, Text: "dicembre 2026", StartUS: 1_000_000, DurationUS: 5_000_000},
	}
	got := dropDuplicatedNumericFacts(items)
	if len(got) != 1 || got[0].ID != "month-2026" {
		t.Fatalf("overlays = %+v, want the richer date card without its duplicate year", got)
	}
}

func TestReanchoredDateCardsAreSerializedAndFrameSafe(t *testing.T) {
	plan := &capmodel.OverlayPlan{FPSNum: 24, FPSDen: 1, Items: []capmodel.OverlayItem{
		{ID: "july-date", SceneID: "scene-1", Kind: "number", TemplateID: timelineDateCardTemplate, Text: "11 luglio", StartMs: 1_000, EndMs: 6_001, StartUS: 1_000_000, DurationUS: 5_001_000},
		{ID: "december-date", SceneID: "scene-1", Kind: "number", TemplateID: timelineDateCardTemplate, Text: "dicembre 2026", StartMs: 6_000, EndMs: 11_001, StartUS: 6_000_000, DurationUS: 5_001_000},
	}}
	resolveReanchoredPhraseOverlapsWithinBounds(plan, nil)
	if len(plan.Items) != 2 {
		t.Fatalf("date cards = %+v, want both distinct facts retained", plan.Items)
	}
	if plan.Items[1].StartUSValue() < plan.Items[0].EndUSValue() {
		t.Fatalf("date windows still overlap after frame scheduling: first=[%d,%d) second=[%d,%d)",
			plan.Items[0].StartUSValue(), plan.Items[0].EndUSValue(), plan.Items[1].StartUSValue(), plan.Items[1].EndUSValue())
	}
	if err := validateSealedOverlayInvariants(plan, []contract.ResolvedScene{{ID: "scene-1", DurationUS: 20_000_000}}); err != nil {
		t.Fatalf("frame-aligned date schedule failed the final seal: %v", err)
	}
}

func TestApplyPayloadOverlayStyleStylesTextOnlyEntityCard(t *testing.T) {
	canvas := OverlayCanvasSpec{Style: &scriptpkg.OverlayStyleSpec{Color: []float64{1, 1, 1, 1}}}
	items := []capmodel.OverlayItem{{
		ID: "entity-name", Kind: "entity_card", Text: "Francesco Totti",
		Params: map[string]any{},
	}}
	ApplyPayloadOverlayStyleToItems(items, canvas)
	if got := items[0].Params["fill"]; got != "#FFFFFF" {
		t.Fatalf("text-only entity card did not receive run fill: %v", got)
	}
	if got := items[0].Style["fill"]; got != "#FFFFFF" {
		t.Fatalf("text-only entity card effective style fill=%v", got)
	}
}

func TestApplyPayloadOverlayStyleStylesTextOnlyEntityCardInChain(t *testing.T) {
	canvas := OverlayCanvasSpec{Style: &scriptpkg.OverlayStyleSpec{FontFamily: "inter"}}
	item := capmodel.OverlayItem{ID: "chain", Kind: capmodel.KindMixedChain, TemplateID: capmodel.TemplateMixedChain}
	item.SetChainSegments([]capmodel.ChainSegment{
		{Kind: "entity_card", Text: "Maurizio Costanzo", EntityID: "person-1"},
		{Kind: "lower_third", Text: "Maria De Filippi\ngiornalista"},
	})
	items := []capmodel.OverlayItem{item}

	ApplyPayloadOverlayStyleToItems(items, canvas)

	segments, ok := items[0].Segments()
	if !ok || len(segments) != 2 {
		t.Fatalf("chain segments = %#v, want entity card and lower third", segments)
	}
	for i, segment := range segments {
		if got := segment.Params["font_family"]; got != "inter" {
			t.Fatalf("text-only editorial segment %d (%s) font_family = %v, want inter", i, segment.Kind, got)
		}
	}
}

func TestApplyPayloadOverlayStyleProjectsImageFrameOntoChainSegment(t *testing.T) {
	radius := 14.0
	canvas := OverlayCanvasSpec{Style: &scriptpkg.OverlayStyleSpec{
		Image: &scriptpkg.OverlayImageStyleSpec{Radius: &radius},
	}}
	item := capmodel.OverlayItem{ID: "image-chain", Kind: capmodel.KindMixedChain, TemplateID: capmodel.TemplateMixedChain}
	item.SetChainSegments([]capmodel.ChainSegment{{
		Kind: "image", AssetID: "asset-01",
		Frame: &capmodel.OverlayItemFrame{Stroke: &capmodel.OverlayItemFrameStroke{WidthPX: 2, Color: "#222222"}},
	}})
	items := []capmodel.OverlayItem{item}

	ApplyPayloadOverlayStyleToItems(items, canvas)

	segments, ok := items[0].Segments()
	if !ok || len(segments) != 1 {
		t.Fatalf("chain segments = %#v, want one image segment", segments)
	}
	frame := segments[0].Frame
	if frame == nil || frame.ClipRadiusPX != radius {
		t.Fatalf("chain image frame = %#v, want clip radius %v", frame, radius)
	}
	if frame.Stroke == nil || frame.Stroke.WidthPX != 2 || frame.Stroke.Color != "#222222" {
		t.Fatalf("planner stroke was not preserved while applying run style: %#v", frame)
	}
}

// The caption family travels on its own wire field, so a run-level font that
// only reached params would leave every name under a portrait on the planner
// preset while the rest of the video followed the payload.
func TestApplyPayloadOverlayStyleProjectsRunFontOntoCaptions(t *testing.T) {
	canvas := OverlayCanvasSpec{Style: &scriptpkg.OverlayStyleSpec{FontFamily: "poppins"}}
	items := []capmodel.OverlayItem{
		{
			ID: "captioned", Kind: "entity_image", EntityCaption: "Al Bano",
			CaptionFontFamily: "playfair_display_italic",
			AssetRefs:         []capmodel.OverlayAssetRef{{AssetID: "asset-portrait"}},
		},
		{
			ID: "uncaptioned", Kind: "entity_image",
			CaptionFontFamily: "playfair_display_italic",
			AssetRefs:         []capmodel.OverlayAssetRef{{AssetID: "asset-portrait-2"}},
		},
	}
	chain := capmodel.OverlayItem{ID: "chain", Kind: capmodel.KindMixedChain, TemplateID: capmodel.TemplateMixedChain}
	chain.SetChainSegments([]capmodel.ChainSegment{
		{Kind: "entity_image", EntityCaption: "Romina Power", CaptionFontFamily: "playfair_display_italic", AssetID: "asset-portrait-3"},
	})
	items = append(items, chain)

	ApplyPayloadOverlayStyleToItems(items, canvas)

	if got := items[0].CaptionFontFamily; got != "poppins" {
		t.Fatalf("captioned item caption family = %q, want the run-level poppins", got)
	}
	if got := items[1].CaptionFontFamily; got != "playfair_display_italic" {
		t.Fatalf("an uncaptioned item must keep its family, got %q", got)
	}
	segments, ok := items[2].Segments()
	if !ok || len(segments) != 1 {
		t.Fatalf("chain segments = %#v, want one", segments)
	}
	if got := segments[0].CaptionFontFamily; got != "poppins" {
		t.Fatalf("chain segment caption family = %q, want the run-level poppins", got)
	}
	if got := items[2].CaptionFontFamily; got != "poppins" {
		t.Fatalf("chain container caption family = %q, want the run-level poppins", got)
	}

	// A payload that chooses no family must not invent one.
	kept := []capmodel.OverlayItem{{ID: "kept", Kind: "entity_image", EntityCaption: "Yari", CaptionFontFamily: "playfair_display_italic"}}
	ApplyPayloadOverlayStyleToItems(kept, OverlayCanvasSpec{Style: &scriptpkg.OverlayStyleSpec{Color: []float64{1, 1, 1, 1}}})
	if got := kept[0].CaptionFontFamily; got != "playfair_display_italic" {
		t.Fatalf("caption family rewritten without a run-level choice: %q", got)
	}
}

func TestDedupeReanchoredPhrasePlanItemsKeepsChapterBulletAcrossScenes(t *testing.T) {
	plan := &capmodel.OverlayPlan{Items: []capmodel.OverlayItem{
		{
			ID: "extracted-phrase", SceneID: "scene-02", Kind: "text_phrase",
			TemplateID: "IMPORTANT_PHRASE", StartUS: 125_058_000, DurationUS: 4_781_000,
			Text:   "Una delle clip porta la conversazione fuori dal terreno delle accuse e dentro quello del calcio.",
			Params: map[string]any{"priority": 0.95},
		},
		{
			ID: "chapter-bullet", SceneID: "scene-02", Kind: "text_phrase",
			TemplateID: "IMPORTANT_PHRASE", StartUS: 125_058_000, DurationUS: 4_781_000,
			Text:   "Una delle clip porta la conversazione fuori dal terreno delle accuse e dentro quello del calcio.",
			Params: map[string]any{"editorial_role": "chapter_bullet", "priority": 0.98},
		},
		{
			ID: "later-repeat", SceneID: "scene-03", Kind: "text_phrase",
			TemplateID: "IMPORTANT_PHRASE", StartUS: 140_000_000, DurationUS: 2_000_000,
			Text:   "Una delle clip porta la conversazione fuori dal terreno delle accuse e dentro quello del calcio.",
			Params: map[string]any{},
		},
	}}

	dedupeReanchoredPhrasePlanItems(plan)
	if len(plan.Items) != 1 {
		t.Fatalf("expected one global editorial occurrence, got %d items", len(plan.Items))
	}
	if plan.Items[0].ID != "chapter-bullet" {
		t.Fatalf("unexpected phrase survivor: %q", plan.Items[0].ID)
	}
}

func TestKeepFirstEntityImageHonorsPerSceneScope(t *testing.T) {
	items := []capmodel.OverlayItem{
		{ID: "belen-scene-a-first", SceneID: "scene-a", Kind: string(capmodel.KindEntityImage), EntityCaption: "Belén Rodríguez", StartMs: 100},
		{ID: "belen-scene-a-duplicate", SceneID: "scene-a", Kind: string(capmodel.KindEntityImage), EntityCaption: "Belén Rodríguez", StartMs: 200},
		{ID: "belen-scene-b", SceneID: "scene-b", Kind: string(capmodel.KindEntityImage), EntityCaption: "Belén Rodríguez", StartMs: 300},
		{ID: "stefano-scene-a", SceneID: "scene-a", Kind: string(capmodel.KindEntityImage), EntityCaption: "Stefano De Martino", StartMs: 400},
	}

	perScene := &capmodel.OverlayPlan{Items: append([]capmodel.OverlayItem(nil), items...)}
	keepFirstEntityImage(perScene, overlayPlanImageOptions{PerSceneEntityCards: true})
	if len(perScene.Items) != 3 {
		t.Fatalf("per-scene image count = %d, want 3: %+v", len(perScene.Items), perScene.Items)
	}
	for _, item := range perScene.Items {
		if item.ID == "belen-scene-a-duplicate" {
			t.Fatal("duplicate image for the same entity in one scene was retained")
		}
	}

	entityScope := &capmodel.OverlayPlan{Items: append([]capmodel.OverlayItem(nil), items...)}
	keepFirstEntityImage(entityScope)
	if len(entityScope.Items) != 2 {
		t.Fatalf("entity-scope image count = %d, want one per entity: %+v", len(entityScope.Items), entityScope.Items)
	}
}

func TestKeepFirstEntityImageUsesCanonicalIdentityAndDropsRepeatedAsset(t *testing.T) {
	items := []capmodel.OverlayItem{
		{ID: "totti-first", SceneID: "scene-a", Kind: string(capmodel.KindEntityImage), EntityID: "person:francesco-totti", EntityCaption: "Francesco Totti", AssetRefs: []capmodel.OverlayAssetRef{{AssetID: "portrait-a", SHA256: "aaa"}}, StartMs: 100},
		{ID: "totti-alias", SceneID: "scene-b", Kind: string(capmodel.KindEntityImage), EntityID: "person:francesco-totti", EntityCaption: "Totti", AssetRefs: []capmodel.OverlayAssetRef{{AssetID: "portrait-b", SHA256: "bbb"}}, StartMs: 200},
		{ID: "other-same-photo", SceneID: "scene-c", Kind: string(capmodel.KindEntityImage), EntityID: "person:other", EntityCaption: "Another person", AssetRefs: []capmodel.OverlayAssetRef{{AssetID: "portrait-copy", SHA256: "aaa"}}, StartMs: 300},
	}
	plan := &capmodel.OverlayPlan{Items: items}
	keepFirstEntityImage(plan)
	if len(plan.Items) != 1 || plan.Items[0].ID != "totti-first" {
		t.Fatalf("entity images = %+v, want the first canonical person/image occurrence only", plan.Items)
	}
}

func TestDedupeReanchoredPhrasePlanItemsDropsPhraseDuplicatedInsideChain(t *testing.T) {
	chain := capmodel.OverlayItem{
		ID: "phrase-chain", SceneID: "scene-02", Kind: capmodel.KindMixedChain,
		TemplateID: capmodel.TemplateMixedChain, StartUS: 10_000_000, DurationUS: 5_000_000,
	}
	chain.SetChainSegments([]capmodel.ChainSegment{{
		Kind: "text_phrase", TemplateID: "IMPORTANT_PHRASE", Text: "Prime Video Sport",
		StartUS: 10_000_000, DurationUS: 2_500_000,
	}})
	plan := &capmodel.OverlayPlan{Items: []capmodel.OverlayItem{
		chain,
		{
			ID: "standalone-duplicate", SceneID: "scene-03", Kind: "text_phrase",
			TemplateID: "IMPORTANT_PHRASE", StartUS: 10_000_000, DurationUS: 2_500_000,
			Text: "Prime Video Sport", Params: map[string]any{},
		},
	}}

	dedupeReanchoredPhrasePlanItems(plan)
	if len(plan.Items) != 1 || plan.Items[0].ID != "phrase-chain__text_phrase" || plan.Items[0].Kind != "text_phrase" || plan.Items[0].Text != "Prime Video Sport" {
		t.Fatalf("expected the surviving phrase to be promoted from its chain, got %#v", plan.Items)
	}
}

func TestDedupeReanchoredPhrasePlanItemsDropsRepeatedPhraseLeavesInsideChain(t *testing.T) {
	chain := capmodel.OverlayItem{
		ID: "phrase-chain", SceneID: "scene-02", Kind: capmodel.KindMixedChain,
		TemplateID: capmodel.TemplateMixedChain, StartUS: 10_000_000, DurationUS: 8_000_000,
	}
	chain.SetChainSegments([]capmodel.ChainSegment{
		{Kind: "text_phrase", TemplateID: "IMPORTANT_PHRASE", Text: "Una nuova vita", StartUS: 10_000_000, DurationUS: 2_000_000},
		{Kind: "image", TemplateID: "IMAGE_OVERLAY", AssetID: "noemi", StartUS: 12_000_000, DurationUS: 2_000_000},
		{Kind: "text_phrase", TemplateID: "IMPORTANT_PHRASE", Text: "Una nuova vita", StartUS: 14_000_000, DurationUS: 2_000_000},
	})
	plan := &capmodel.OverlayPlan{Items: []capmodel.OverlayItem{chain}}

	dedupeReanchoredPhrasePlanItems(plan)
	segments, ok := plan.Items[0].Segments()
	if !ok {
		t.Fatal("expected chain segments to remain readable")
	}
	if len(segments) != 2 || segments[0].Text != "Una nuova vita" || segments[1].AssetID != "noemi" {
		t.Fatalf("chain segments = %+v, want first phrase and intervening image only", segments)
	}
}

func TestDedupeReanchoredPhrasePlanItemsDropsRepeatedPhraseAcrossChains(t *testing.T) {
	first := capmodel.OverlayItem{
		ID: "first-chain", SceneID: "scene-01", Kind: capmodel.KindMixedChain,
		TemplateID: capmodel.TemplateMixedChain, StartUS: 1_000_000, DurationUS: 4_000_000,
	}
	first.SetChainSegments([]capmodel.ChainSegment{{
		Kind: "text_phrase", TemplateID: "IMPORTANT_PHRASE", Text: "La storia continua",
		StartUS: 1_000_000, DurationUS: 2_000_000,
	}})
	second := capmodel.OverlayItem{
		ID: "second-chain", SceneID: "scene-02", Kind: capmodel.KindMixedChain,
		TemplateID: capmodel.TemplateMixedChain, StartUS: 8_000_000, DurationUS: 4_000_000,
	}
	second.SetChainSegments([]capmodel.ChainSegment{
		{Kind: "image", TemplateID: "IMAGE_OVERLAY", AssetID: "totti", StartUS: 8_000_000, DurationUS: 2_000_000},
		{Kind: "text_phrase", TemplateID: "IMPORTANT_PHRASE", Text: "La storia continua", StartUS: 10_000_000, DurationUS: 2_000_000},
	})
	plan := &capmodel.OverlayPlan{Items: []capmodel.OverlayItem{first, second}}

	dedupeReanchoredPhrasePlanItems(plan)
	if len(plan.Items) != 2 {
		t.Fatalf("items = %+v, want both chains because the second still contains its image", plan.Items)
	}
	_, ok := plan.Items[1].Segments()
	if ok || plan.Items[1].Kind != "image" || len(plan.Items[1].AssetRefs) != 1 || plan.Items[1].AssetRefs[0].AssetID != "totti" {
		t.Fatalf("second chain survivor = %+v, want the image promoted to standalone", plan.Items[1])
	}
}

func TestDropDuplicatedNumericFactsRemovesYearRepeatedInDateChain(t *testing.T) {
	chain := capmodel.OverlayItem{
		ID: "date-chain", SceneID: "scene-08", Kind: capmodel.KindMixedChain,
		TemplateID: capmodel.TemplateMixedChain, StartUS: 498_444_000, DurationUS: 5_001_000,
	}
	chain.SetChainSegments([]capmodel.ChainSegment{
		{Kind: "number", TemplateID: timelineDateCardTemplate, Text: "September 2022", StartUS: 498_444_000, DurationUS: 5_001_000},
		{Kind: "number", TemplateID: metricStatCardTemplate, Text: "2022", StartUS: 498_444_000, DurationUS: 5_001_000},
	})

	items := dropDuplicatedNumericFacts([]capmodel.OverlayItem{chain})
	if len(items) != 1 || items[0].Kind != "number" || items[0].Text != "September 2022" {
		t.Fatalf("items = %+v, want one standalone date card after removing its duplicate year", items)
	}
}

func TestSerializeExactWindowMixedChainSegmentsKeepsBothLeavesSequential(t *testing.T) {
	chain := capmodel.OverlayItem{
		ID: "date-chain", SceneID: "story-18", Kind: capmodel.KindMixedChain,
		TemplateID: capmodel.TemplateMixedChain, StartUS: 1_071_416_000, DurationUS: 5_001_000,
	}
	chain.SetChainSegments([]capmodel.ChainSegment{
		{Kind: "static", Text: "novembre 2026", StartUS: 1_071_416_000, DurationUS: 5_001_000},
		{Kind: "static", Text: "Non sono più soltanto la fidanzata", StartUS: 1_071_416_000, DurationUS: 5_001_000},
	})

	serializeExactWindowMixedChainSegments([]capmodel.OverlayItem{chain}, 24, 1)
	segments, ok := chain.Segments()
	if !ok || len(segments) != 2 {
		t.Fatalf("segments = %#v, want both leaves preserved", segments)
	}
	if segments[0].StartUS != 1_071_416_000 || segments[0].DurationUS != 2_479_667 ||
		segments[1].StartUS != segments[0].StartUS+segments[0].DurationUS+41_667 || segments[1].DurationUS != 2_479_666 {
		t.Fatalf("segments = %#v, want adjacent half-windows preserving the original 5.001s extent", segments)
	}
}

func TestResolveReanchoredPhraseOverlapsSerializesSinglePhraseChain(t *testing.T) {
	chain := capmodel.OverlayItem{
		ID: "phrase-chain", SceneID: "story-03", Kind: capmodel.KindPhraseChain,
		TemplateID: capmodel.TemplatePhraseChain, StartUS: 0, DurationUS: 5_001_000,
	}
	chain.SetChainSegments([]capmodel.ChainSegment{
		{Kind: "text_phrase", TemplateID: "IMPORTANT_PHRASE", Text: "La carriera non offre soltanto immagini di gol", StartUS: 0, DurationUS: 5_001_000},
		{Kind: "text_phrase", TemplateID: "IMPORTANT_PHRASE", Text: "Offre una trama già pronta", StartUS: 0, DurationUS: 5_001_000},
	})
	plan := &capmodel.OverlayPlan{FPSNum: 24, FPSDen: 1, Items: []capmodel.OverlayItem{chain}}

	resolveReanchoredPhraseOverlaps(plan)

	if len(plan.Items) != 1 {
		t.Fatalf("items = %d, want the single phrase chain preserved", len(plan.Items))
	}
	segments, ok := plan.Items[0].Segments()
	if !ok || len(segments) != 2 {
		t.Fatalf("segments = %#v, want both phrase leaves", segments)
	}
	if segments[0].StartUS != 0 || segments[0].DurationUS != 2_479_667 ||
		segments[1].StartUS != segments[0].StartUS+segments[0].DurationUS+41_667 || segments[1].DurationUS != 2_479_666 {
		t.Fatalf("segments = %#v, want disjoint frame-aligned windows in the original extent", segments)
	}
}

func TestResolveReanchoredPhraseOverlapsKeepsEditorialWinnersAndFitsDateTail(t *testing.T) {
	plan := &capmodel.OverlayPlan{Intake: &capmodel.OverlayPlanIntake{}, Items: []capmodel.OverlayItem{
		{ID: "title", SceneID: "scene-01", Kind: "text_phrase", TemplateID: "IMPORTANT_PHRASE", StartUS: 0, DurationUS: 1_300_000, Text: "Una distinzione", Params: map[string]any{"editorial_role": "scene_title", "priority": 1.0}},
		{ID: "phrase", SceneID: "scene-01", Kind: "text_phrase", TemplateID: "IMPORTANT_PHRASE", StartUS: 0, DurationUS: 2_300_000, Text: "La risposta comincia da una distinzione semplice", Params: map[string]any{"priority": 0.87}},
		{ID: "date", SceneID: "scene-04", Kind: "number", TemplateID: "TIMELINE_DATE_CARD", StartUS: 5_000_000, DurationUS: 5_000_000, Text: "13 settembre"},
		{ID: "bullet", SceneID: "scene-04", Kind: "text_phrase", TemplateID: "IMPORTANT_PHRASE", StartUS: 9_600_000, DurationUS: 5_800_000, Text: "Sono informazioni attribuite ai servizi RaiPlay", Params: map[string]any{"editorial_role": "chapter_bullet", "priority": 0.98}},
		{ID: "nested-phrase", SceneID: "scene-04", Kind: "text_phrase", TemplateID: "IMPORTANT_PHRASE", StartUS: 11_000_000, DurationUS: 2_800_000, Text: "attribuite ai servizi RaiPlay", Params: map[string]any{"priority": 0.91}},
	}}

	resolveReanchoredPhraseOverlaps(plan)

	if len(plan.Items) != 3 {
		t.Fatalf("items=%d, want title, trimmed date and chapter bullet", len(plan.Items))
	}
	if plan.Items[0].ID != "title" || plan.Items[1].ID != "date" || plan.Items[2].ID != "bullet" {
		t.Fatalf("unexpected survivors: %#v", []string{plan.Items[0].ID, plan.Items[1].ID, plan.Items[2].ID})
	}
	if got := plan.Items[1].DurationUS; got != 4_600_000 {
		t.Fatalf("trimmed date duration=%d, want 4600000", got)
	}
	for i, item := range plan.Items {
		for j := i + 1; j < len(plan.Items); j++ {
			other := plan.Items[j]
			if item.StartUSValue() < other.EndUSValue() && other.StartUSValue() < item.EndUSValue() {
				t.Fatalf("survivors overlap: %s and %s", item.ID, other.ID)
			}
		}
	}
	if got := plan.Intake.DroppedByReason["reanchored_overlap"]; got != 2 {
		t.Fatalf("reanchored_overlap drops=%d, want 2", got)
	}
}

func TestResolveReanchoredPhraseOverlapsPreservesMapUnderText(t *testing.T) {
	plan := &capmodel.OverlayPlan{Intake: &capmodel.OverlayPlanIntake{}, Items: []capmodel.OverlayItem{
		{ID: "map", SceneID: "scene-01", Kind: "map", StartUS: 0, DurationUS: 8_000_000},
		{ID: "title", SceneID: "scene-01", Kind: "text_phrase", TemplateID: "IMPORTANT_PHRASE", StartUS: 0, DurationUS: 2_000_000, Text: "Brooklyn beginnings", Params: map[string]any{"editorial_role": "chapter_title"}},
	}}

	resolveReanchoredPhraseOverlaps(plan)

	if len(plan.Items) != 2 {
		t.Fatalf("items=%d, want map and title to coexist", len(plan.Items))
	}
	if plan.Intake.DroppedByReason["reanchored_overlap"] != 0 {
		t.Fatalf("reanchored overlap drops=%d, want 0", plan.Intake.DroppedByReason["reanchored_overlap"])
	}
}

func TestResolveReanchoredPhraseOverlapsPreservesDateBeforeAdjacentMetricCards(t *testing.T) {
	plan := &capmodel.OverlayPlan{Intake: &capmodel.OverlayPlanIntake{}, Items: []capmodel.OverlayItem{
		{ID: "date", SceneID: "scene-01", Kind: "number", TemplateID: "TIMELINE_DATE_CARD", StartUS: 1_000_000, DurationUS: 5_000_000, Text: "June 28"},
		{ID: "metric", SceneID: "scene-01", Kind: "number", TemplateID: "METRIC_STAT_CARD", StartUS: 3_000_000, DurationUS: 2_000_000, Text: "29"},
	}}
	resolveReanchoredPhraseOverlaps(plan)
	if len(plan.Items) != 2 {
		t.Fatalf("survivors=%d, want both numeric cards", len(plan.Items))
	}
	if got := plan.Items[0].DurationUS; got != 5_000_000 {
		t.Fatalf("date duration=%d, want readable 5000000", got)
	}
	if got := plan.Items[1].StartUSValue(); got != plan.Items[0].EndUSValue() {
		t.Fatalf("metric start=%d, want serialized after date at %d", got, plan.Items[0].EndUSValue())
	}
}

func TestResolveReanchoredPhraseOverlapsDropsMetricNestedInDate(t *testing.T) {
	plan := &capmodel.OverlayPlan{Items: []capmodel.OverlayItem{
		{ID: "date", SceneID: "scene-01", Kind: "number", TemplateID: "TIMELINE_DATE_CARD", StartUS: 1_000_000, DurationUS: 5_000_000, Text: "June 28"},
		{ID: "metric", SceneID: "scene-01", Kind: "number", TemplateID: "METRIC_STAT_CARD", StartUS: 2_000_000, DurationUS: 2_000_000, Text: "28"},
	}}
	resolveReanchoredPhraseOverlaps(plan)
	if len(plan.Items) != 1 || plan.Items[0].ID != "date" {
		t.Fatalf("items=%#v, want only the enclosing date", plan.Items)
	}
}

// A fixed intro longer than five words used to keep the short-phrase typewriter
// motion and failed the renderer at 85%. It must take a certified long-phrase
// motion and carry the matching phrase_family.
func TestAppendFixedIntroHookUsesLongPhraseMotionForLongDisplayText(t *testing.T) {
	plan := &capmodel.OverlayPlan{}
	result := &contract.GenerateResult{Scenes: []contract.Scene{
		{ID: "scene-intro", Role: scriptpkg.SceneRoleOpening, ExecutionMode: scriptpkg.SceneExecutionFixedMedia, DurationUS: 5_000_000,
			Text: map[contract.Language]string{"it": "Questa introduzione contiene davvero troppe parole"}},
	}}

	appendFixedIntroHook(plan, result, "it", OverlayCanvasSpec{})

	if len(plan.Items) != 1 {
		t.Fatalf("hook count=%d, want 1", len(plan.Items))
	}
	hook := plan.Items[0]
	if got := hook.Params["phrase_family"]; got != "long_phrase" {
		t.Fatalf("phrase_family=%v, want long_phrase", got)
	}
	long := capabilityoverlay.LongPhraseMotions()
	found := false
	for _, id := range long {
		if hook.MotionID == id {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("motion=%q is not in the certified long-phrase pool %v", hook.MotionID, long)
	}
}

// With the phrases category disabled, a fixed intro must not add an automatic
// hook: the caller asked for zero overlays, while subtitles are a separate
// burn-in layer and remain untouched.
func TestAppendFixedIntroHookSkipsWhenPhrasesDisabled(t *testing.T) {
	plan := &capmodel.OverlayPlan{}
	result := &contract.GenerateResult{Scenes: []contract.Scene{
		{ID: "scene-intro", Role: scriptpkg.SceneRoleOpening, ExecutionMode: scriptpkg.SceneExecutionFixedMedia, DurationUS: 5_000_000,
			Text: map[contract.Language]string{"it": "Accuse, repliche, fonti"}},
	}}
	canvas := OverlayCanvasSpec{OverlayCategories: map[scriptpkg.OverlayCategory]scriptpkg.Toggle{
		scriptpkg.OverlayCategoryPhrases: scriptpkg.ToggleDisabled,
	}}

	appendFixedIntroHook(plan, result, "it", canvas)

	if len(plan.Items) != 0 {
		t.Fatalf("hook count=%d, want 0 when phrases are disabled", len(plan.Items))
	}
}

func TestAppendFixedIntroHookUsesOpeningDisplayTextAndThreeSecondWindow(t *testing.T) {
	plan := &capmodel.OverlayPlan{}
	result := &contract.GenerateResult{Scenes: []contract.Scene{
		{ID: "scene-intro", Role: scriptpkg.SceneRoleOpening, ExecutionMode: scriptpkg.SceneExecutionFixedMedia, DurationUS: 5_000_000, Text: map[contract.Language]string{"it": "Accuse, repliche, fonti"}},
		{ID: "scene-outro", Role: scriptpkg.SceneRoleClosing, ExecutionMode: scriptpkg.SceneExecutionFixedMedia, DurationUS: 5_000_000, Text: map[contract.Language]string{"it": "Guarda i prossimi aggiornamenti"}},
	}}

	appendFixedIntroHook(plan, result, "it", OverlayCanvasSpec{})

	if len(plan.Items) != 1 {
		t.Fatalf("hook count=%d, want 1", len(plan.Items))
	}
	hook := plan.Items[0]
	if hook.SceneID != "scene-intro" || hook.Text != "Accuse, repliche, fonti" {
		t.Fatalf("hook=%+v, want intro display text", hook)
	}
	if hook.StartUS != 0 || hook.DurationUS != 3_000_000 || hook.EndMs != 3000 {
		t.Fatalf("hook window start=%d duration=%d end_ms=%d, want [0, 3s]", hook.StartUS, hook.DurationUS, hook.EndMs)
	}
}

func TestDropDateCardsCoveredByPhraseInsideSameChain(t *testing.T) {
	chain := capmodel.OverlayItem{
		ID: "date-phrase-chain", SceneID: "scene-2026", Kind: capmodel.KindMixedChain,
		TemplateID: capmodel.TemplateMixedChain, StartUS: 10_000_000, DurationUS: 9_000_000,
	}
	chain.SetChainSegments([]capmodel.ChainSegment{
		{Kind: "text_phrase", TemplateID: "IMPORTANT_PHRASE", Text: "Nel settembre 2026 Rai parla del libro Oltre", StartUS: 10_000_000, DurationUS: 9_000_000},
		{Kind: "number", TemplateID: timelineDateCardTemplate, Text: "2026", StartUS: 10_200_000, DurationUS: 2_500_000},
		{Kind: "number", TemplateID: timelineDateCardTemplate, Text: "settembre 2026", StartUS: 12_800_000, DurationUS: 2_500_000},
	})

	items := dropDuplicatedNumericFacts([]capmodel.OverlayItem{chain})
	if len(items) != 1 || items[0].Kind != "text_phrase" || items[0].Text != "Nel settembre 2026 Rai parla del libro Oltre" {
		t.Fatalf("items = %+v, want the phrase that already carries the event date", items)
	}
}
