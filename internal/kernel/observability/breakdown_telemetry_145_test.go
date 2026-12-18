package observability

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// TestBreakdownGoldenTrace145 pins the ticket-#145 acceptance trace:
//
//	TTS 25s, localized render 30m (independent sibling), audio 2m (overlapping),
//	final job 3m.
//
// The report must show voiceover=25s, localized_render=30m, audio_compile=2m,
// and the breakdown must count the overlapping wall ONCE (union), never sum
// sibling durations into attributed wall.
func TestBreakdownGoldenTrace145(t *testing.T) {
	base := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)
	mk := func(name string, startS, endS int64, independent bool) StageReport {
		return StageReport{
			ObservationID: name,
			Name:          name,
			Status:        StageStatusCompleted,
			Independent:   independent,
			StartedAt:     base.Add(time.Duration(startS) * time.Second),
			FinishedAt:    base.Add(time.Duration(endS) * time.Second),
			DurationMs:    (endS - startS) * 1000,
			Attempts:      1,
		}
	}
	report := RunReport{
		RunID: "run-golden-145", JobID: "job-145", AttemptID: "attempt-145",
		Status:     StatusSucceeded,
		StartedAt:  base,
		FinishedAt: base.Add(33*time.Minute + 5*time.Second),
		WallTimeMs: int64((33*time.Minute + 5*time.Second) / time.Millisecond),
		Stages: []StageReport{
			mk(string(StageRunVoiceover), 0, 25, false),
			// Render starts after first scene TTS (5s) and runs 30m.
			mk(string(StageLocalizedRender), 5, 5+30*60, true),
			// Audio compile runs 2m right after TTS, overlapping the render as
			// its own independent sibling stage.
			mk(string(StageRunAudioCompile), 25, 25+2*60, true),
			// Final job starts after the render finishes and runs 3m.
			mk(string(StageRunFinalJob), 5+30*60, 5+30*60+3*60, false),
		},
	}

	stages := map[string]int64{}
	independent := map[string]bool{}
	for _, st := range report.Stages {
		stages[st.Name] = st.DurationMs
		independent[st.Name] = st.Independent
	}
	if stages[string(StageRunVoiceover)] != 25_000 {
		t.Fatalf("voiceover = %d ms, want 25000", stages[string(StageRunVoiceover)])
	}
	if stages[string(StageLocalizedRender)] != 1_800_000 {
		t.Fatalf("localized_render = %d ms, want 1800000", stages[string(StageLocalizedRender)])
	}
	if stages[string(StageRunAudioCompile)] != 120_000 {
		t.Fatalf("audio_compile = %d ms, want 120000", stages[string(StageRunAudioCompile)])
	}
	if stages[string(StageRunFinalJob)] != 180_000 {
		t.Fatalf("remote_final_job = %d ms, want 180000", stages[string(StageRunFinalJob)])
	}
	if !independent[string(StageLocalizedRender)] {
		t.Fatal("localized_render must be an independent sibling of voiceover")
	}

	b := report.Breakdown()
	// Sum of stage durations = 25s + 30m + 2m + 3m = 35m25s; the wall is 33m5s,
	// so overlap is exactly 2m20s (the 2m audio + 20s TTS overlap with render).
	sumTop := int64(0)
	for _, st := range report.Stages {
		sumTop += st.DurationMs
	}
	wantOverlap := sumTop - report.WallTimeMs
	if b.OverlappedMs != wantOverlap {
		t.Fatalf("overlapped_ms = %d, want %d (overlap must not be summed as sequential wall)", b.OverlappedMs, wantOverlap)
	}
	if b.AttributedStageMs != report.WallTimeMs {
		t.Fatalf("attributed_stage_ms = %d, want wall %d", b.AttributedStageMs, report.WallTimeMs)
	}
	if b.BottleneckStage != string(StageLocalizedRender) {
		t.Fatalf("bottleneck = %q, want localized_render", b.BottleneckStage)
	}
	for _, entry := range b.CriticalPath {
		if entry.Name == string(StageLocalizedRender) && entry.DurationMs != 1_800_000 {
			t.Fatalf("critical path localized_render = %d ms", entry.DurationMs)
		}
	}

	// Golden JSON comparability: the independent flag and stage name are part
	// of the persisted wire shape (backwards compatible for old readers).
	raw, err := json.Marshal(report)
	if err != nil {
		t.Fatalf("marshal report: %v", err)
	}
	for _, want := range []string{`"name":"localized_render"`, `"independent":true`, `"name":"voiceover"`} {
		if !strings.Contains(string(raw), want) {
			t.Fatalf("golden report JSON missing %s: %s", want, raw)
		}
	}
}
