package scriptgeneration

import (
	"testing"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func TestSpeechProfilesAreCalibratedFromMeasuredRuns(t *testing.T) {
	italian, ok := SpeechWordsPerMinute("it-IT")
	if !ok || italian < 150 || italian > 175 {
		t.Fatalf("Italian rate = %.2f (ok=%v), want the measured ~159.65 wpm", italian, ok)
	}
	english, ok := SpeechWordsPerMinute("en")
	if !ok || english < 180 || english > 200 {
		t.Fatalf("English rate = %.2f (ok=%v), want the measured ~188.25 wpm", english, ok)
	}
	if _, ok := SpeechWordsPerMinute("xx"); ok {
		t.Fatal("an unmeasured language reported a calibrated profile")
	}
	if rate, ok := SpeechWordsPerMinute("xx"); ok || rate != scriptpkg.DefaultSpeechWordsPerMinute {
		t.Fatalf("unknown language rate = %.2f (ok=%v), want the canonical 150 fallback", rate, ok)
	}
}

func TestLanguageProfileChangesTheEstimate(t *testing.T) {
	spec := minuteSpec(900, 6, 0, 0) // 5,400 words
	italian := EstimateRequestDurationForLanguage(spec, nil, nil, "", "it")
	// 5,400 / 159.65 wpm = 33.8 minutes, not the 36 the 150 wpm constant claims.
	if got := italian.EstimatedMS / 60_000; got != 33 {
		t.Fatalf("Italian estimate = %d minutes, want 33 from the measured rate", got)
	}
	english := EstimateRequestDurationForLanguage(spec, nil, nil, "", "en")
	if got := english.EstimatedMS / 60_000; got != 28 {
		t.Fatalf("English estimate = %d minutes, want 28 from the measured rate", got)
	}
	unmeasured := EstimateRequestDurationForLanguage(spec, nil, nil, "", "zz")
	if got := unmeasured.EstimatedMS / 60_000; got != 36 {
		t.Fatalf("unmeasured language estimate = %d minutes, want the 150 wpm fallback 36", got)
	}
}

// The 2026-12-10 payload used output.tts_rate="1.1x". The old parser only knew
// "+10%", silently estimated at 1.0x, and overestimated the runtime.
func TestSpeechRateMultiplierAcceptsEveryPayloadSpelling(t *testing.T) {
	cases := map[string]float64{
		"":      1.0,
		"1.1x":  1.1,
		"+10%":  1.1,
		"-10%":  0.9,
		"1.1":   1.1,
		"110":   1.1,
		"bogus": 1.0,
	}
	for raw, want := range cases {
		if got := parseSpeechRateMultiplier(raw); got < want-0.0001 || got > want+0.0001 {
			t.Fatalf("parseSpeechRateMultiplier(%q) = %.4f, want %.4f", raw, got, want)
		}
	}
}

func TestEstimateAppliesThePayloadRateMultiplier(t *testing.T) {
	spec := minuteSpec(900, 6, 0, 0)
	neutral := EstimateRequestDurationForLanguage(spec, nil, nil, "", "it")
	fast := EstimateRequestDurationForLanguage(spec, nil, nil, "1.1x", "it")
	if fast.EstimatedMS >= neutral.EstimatedMS {
		t.Fatalf("1.1x estimate %dms is not shorter than neutral %dms", fast.EstimatedMS, neutral.EstimatedMS)
	}
	want := neutral.EstimatedMS * 10 / 11
	if diff := fast.EstimatedMS - want; diff > 100 || diff < -100 {
		t.Fatalf("1.1x estimate = %dms, want ~%dms", fast.EstimatedMS, want)
	}
}
