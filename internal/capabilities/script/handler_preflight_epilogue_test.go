package script

import (
	"strings"
	"testing"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func TestEpilogueCoverageRejectsUnboundEpisodeSource(t *testing.T) {
	env := &scriptpkg.GenerationEnvelopeV2{FinalJob: true, Items: []scriptpkg.GenerationItemV2{{
		ID: "villa-v23", Language: "it",
		Source: scriptpkg.SourceSpec{Type: "clips", ClipIDs: []string{"episode-source"}},
		ScriptParams: scriptpkg.ScriptSpec{MinDurationMS: 2_100_000, Segments: []scriptpkg.ScriptSegment{{
			ID: "epilogo-finale", Kind: "narration", TargetWords: 1_200,
		}}},
	}}}
	var report preflightReport
	collectEpilogueLanguageCoverage(env, &report)
	if len(report.EpilogueCoverage) != 1 || report.EpilogueCoverage[0].Status != "unavailable" {
		t.Fatalf("coverage=%+v", report.EpilogueCoverage)
	}
	if len(report.Errors) != 1 || !strings.Contains(report.Errors[0], "EPILOGUE_VISUAL_UNAVAILABLE") {
		t.Fatalf("errors=%v", report.Errors)
	}
}

func TestEpilogueCoverageReportsShortBoundSource(t *testing.T) {
	env := &scriptpkg.GenerationEnvelopeV2{FinalJob: true, Items: []scriptpkg.GenerationItemV2{{
		ID: "villa-v23", Language: "it",
		ScriptParams: scriptpkg.ScriptSpec{MinDurationMS: 2_100_000, Segments: []scriptpkg.ScriptSegment{{
			ID: "epilogo-finale", Kind: "narration", TargetWords: 1_200, ClipIDs: []string{"epilogue-source"},
		}}},
	}}}
	report := preflightReport{Assets: []assetPreflightCheck{{ClipID: "epilogue-source", DurationMS: 62_000}}}
	collectEpilogueLanguageCoverage(env, &report)
	if len(report.EpilogueCoverage) != 1 || report.EpilogueCoverage[0].Status != "coverage_short" || report.EpilogueCoverage[0].MissingDurationMS != 358_000 {
		t.Fatalf("coverage=%+v", report.EpilogueCoverage)
	}
	if len(report.Errors) != 1 || !strings.Contains(report.Errors[0], "EPILOGUE_VISUAL_COVERAGE_SHORT") {
		t.Fatalf("errors=%v", report.Errors)
	}
}
