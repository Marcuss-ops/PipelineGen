package payloadcheck

import (
	"strings"
	"testing"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func contractEnvelope(item scriptpkg.GenerationItemV2) *scriptpkg.GenerationEnvelopeV2 {
	item.ID = "contract"
	return &scriptpkg.GenerationEnvelopeV2{Items: []scriptpkg.GenerationItemV2{item}}
}

// TestSemanticWarningsFlagsNarratedWindowWithoutDurationContract pins the v30
// shape: editorial duration_ms windows with no min/max_duration_ms declared.
// The estimator cannot turn those windows into a runtime, so the operator must
// be told the delivery is unconstrained.
func TestSemanticWarningsFlagsNarratedWindowWithoutDurationContract(t *testing.T) {
	env := contractEnvelope(scriptpkg.GenerationItemV2{
		ScriptParams: scriptpkg.ScriptSpec{Segments: []scriptpkg.ScriptSegment{
			{ID: "contesto-01", DurationMS: 80_000, TargetWords: 25},
		}},
	})
	warnings := SemanticWarnings(env)
	if len(warnings) != 1 || !strings.Contains(warnings[0], "DURATION_CONTRACT_MISSING") {
		t.Fatalf("warnings = %v, want DURATION_CONTRACT_MISSING", warnings)
	}
	if !strings.Contains(warnings[0], "contesto-01") {
		t.Fatalf("warning must name the narrated segment: %s", warnings[0])
	}
}

func TestSemanticWarningsAcceptsDeclaredDurationContract(t *testing.T) {
	env := contractEnvelope(scriptpkg.GenerationItemV2{
		ScriptParams: scriptpkg.ScriptSpec{
			MinDurationMS: 35 * 60_000,
			MaxDurationMS: 50 * 60_000,
			Segments: []scriptpkg.ScriptSegment{
				{ID: "contesto-01", DurationMS: 80_000, TargetWords: 25},
			},
		},
	})
	for _, warning := range SemanticWarnings(env) {
		if strings.Contains(warning, "DURATION_CONTRACT_MISSING") {
			t.Fatalf("declared contract warned: %s", warning)
		}
	}
}

func TestSubmissionErrorsRejectsHalfDeclaredDurationContract(t *testing.T) {
	env := contractEnvelope(scriptpkg.GenerationItemV2{
		ScriptParams: scriptpkg.ScriptSpec{MinDurationMS: 35 * 60_000},
	})
	errs := SubmissionErrors(env)
	if len(errs) != 1 || !strings.Contains(errs[0], "DURATION_CONTRACT_INCOMPLETE") {
		t.Fatalf("errors = %v, want DURATION_CONTRACT_INCOMPLETE", errs)
	}
}

func TestSubmissionErrorsRejectsInvertedDurationContract(t *testing.T) {
	env := contractEnvelope(scriptpkg.GenerationItemV2{
		ScriptParams: scriptpkg.ScriptSpec{MinDurationMS: 50 * 60_000, MaxDurationMS: 35 * 60_000},
	})
	errs := SubmissionErrors(env)
	if len(errs) != 1 || !strings.Contains(errs[0], "DURATION_CONTRACT_IMPOSSIBLE") {
		t.Fatalf("errors = %v, want DURATION_CONTRACT_IMPOSSIBLE", errs)
	}
}

// TestSubmissionErrorsRejectsUnburnableSubtitleFont pins ticket 22 at the only
// boundary that can fail before spend: a typo must not reach the renderer,
// where the same value becomes a mid-run error.
func TestSubmissionErrorsRejectsUnburnableSubtitleFont(t *testing.T) {
	env := contractEnvelope(scriptpkg.GenerationItemV2{
		Output: scriptpkg.OutputSpec{Render: scriptpkg.VideoRenderSpec{Subtitles: &scriptpkg.VideoSubtitlesSpec{
			Enabled: true,
			Style:   &scriptpkg.VideoVisualStyleSpec{Font: "Comic Sans"},
		}}},
	})
	errs := SubmissionErrors(env)
	if len(errs) != 1 || !strings.Contains(errs[0], "SUBTITLE_FONT_NOT_BURNABLE") || !strings.Contains(errs[0], "Comic Sans") {
		t.Fatalf("errors = %v, want SUBTITLE_FONT_NOT_BURNABLE naming the font", errs)
	}
}

func TestSubmissionErrorsAcceptsBurnableSubtitleFonts(t *testing.T) {
	for _, font := range []string{"inter", "Inter_Bold", "playfair_display_italic", "Montserrat", "poppins"} {
		env := contractEnvelope(scriptpkg.GenerationItemV2{
			Output: scriptpkg.OutputSpec{Render: scriptpkg.VideoRenderSpec{Subtitles: &scriptpkg.VideoSubtitlesSpec{
				Enabled: true,
				Style:   &scriptpkg.VideoVisualStyleSpec{Font: font},
			}}},
		})
		if errs := SubmissionErrors(env); len(errs) != 0 {
			t.Fatalf("burnable font %q rejected: %v", font, errs)
		}
	}
}

// TestSubmissionErrorsFailsClosedOnExplicitSceneImagesInStockOnly pins the
// explicit request that cannot be honoured: the image postprocessor is on and
// the planner budget is positive, but stock_only owns the scene visual.
func TestSubmissionErrorsFailsClosedOnExplicitSceneImagesInStockOnly(t *testing.T) {
	env := contractEnvelope(scriptpkg.GenerationItemV2{
		MediaMode:    scriptpkg.MediaModeStockOnly,
		ScriptParams: scriptpkg.ScriptSpec{ImagesPerScene: 2},
		Output:       scriptpkg.OutputSpec{GenerateSceneImages: scriptpkg.ToggleEnabled},
	})
	errs := SubmissionErrors(env)
	if len(errs) != 1 || !strings.Contains(errs[0], "IMAGES_UNAVAILABLE_IN_MEDIA_MODE") || !strings.Contains(errs[0], "stock_only") {
		t.Fatalf("errors = %v, want IMAGES_UNAVAILABLE_IN_MEDIA_MODE", errs)
	}
}

// TestSemanticWarningsFlagsEntityOnlyImagesInStockOnly pins the exact Albano
// payload shape: images enabled plus a budget, no explicit generate_scene_images.
// It stays submittable (entity portraits are a real lane) but the entity-only
// outcome is no longer silent.
func TestSemanticWarningsFlagsEntityOnlyImagesInStockOnly(t *testing.T) {
	env := contractEnvelope(scriptpkg.GenerationItemV2{
		MediaMode:         scriptpkg.MediaModeStockOnly,
		MaxImageOverlays:  12,
		OverlayCategories: map[scriptpkg.OverlayCategory]scriptpkg.Toggle{scriptpkg.OverlayCategoryImages: scriptpkg.ToggleEnabled},
	})
	warnings := SemanticWarnings(env)
	if len(warnings) != 1 || !strings.Contains(warnings[0], "IMAGES_ENTITY_ONLY_IN_MEDIA_MODE") {
		t.Fatalf("warnings = %v, want IMAGES_ENTITY_ONLY_IN_MEDIA_MODE", warnings)
	}
}

func TestSemanticWarningsAcceptsImageCategoryDisabledInStockOnly(t *testing.T) {
	env := contractEnvelope(scriptpkg.GenerationItemV2{
		MediaMode:         scriptpkg.MediaModeStockOnly,
		OverlayCategories: map[scriptpkg.OverlayCategory]scriptpkg.Toggle{scriptpkg.OverlayCategoryImages: scriptpkg.ToggleDisabled},
	})
	for _, warning := range SemanticWarnings(env) {
		if strings.Contains(warning, "IMAGES_ENTITY_ONLY_IN_MEDIA_MODE") {
			t.Fatalf("disabled image category warned: %s", warning)
		}
	}
}
