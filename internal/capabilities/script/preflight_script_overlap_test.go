package script

import (
	"context"
	"strings"
	"testing"
	"time"

	scriptports "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/ports"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

type fakeRecentNarratives struct {
	rows []scriptports.RecentNarrative
	err  error
}

func (f fakeRecentNarratives) RecentNarratives(context.Context, string, string, string, string, int) ([]scriptports.RecentNarrative, error) {
	return f.rows, f.err
}

func overlapEnv(text string) *scriptpkg.GenerationEnvelopeV2 {
	return &scriptpkg.GenerationEnvelopeV2{Items: []scriptpkg.GenerationItemV2{{
		ID: "ep-1", Project: "albano-romina", Language: "it",
		Source:       scriptpkg.SourceSpec{Type: scriptpkg.SourceText, SourceText: text},
		ScriptParams: scriptpkg.ScriptSpec{MinDurationMS: 30 * 60 * 1000},
	}}}
}

const episodeText = "La storia comincia in una piccola città dove due persone si incontrano per caso " +
	"e decidono di costruire insieme qualcosa che nessuno aveva mai immaginato prima, tra musica e palco."

func TestShingleContainmentMeasuresTheCandidate(t *testing.T) {
	if got := shingleContainment(episodeText, episodeText, 8); got < 0.99 {
		t.Fatalf("identical texts overlap = %.2f, want ~1", got)
	}
	unrelated := "Il campionato di calcio si decide all'ultimo minuto con un gol contestato dagli avversari."
	if got := shingleContainment(unrelated, episodeText, 8); got != 0 {
		t.Fatalf("unrelated overlap = %.2f, want 0", got)
	}
}

func TestCollectScriptOverlapRejectsACopiedEpisode(t *testing.T) {
	h := &HandlerGenerate{preflightRecentScripts: fakeRecentNarratives{rows: []scriptports.RecentNarrative{{
		ScriptID: 42, Topic: "amore dal set", Project: "another-episode",
		Text: episodeText, CreatedAt: time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC),
	}}}}
	report := &preflightReport{}
	h.collectScriptOverlap(context.Background(), overlapEnv(episodeText), report)
	joined := strings.Join(report.Errors, "\n")
	if !strings.Contains(joined, "SCRIPT_DUPLICATE_OVERLAP") || !strings.Contains(joined, "episode 42") {
		t.Fatalf("errors = %v, want the copied-episode refusal naming 42", report.Errors)
	}
	if report.ScriptOverlap == nil || !report.ScriptOverlap.Checked || report.ScriptOverlap.MaxOverlap < 0.99 {
		t.Fatalf("report = %+v, want a checked ~100%% verdict", report.ScriptOverlap)
	}
}

func TestCollectScriptOverlapAllowsAnIncidentalSharedPassage(t *testing.T) {
	// One short shared opening inside a long new text is an echo, not a
	// duplicate: it must not reach the 35% limit.
	candidate := "La storia comincia in una piccola città dove due persone " +
		"poi il racconto cambia completamente e segue un viaggio in barca lungo la costa, " +
		"tra porti tranquilli, mercati del pesce, notti in rada e incontri imprevisti, " +
		"fino a una tempesta che costringe l'equipaggio a riparare in una baia nascosta, " +
		"dove il tempo sembra fermarsi e le decisioni diventano più importanti delle parole."
	h := &HandlerGenerate{preflightRecentScripts: fakeRecentNarratives{rows: []scriptports.RecentNarrative{{
		ScriptID: 7, Text: episodeText,
	}}}}
	report := &preflightReport{}
	h.collectScriptOverlap(context.Background(), overlapEnv(candidate), report)
	if len(report.Errors) != 0 {
		t.Fatalf("errors = %v, want none below the 35%% threshold", report.Errors)
	}
	if report.ScriptOverlap == nil || report.ScriptOverlap.MaxOverlap <= 0 {
		t.Fatalf("report = %+v, want the measured (sub-threshold) overlap", report.ScriptOverlap)
	}
}

func TestCollectScriptOverlapHonoursExplicitOverride(t *testing.T) {
	h := &HandlerGenerate{preflightRecentScripts: fakeRecentNarratives{rows: []scriptports.RecentNarrative{{
		ScriptID: 42, Text: episodeText,
	}}}}
	env := overlapEnv(episodeText)
	env.AllowScriptOverlap = true
	env.ScriptOverlapAuthorization = &scriptpkg.ScriptOverlapAuthorization{
		Operator: "operatore-test", Reference: "job-123/script-42", Reason: "remake identico autorizzato",
	}
	report := &preflightReport{}
	h.collectScriptOverlap(context.Background(), env, report)
	if len(report.Errors) != 0 {
		t.Fatalf("errors = %v, want none with the explicit override", report.Errors)
	}
	joined := strings.Join(report.Warnings, "\n")
	if !strings.Contains(joined, "ALLOWED") || !strings.Contains(joined, "authorized_by=operatore-test") || !strings.Contains(joined, "reference=job-123/script-42") {
		t.Fatalf("warnings = %v, want the audited override", report.Warnings)
	}
	if report.OverlapAuthorization == nil || report.OverlapAuthorization.Operator != "operatore-test" {
		t.Fatalf("report.OverlapAuthorization = %+v", report.OverlapAuthorization)
	}
}

func TestCollectScriptOverlapRejectsUnauthorizedOverride(t *testing.T) {
	h := &HandlerGenerate{preflightRecentScripts: fakeRecentNarratives{rows: []scriptports.RecentNarrative{{
		ScriptID: 42, Text: episodeText,
	}}}}
	env := overlapEnv(episodeText)
	env.AllowScriptOverlap = true
	report := &preflightReport{}
	h.collectScriptOverlap(context.Background(), env, report)
	joined := strings.Join(report.Errors, "\n")
	if !strings.Contains(joined, "SCRIPT_OVERLAP_AUTHORIZATION_REQUIRED") || !strings.Contains(joined, "SCRIPT_DUPLICATE_OVERLAP") {
		t.Fatalf("errors = %v, want an unauthorized-override refusal", report.Errors)
	}
}

func TestCollectScriptOverlapIsUnverifiedWithoutAReader(t *testing.T) {
	report := &preflightReport{}
	(&HandlerGenerate{}).collectScriptOverlap(context.Background(), overlapEnv(episodeText), report)
	if len(report.Errors) != 0 {
		t.Fatalf("errors = %v, want none: an absent reader cannot refuse", report.Errors)
	}
	if joined := strings.Join(report.Warnings, "\n"); !strings.Contains(joined, "SCRIPT_DUPLICATE_OVERLAP_UNVERIFIED") {
		t.Fatalf("warnings = %v, want an explicit unverified verdict", report.Warnings)
	}
	if report.ScriptOverlap == nil || !report.ScriptOverlap.Unverified {
		t.Fatalf("report = %+v, want unverified", report.ScriptOverlap)
	}
}

func TestCollectScriptOverlapWarnsWhenNoEpisodeExists(t *testing.T) {
	h := &HandlerGenerate{preflightRecentScripts: fakeRecentNarratives{}}
	report := &preflightReport{}
	h.collectScriptOverlap(context.Background(), overlapEnv(episodeText), report)
	if joined := strings.Join(report.Warnings, "\n"); !strings.Contains(joined, "no comparable prior") {
		t.Fatalf("warnings = %v, want the no-previous-episode warning", report.Warnings)
	}
}

func TestStockSummaryCountsAssetsPoolAndIntro(t *testing.T) {
	env := &scriptpkg.GenerationEnvelopeV2{Items: []scriptpkg.GenerationItemV2{{
		Output: scriptpkg.OutputSpec{StockBindings: []scriptpkg.StockBindingInput{
			{AssetID: "asset-a"}, {AssetID: "asset-a"}, {AssetID: "asset-b"},
		}},
		Intro: &scriptpkg.FixedSection{ClipIDs: []string{"cliprender_intro_1"}},
	}}}
	report := &preflightReport{}
	collectStockSummary(env, report)
	if report.StockSummary == nil {
		t.Fatal("stock summary is nil")
	}
	got := report.StockSummary
	if got.Source != "bindings" || got.DistinctAssets != 3 || got.IntroClips != 1 || got.Threshold != 4 {
		t.Fatalf("summary = %+v, want bindings/3 distinct/1 intro/threshold 4", got)
	}

	pool := &scriptpkg.GenerationEnvelopeV2{Items: []scriptpkg.GenerationItemV2{{
		Output: scriptpkg.OutputSpec{StockBindings: []scriptpkg.StockBindingInput{{FolderID: "folder-1"}}},
	}}}
	poolReport := &preflightReport{}
	collectStockSummary(pool, poolReport)
	if poolReport.StockSummary == nil || poolReport.StockSummary.Source != "pool" || poolReport.StockSummary.PoolFolderID != "folder-1" {
		t.Fatalf("pool summary = %+v, want pool/folder-1", poolReport.StockSummary)
	}
}
