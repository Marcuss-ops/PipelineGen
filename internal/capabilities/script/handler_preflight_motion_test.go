package script

import (
	"strings"
	"testing"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func motionPreflightReport(item scriptpkg.GenerationItemV2) preflightReport {
	h := &HandlerGenerate{}
	report := preflightReport{}
	h.collectPreflightMotions(&scriptpkg.GenerationEnvelopeV2{Items: []scriptpkg.GenerationItemV2{item}}, &report)
	return report
}

func TestPreflightRejectsUnsupportedExplicitMotion(t *testing.T) {
	report := motionPreflightReport(scriptpkg.GenerationItemV2{
		ID: "item-1", ShortPhraseMotion: "image_border_draw_in",
	})
	if len(report.Errors) != 1 || !strings.Contains(report.Errors[0], "MOTION_VULKAN_UNSUPPORTED") {
		t.Fatalf("errors = %v, want one MOTION_VULKAN_UNSUPPORTED", report.Errors)
	}
	if !strings.Contains(report.Errors[0], "shape_repeater_0") {
		t.Fatalf("error does not name the missing node: %s", report.Errors[0])
	}
}

func TestPreflightFiltersUnsupportedAutomaticMotion(t *testing.T) {
	report := motionPreflightReport(scriptpkg.GenerationItemV2{
		ID:           "item-1",
		ImageMotions: []string{"image_corner_bloom", "image_focus_push"},
	})
	if len(report.Errors) != 0 {
		t.Fatalf("a mixed pool was rejected instead of filtered: %v", report.Errors)
	}
	if len(report.AutomaticMotionsExcluded) != 1 || report.AutomaticMotionsExcluded[0] != "image_corner_bloom" {
		t.Fatalf("excluded = %v, want image_corner_bloom", report.AutomaticMotionsExcluded)
	}
	if len(report.Warnings) != 1 || !strings.Contains(report.Warnings[0], "ellipse") {
		t.Fatalf("warnings = %v, want the missing ellipse node", report.Warnings)
	}
}

func TestPreflightRejectsEmptyMotionPool(t *testing.T) {
	report := motionPreflightReport(scriptpkg.GenerationItemV2{
		ID:           "item-1",
		ImageMotions: []string{"image_border_draw_in", "image_corner_bloom"},
	})
	found := false
	for _, message := range report.Errors {
		if strings.Contains(message, "MOTION_POOL_EMPTY") {
			found = true
		}
	}
	if !found {
		t.Fatalf("errors = %v, want MOTION_POOL_EMPTY", report.Errors)
	}
}

func TestPreflightAllowsSupportedMotion(t *testing.T) {
	report := motionPreflightReport(scriptpkg.GenerationItemV2{
		ID: "item-1", ShortPhraseMotion: "apple_phrase_v2", ImageMotions: []string{"image_focus_push"},
	})
	if len(report.Errors) != 0 || len(report.Warnings) != 0 {
		t.Fatalf("supported motions produced %v / %v", report.Errors, report.Warnings)
	}
}

func TestPreflightRejectsUnsupportedDirectiveMotion(t *testing.T) {
	report := motionPreflightReport(scriptpkg.GenerationItemV2{
		ID: "item-1",
		AnimationDirectives: []scriptpkg.AnimationDirective{
			{MotionID: "image_corner_bloom"},
		},
	})
	if len(report.Errors) != 1 || !strings.Contains(report.Errors[0], "image_corner_bloom") {
		t.Fatalf("errors = %v, want the directive motion refused", report.Errors)
	}
}
