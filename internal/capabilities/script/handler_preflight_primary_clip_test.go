package script

import (
	"strings"
	"testing"

	mediadomain "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func primaryClipEnvelope(finalJob bool, postFirstClip string, postDurationMS int64) *scriptpkg.GenerationEnvelopeV2 {
	segment := scriptpkg.ScriptSegment{
		ID: "chapter-05", Kind: "narration", TargetWords: 140,
		SourceText: strings.TrimSpace(strings.Repeat("word ", 140)),
		ClipIDs:    []string{"long-clip-38s"},
	}
	item := scriptpkg.GenerationItemV2{
		ID:           "item",
		ScriptParams: scriptpkg.ScriptSpec{SourceTextVerbatim: true, Segments: []scriptpkg.ScriptSegment{segment}},
	}
	if postFirstClip != "" {
		item.MediaPlan.PostSegments = []mediadomain.PostSegmentVisualPlan{{
			SegmentID: "chapter-05",
			VisualSlotPlan: mediadomain.VisualSlotPlan{
				Mode:  mediadomain.VisualSelectionManual,
				Clips: []mediadomain.VisualClip{{AssetID: postFirstClip, DurationMs: postDurationMS}},
			},
		}}
	}
	return &scriptpkg.GenerationEnvelopeV2{FinalJob: finalJob, Items: []scriptpkg.GenerationItemV2{item}}
}

// TestPreflightRejectsPrimaryClipShorterThanNarration pins the v18 failure
// class at preflight: a final_job narrated scene whose projected primary clip
// covers less than the narration estimate must be refused before TTS.
func TestPreflightRejectsPrimaryClipShorterThanNarration(t *testing.T) {
	env := primaryClipEnvelope(true, "primary-clip-30s", 30_000)
	report := preflightReport{Assets: []assetPreflightCheck{
		{ClipID: "long-clip-38s", DurationMS: 38_000, OK: true},
		{ClipID: "primary-clip-30s", DurationMS: 30_000, OK: true},
	}}
	collectSceneVisualCoverage(env, &report)
	joined := strings.Join(report.Errors, "\n")
	if !strings.Contains(joined, primaryClipCoverageCode) || !strings.Contains(joined, "chapter-05") {
		t.Fatalf("expected %s for chapter-05, got: %s", primaryClipCoverageCode, joined)
	}
}

// TestPreflightAcceptsPrimaryClipCoveringNarration is the control: a 40 s
// primary clip covers 140 words (~47 s at 180 wpm? no: 140*60000/180=46.7s)
// so use 100 words for the positive case.
func TestPreflightAcceptsPrimaryClipCoveringNarration(t *testing.T) {
	env := primaryClipEnvelope(true, "primary-clip-38s", 38_000)
	seg := &env.Items[0].ScriptParams.Segments[0]
	seg.SourceText = strings.TrimSpace(strings.Repeat("word ", 100))
	seg.TargetWords = 100
	report := preflightReport{Assets: []assetPreflightCheck{
		{ClipID: "long-clip-38s", DurationMS: 38_000, OK: true},
		{ClipID: "primary-clip-38s", DurationMS: 38_000, OK: true},
	}}
	collectSceneVisualCoverage(env, &report)
	if len(report.Errors) != 0 {
		t.Fatalf("covering primary clip rejected: %v", report.Errors)
	}
}

// TestPreflightPrimaryClipCheckOnlyForFinalJob keeps non-final payloads on the
// historical whole-list coverage rule.
func TestPreflightPrimaryClipCheckOnlyForFinalJob(t *testing.T) {
	env := primaryClipEnvelope(false, "primary-clip-30s", 30_000)
	report := preflightReport{Assets: []assetPreflightCheck{
		{ClipID: "long-clip-38s", DurationMS: 38_000, OK: true},
		{ClipID: "primary-clip-30s", DurationMS: 30_000, OK: true},
	}}
	collectSceneVisualCoverage(env, &report)
	for _, e := range report.Errors {
		if strings.Contains(e, primaryClipCoverageCode) {
			t.Fatalf("non-final payload ran the primary-clip gate: %s", e)
		}
	}
}

// TestPreflightRejectsZeroDurationPostSegment pins the v20 failure: the
// final-job builder drops duration_ms=0 coda clips while preflight still
// counted their target, so the run died at COMPILING_AUDIO.
func TestPreflightRejectsZeroDurationPostSegment(t *testing.T) {
	env := primaryClipEnvelope(true, "primary-clip-38s", 0)
	report := preflightReport{}
	(&HandlerGenerate{}).collectPreflightEditorialSlots(env, &report)
	joined := strings.Join(report.Errors, "\n")
	if !strings.Contains(joined, "POST_SEGMENT_DURATION_REQUIRED") {
		t.Fatalf("expected POST_SEGMENT_DURATION_REQUIRED, got: %s", joined)
	}
}
