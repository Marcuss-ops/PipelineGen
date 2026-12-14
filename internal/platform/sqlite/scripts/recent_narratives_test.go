package scripts

import (
	"context"
	"strings"
	"testing"
)

func TestRecentNarrativesKeepsOtherProjectsForCrossEpisodeOverlapChecks(t *testing.T) {
	repo := newTestRepo(t)
	ctx := context.Background()
	insert := func(topic, language, text, project string) {
		t.Helper()
		rec := sampleScriptRecord()
		rec.Topic = topic
		rec.Language = language
		rec.NarrativeText = text
		rec.MetadataJSON = `{"project":"` + project + `"}`
		if _, err := repo.SaveScript(ctx, rec, nil, nil); err != nil {
			t.Fatalf("save %s: %v", topic, err)
		}
	}
	insert("matrimonio-1", "it", "prima storia del matrimonio", "albano-romina")
	insert("matrimonio-2", "it", "seconda storia del matrimonio", "albano-romina")
	insert("altro", "it", "storia di un altro progetto", "de-gennaro")
	insert("english", "en", "an english story", "albano-romina")

	got, err := repo.RecentNarratives(ctx, "albano-romina", "it", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("rows = %d, want only the distinct Italian project (same-project retries excluded): %+v", len(got), got)
	}
	projects := map[string]bool{}
	for _, rec := range got {
		if rec.Language != "it" {
			t.Fatalf("unexpected rec: %+v", rec)
		}
		projects[rec.Project] = true
	}
	if !projects["de-gennaro"] || projects["albano-romina"] {
		t.Fatalf("same-project rows must be excluded and distinct projects retained: %+v", projects)
	}
	if got[0].CreatedAt.IsZero() {
		t.Fatalf("created_at was not parsed: %+v", got[0])
	}
}

func TestRecentNarrativesKeepsLegacyRowsWithoutProject(t *testing.T) {
	repo := newTestRepo(t)
	rec := sampleScriptRecord()
	rec.Language = "it"
	rec.NarrativeText = "una storia precedente senza progetto registrato"
	rec.MetadataJSON = `{"source":"legacy"}`
	if _, err := repo.SaveScript(context.Background(), rec, nil, nil); err != nil {
		t.Fatal(err)
	}
	got, err := repo.RecentNarratives(context.Background(), "albano-romina", "it", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || strings.TrimSpace(got[0].Project) != "" {
		t.Fatalf("legacy row must stay comparable with an empty project: %+v", got)
	}
}
