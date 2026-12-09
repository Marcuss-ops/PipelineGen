package script

import (
	"strings"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func fixedWindowEnvelope(clip media.VisualClip) *scriptpkg.GenerationEnvelopeV2 {
	return &scriptpkg.GenerationEnvelopeV2{Items: []scriptpkg.GenerationItemV2{{
		ID: "doc",
		MediaPlan: media.MediaPlanSpec{Intro: &media.VisualSlotPlan{
			Clips: []media.VisualClip{clip},
		}},
	}}}
}

// TestFixedSectionWindowsIncludeMediaPlanIntro reproduces v8/v9d: a 14s window
// on a 17s clip passed the old overflow-only check and failed after the render.
func TestFixedSectionWindowsIncludeMediaPlanIntro(t *testing.T) {
	env := fixedWindowEnvelope(media.VisualClip{AssetID: "clip", DurationMs: 14_000})
	report := preflightReport{Assets: []assetPreflightCheck{{ClipID: "clip", DurationMS: 17_000, OK: true}}}
	collectFixedSectionWindows(env, &report)
	if len(report.Errors) == 0 || !strings.Contains(report.Errors[0], "CLIP_DURATION_MISMATCH") {
		t.Fatalf("errors = %v, want CLIP_DURATION_MISMATCH", report.Errors)
	}
}

func TestFixedSectionWindowsAcceptExplicitTrimAndZero(t *testing.T) {
	for _, tc := range []struct {
		name string
		clip media.VisualClip
	}{
		{name: "explicit trim", clip: media.VisualClip{AssetID: "clip", StartMs: 10_000, DurationMs: 5_000}},
		{name: "zero means whole clip", clip: media.VisualClip{AssetID: "clip"}},
		{name: "catalog rounding", clip: media.VisualClip{AssetID: "clip", DurationMs: 16_800}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := fixedWindowEnvelope(tc.clip)
			report := preflightReport{Assets: []assetPreflightCheck{{ClipID: "clip", DurationMS: 17_000, OK: true}}}
			collectFixedSectionWindows(env, &report)
			if len(report.Errors) != 0 {
				t.Fatalf("errors = %v, want none", report.Errors)
			}
		})
	}
}
