package scriptgeneration

import (
	"testing"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func minuteSpec(wordsPerSegment int, segments int, minMS, maxMS int64) scriptpkg.ScriptSpec {
	out := scriptpkg.ScriptSpec{MinDurationMS: minMS, MaxDurationMS: maxMS}
	for i := 0; i < segments; i++ {
		out.Segments = append(out.Segments, scriptpkg.ScriptSegment{
			ID:          "scene-" + string(rune('a'+i)),
			TargetWords: wordsPerSegment,
		})
	}
	return out
}

// Ticket 07: the estimate must come from words/rate, not from planned
// duration_ms. 5,400 words at 150 wpm is 36 minutes.
func TestEstimateRequestDurationUsesSpeechRate(t *testing.T) {
	spec := minuteSpec(900, 6, 35*60_000, 50*60_000)
	estimate := EstimateRequestDurationForLanguage(spec, nil, nil, "", "")
	if got := estimate.EstimatedMS / 60_000; got != 36 {
		t.Fatalf("estimate = %d minutes, want 36", got)
	}
	if !estimate.WithinRange() {
		t.Fatal("36 minutes is inside the declared 35-50 minute range")
	}

	// +10% speech rate shortens the same text to ~32.7 minutes, below the
	// declared floor: the contract must catch the delivery risk at ingress.
	fast := EstimateRequestDurationForLanguage(spec, nil, nil, "+10%", "")
	if fast.WithinRange() {
		t.Fatalf("estimate at +10%% = %dms must fall below the 35-minute floor", fast.EstimatedMS)
	}
}

// A narrated segment's duration_ms is an editorial window, not audio. The v30
// contexts were 25 words in 46-80 s windows; treating the window as speech
// produced the 38-47 minute estimate that hid a 25-30 minute delivery.
func TestEstimateRequestDurationIgnoresNarratedEditorialWindow(t *testing.T) {
	spec := scriptpkg.ScriptSpec{Segments: []scriptpkg.ScriptSegment{
		{ID: "contesto-01", DurationMS: 80_000, TargetWords: 25},
		{ID: "epilogo-01", DurationMS: 60_000, TargetWords: 150},
	}}
	estimate := EstimateRequestDurationForLanguage(spec, nil, nil, "", "")
	// 25 + 150 words at 150 wpm = 70 s, not the 140 s of planned windows.
	if estimate.EstimatedMS != 70_000 {
		t.Fatalf("estimate = %dms, want 70,000 from words rather than the 140,000ms of windows", estimate.EstimatedMS)
	}
	for _, contributor := range estimate.Contributors {
		if contributor.ID == "contesto-01" && contributor.DurationMS != 10_000 {
			t.Fatalf("contesto contribution = %dms, want the 25-word speech estimate 10,000ms", contributor.DurationMS)
		}
	}
}

func TestEstimateRequestDurationCountsFixedWindows(t *testing.T) {
	spec := scriptpkg.ScriptSpec{
		MinDurationMS: 60_000,
		Segments: []scriptpkg.ScriptSegment{
			{ID: "cut-01", NoVoiceover: true, DurationMS: 45_000},
			{ID: "narration", TargetWords: 150}, // 60s at 150 wpm
		},
	}
	estimate := EstimateRequestDurationForLanguage(spec, nil, nil, "", "")
	if estimate.EstimatedMS != 105_000 {
		t.Fatalf("estimate = %dms, want 45,000 + 60,000", estimate.EstimatedMS)
	}
	if !estimate.WithinRange() {
		t.Fatal("105s is above the 60s floor")
	}
	if len(estimate.Contributors) != 2 || estimate.Contributors[0].DurationMS < estimate.Contributors[1].DurationMS {
		t.Fatalf("contributors must be sorted largest first: %+v", estimate.Contributors)
	}
}

func TestEstimateRequestDurationUsesVerbatimText(t *testing.T) {
	long := ""
	for i := 0; i < 300; i++ {
		long += "parola "
	}
	spec := scriptpkg.ScriptSpec{
		MinDurationMS: 130_000,
		Segments: []scriptpkg.ScriptSegment{
			{ID: "verbatim", SourceText: long}, // 300 words = 120s
		},
	}
	estimate := EstimateRequestDurationForLanguage(spec, nil, nil, "", "")
	if estimate.EstimatedMS != 120_000 {
		t.Fatalf("estimate = %dms, want 120,000", estimate.EstimatedMS)
	}
	if estimate.WithinRange() {
		t.Fatal("120s must fail a 130s floor")
	}
}
