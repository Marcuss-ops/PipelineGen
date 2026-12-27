package audio

import (
	"strings"
	"testing"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func TestSilenceEdgesReportModeDoesNotTrim(t *testing.T) {
	out := "silence_start: 0\nsilence_end: 1.4 | silence_duration: 1.4\nsilence_start: 19.0\nsilence_end: 20.0 | silence_duration: 1.0\n"
	spec := &scriptpkg.ClipSilenceEdgesSpec{Mode: "report", MinMS: 350, MarginMS: 100}
	report, err := AnalyzeSilenceEdges("clip-a", out, 20_000, spec)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Intervals) != 2 || report.LeadingMS != 1400 || report.TrailingMS != 1000 {
		t.Fatalf("report = %+v", report)
	}
	if report.SuggestStartMS != 0 || report.SuggestEndMS != 20_000 || !strings.Contains(report.Reason, "report-only") {
		t.Fatalf("report mode proposed a trim: %+v", report)
	}
	edges := &scriptpkg.ClipSilenceEdgesSpec{Mode: "edges", MinMS: 350, MarginMS: 100}
	trimmed, err := AnalyzeSilenceEdges("clip-a", out, 20_000, edges)
	if err != nil {
		t.Fatal(err)
	}
	if trimmed.SuggestStartMS != 1300 || trimmed.SuggestEndMS != 19_100 {
		t.Fatalf("edge trim = %+v", trimmed)
	}
	// Internal pauses are recorded but never trimmed.
	if trimmed.Intervals[1].StartMS != 19_000 {
		t.Fatalf("internal pause lost: %+v", trimmed.Intervals)
	}
}
