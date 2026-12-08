package script

import (
	"strings"
	"testing"

	mediadomain "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func editorialSlotReport(finalJob bool, item scriptpkg.GenerationItemV2) preflightReport {
	h := &HandlerGenerate{}
	report := preflightReport{}
	h.collectPreflightEditorialSlots(&scriptpkg.GenerationEnvelopeV2{FinalJob: finalJob, Items: []scriptpkg.GenerationItemV2{item}}, &report)
	return report
}

func editorialClip(asset string) mediadomain.VisualClip {
	return mediadomain.VisualClip{AssetID: asset, DurationMs: 2000, StartMs: 0}
}

func TestPreflightMaterializesIntroClipCount(t *testing.T) {
	report := editorialSlotReport(true, scriptpkg.GenerationItemV2{
		MediaPlan: mediadomain.MediaPlanSpec{Intro: &mediadomain.VisualSlotPlan{
			Mode: mediadomain.VisualSelectionManual, Clips: []mediadomain.VisualClip{editorialClip("intro-1"), editorialClip("intro-2")},
		}},
	})
	if len(report.Errors) != 0 {
		t.Fatalf("valid intro rejected: %v", report.Errors)
	}
	if report.RenderUnits["intro"] != 2 {
		t.Fatalf("render_units = %v, want intro:2", report.RenderUnits)
	}
}

func TestPreflightRejectsUnresolvedIntro(t *testing.T) {
	report := editorialSlotReport(true, scriptpkg.GenerationItemV2{
		MediaPlan: mediadomain.MediaPlanSpec{Intro: &mediadomain.VisualSlotPlan{Mode: mediadomain.VisualSelectionManual}},
	})
	if len(report.Errors) != 1 || !strings.Contains(report.Errors[0], "INTRO_CLIP_UNRESOLVED") {
		t.Fatalf("errors = %v, want INTRO_CLIP_UNRESOLVED", report.Errors)
	}
}

func TestPreflightRejectsUnknownPostSegment(t *testing.T) {
	report := editorialSlotReport(true, scriptpkg.GenerationItemV2{
		ScriptParams: scriptpkg.ScriptSpec{Segments: []scriptpkg.ScriptSegment{{ID: "scene-1"}}},
		MediaPlan: mediadomain.MediaPlanSpec{PostSegments: []mediadomain.PostSegmentVisualPlan{{
			SegmentID: "missing", VisualSlotPlan: mediadomain.VisualSlotPlan{Clips: []mediadomain.VisualClip{editorialClip("coda")}},
		}}},
	})
	if len(report.Errors) != 1 || !strings.Contains(report.Errors[0], "POST_SEGMENT_UNKNOWN") {
		t.Fatalf("errors = %v, want POST_SEGMENT_UNKNOWN", report.Errors)
	}
}

func TestPreflightRejectsEmptyPostSegment(t *testing.T) {
	report := editorialSlotReport(true, scriptpkg.GenerationItemV2{
		ScriptParams: scriptpkg.ScriptSpec{Segments: []scriptpkg.ScriptSegment{{ID: "scene-1"}}},
		MediaPlan: mediadomain.MediaPlanSpec{PostSegments: []mediadomain.PostSegmentVisualPlan{{
			SegmentID: "scene-1",
		}}},
	})
	if len(report.Errors) != 1 || !strings.Contains(report.Errors[0], "POST_SEGMENT_EMPTY") {
		t.Fatalf("errors = %v, want POST_SEGMENT_EMPTY", report.Errors)
	}
}

func TestPreflightWarnsSlotsWithoutFinalJob(t *testing.T) {
	report := editorialSlotReport(false, scriptpkg.GenerationItemV2{
		MediaPlan: mediadomain.MediaPlanSpec{Intro: &mediadomain.VisualSlotPlan{
			Mode: mediadomain.VisualSelectionManual, Clips: []mediadomain.VisualClip{editorialClip("intro-1")},
		}},
	})
	if len(report.Errors) != 0 {
		t.Fatalf("valid non-final payload rejected: %v", report.Errors)
	}
	if len(report.Warnings) != 1 || !strings.Contains(report.Warnings[0], "EDITORIAL_SLOTS_REQUIRE_FINAL_JOB") {
		t.Fatalf("warnings = %v", report.Warnings)
	}
}
