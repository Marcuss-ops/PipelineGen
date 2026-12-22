package editorialvariety

import "testing"

func TestAnalyzeSauceLikeSeries(t *testing.T) {
	// 33 distinct clips, one of them repeated six times 10 seconds apart.
	appearances := make([]Appearance, 0, 38)
	for i := 0; i < 32; i++ {
		appearances = append(appearances, Appearance{ClipID: string(rune('a' + i)), StartUS: int64(i) * 60_000_000})
	}
	for i := 0; i < 6; i++ {
		appearances = append(appearances, Appearance{ClipID: "shared", StartUS: int64(i) * 10_000_000})
	}
	prior := make([]string, 0, 33)
	for i := 0; i < 33; i++ {
		prior = append(prior, string(rune('a'+i)))
	}
	r := Analyze(appearances, prior, DefaultLimits())
	if r.UniqueClips != 33 || r.MaxReuseCount != 6 {
		t.Fatalf("metrics = %+v", r)
	}
	codes := map[string]bool{}
	for _, w := range r.Warnings {
		codes[w.Code] = true
	}
	for _, want := range []string{"REUSE_TOO_CLOSE", "REUSE_COUNT_HIGH", "CROSS_EPISODE_OVERLAP_HIGH"} {
		if !codes[want] {
			t.Errorf("missing warning %s in %+v", want, r.Warnings)
		}
	}
}

func TestAnalyzeCleanPlanHasNoWarnings(t *testing.T) {
	appearances := []Appearance{
		{ClipID: "a", StartUS: 0},
		{ClipID: "b", StartUS: 60_000_000},
		{ClipID: "a", StartUS: 120_000_000},
	}
	r := Analyze(appearances, nil, DefaultLimits())
	if len(r.Warnings) != 0 || r.MinDistanceUS != 120_000_000 {
		t.Fatalf("clean plan = %+v", r)
	}
}
