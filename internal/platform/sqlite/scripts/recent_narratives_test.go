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

	got, err := repo.RecentNarratives(ctx, "albano-romina", "", "", "it", 10)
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
	got, err := repo.RecentNarratives(context.Background(), "albano-romina", "", "", "it", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || strings.TrimSpace(got[0].Project) != "" {
		t.Fatalf("legacy row must stay comparable with an empty project: %+v", got)
	}
}

// Ticket 14: a technical retry (same episode_id AND same revision) is
// excluded; a new editorial revision of the same episode stays comparable
// as new content.
func TestRecentNarrativesExcludesOnlySameEpisodeRevision(t *testing.T) {
	repo := newTestRepo(t)
	ctx := context.Background()
	save := func(topic, episodeID, revision string) {
		t.Helper()
		rec := sampleScriptRecord()
		rec.Topic = topic
		rec.Language = "it"
		rec.NarrativeText = "testo " + topic
		rec.EpisodeID = episodeID
		rec.EpisodeRevision = revision
		rec.MetadataJSON = `{"project":"albano-romina"}`
		if _, err := repo.SaveScript(ctx, rec, nil, nil); err != nil {
			t.Fatalf("save %s: %v", topic, err)
		}
	}
	save("rev1", "albano-romina:item-1", "1")
	save("rev2", "albano-romina:item-1", "2")

	got, err := repo.RecentNarratives(ctx, "albano-romina", "albano-romina:item-1", "1", "it", 10)
	if err != nil {
		t.Fatal(err)
	}
	topics := map[string]bool{}
	for _, row := range got {
		topics[row.Topic] = true
	}
	if topics["rev1"] {
		t.Fatalf("same episode_id+revision must be excluded: %+v", got)
	}
	if !topics["rev2"] {
		t.Fatalf("a different revision must stay comparable: %+v", got)
	}

	// Roundtrip: the explicit revision is stored on the record.
	got2, err := repo.RecentNarratives(ctx, "albano-romina", "albano-romina:item-1", "2", "it", 10)
	if err != nil {
		t.Fatal(err)
	}
	topics2 := map[string]bool{}
	for _, row := range got2 {
		topics2[row.Topic] = true
	}
	if !topics2["rev1"] || topics2["rev2"] {
		t.Fatalf("revision 2 query must exclude only rev2: %v", topics2)
	}
}
