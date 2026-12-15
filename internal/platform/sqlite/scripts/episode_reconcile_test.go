package scripts

import (
	"context"
	"encoding/json"
	"testing"

	drive "github.com/Marcuss-ops/PipelineGen/internal/platform/sqlite/sqltest"
)

func newTestDB(t *testing.T) *ScriptRepository {
	t.Helper()
	db := drive.NewTestDBWithSchema(t, testSchema)
	t.Cleanup(func() { _ = db.Close() })
	return NewScriptRepository(db)
}

func TestReconcileScriptEpisodeIDsOnlyUsesProvenLineage(t *testing.T) {
	repo := newTestDB(t)
	ctx := context.Background()
	save := func(metadata string) int64 {
		t.Helper()
		rec := sampleScriptRecord()
		rec.NarrativeText = "testo " + metadata
		rec.MetadataJSON = metadata
		id, err := repo.SaveScript(ctx, rec, nil, nil)
		if err != nil {
			t.Fatalf("save: %v", err)
		}
		return id
	}
	provable := save(`{"project":"albano-romina","generation_item_id":"item-1"}`)
	missingProject := save(`{"project":"","generation_item_id":"item-2"}`)
	invalid := save(`not-json`)

	report, err := ReconcileScriptEpisodeIDs(ctx, repo.db, false)
	if err != nil {
		t.Fatalf("dry-run reconcile: %v", err)
	}
	if report.Applied || len(report.Reconciled) != 1 || report.Reconciled[0] != provable {
		t.Fatalf("dry-run report = %+v, want only script %d", report, provable)
	}
	if len(report.Ambiguous) != 2 {
		t.Fatalf("ambiguous = %+v, want missingProject and invalid metadata", report.Ambiguous)
	}
	got, _, _, err := repo.GetScriptByID(provable)
	if err != nil {
		t.Fatal(err)
	}
	if got.EpisodeID != "" {
		t.Fatalf("dry-run changed episode_id to %q", got.EpisodeID)
	}

	applied, err := ReconcileScriptEpisodeIDs(ctx, repo.db, true)
	if err != nil || !applied.Applied {
		t.Fatalf("apply reconcile: %+v err=%v", applied, err)
	}
	got, _, _, err = repo.GetScriptByID(provable)
	if err != nil {
		t.Fatal(err)
	}
	if got.EpisodeID != "albano-romina:item-1" {
		t.Fatalf("episode_id = %q, want albano-romina:item-1", got.EpisodeID)
	}
	var metadata map[string]any
	if err := json.Unmarshal([]byte(got.MetadataJSON), &metadata); err != nil {
		t.Fatal(err)
	}
	if metadata["episode_id"] != "albano-romina:item-1" {
		t.Fatalf("metadata episode_id = %v", metadata["episode_id"])
	}
	for _, id := range []int64{missingProject, invalid} {
		row, _, _, err := repo.GetScriptByID(id)
		if err != nil {
			t.Fatal(err)
		}
		if row.EpisodeID != "" {
			t.Fatalf("ambiguous script %d was assigned %q", id, row.EpisodeID)
		}
	}
	_ = missingProject
}

func TestAssignScriptEpisodeIDRequiresProofAndPersistsIt(t *testing.T) {
	repo := newTestDB(t)
	ctx := context.Background()
	rec := sampleScriptRecord()
	rec.MetadataJSON = `{"project":"albano-romina"}`
	id, err := repo.SaveScript(ctx, rec, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := AssignScriptEpisodeID(ctx, repo.db, id, "ep-legacy-347", "", "operatore", "job-123"); err == nil {
		t.Fatal("assignment without job id must fail")
	}
	if err := AssignScriptEpisodeID(ctx, repo.db, id, "ep-legacy-347", "job-123", "operatore", "job-123/script-347"); err != nil {
		t.Fatalf("assign: %v", err)
	}
	got, _, _, err := repo.GetScriptByID(id)
	if err != nil {
		t.Fatal(err)
	}
	if got.EpisodeID != "ep-legacy-347" {
		t.Fatalf("episode_id = %q", got.EpisodeID)
	}
	var metadata map[string]any
	if err := json.Unmarshal([]byte(got.MetadataJSON), &metadata); err != nil {
		t.Fatal(err)
	}
	assignment, ok := metadata["episode_assignment"].(map[string]any)
	if !ok || assignment["job_id"] != "job-123" || assignment["operator"] != "operatore" {
		t.Fatalf("episode_assignment = %#v", metadata["episode_assignment"])
	}
}

func TestRecentNarrativesExcludesSameEpisodeButKeepsOtherEpisodesOfProject(t *testing.T) {
	repo := newTestDB(t)
	ctx := context.Background()
	save := func(topic, text, project, episodeID string) {
		t.Helper()
		rec := sampleScriptRecord()
		rec.Topic = topic
		rec.Language = "it"
		rec.NarrativeText = text
		rec.EpisodeID = episodeID
		rec.MetadataJSON = `{"project":"` + project + `"}`
		if _, err := repo.SaveScript(ctx, rec, nil, nil); err != nil {
			t.Fatalf("save %s: %v", topic, err)
		}
	}
	save("retry", "storia dello stesso episodio", "albano-romina", "albano-romina:item-1")
	save("nuovo", "storia di un nuovo episodio", "albano-romina", "albano-romina:item-2")
	save("legacy", "storia legacy senza episodio", "albano-romina", "")
	save("altro", "storia di un altro progetto", "de-gennaro", "de-gennaro:item-1")

	got, err := repo.RecentNarratives(ctx, "albano-romina", "albano-romina:item-1", "1", "it", 10)
	if err != nil {
		t.Fatal(err)
	}
	topics := map[string]bool{}
	for _, row := range got {
		topics[row.Topic] = true
	}
	if topics["retry"] {
		t.Fatalf("same episode_id row must be excluded: %+v", got)
	}
	if !topics["nuovo"] || !topics["legacy"] || !topics["altro"] {
		t.Fatalf("other episodes and legacy rows must stay visible: %+v", topics)
	}
}

// Ticket 14: a legacy script whose metadata alone cannot prove the episode
// is reconciled from the durable run ledger (workflow_payload_json), while
// conflicting identities stay ambiguous and untouched.
func TestReconcileScriptEpisodeIDsUsesRunLedgerProof(t *testing.T) {
	repo := newTestDB(t)
	ctx := context.Background()
	if _, err := repo.db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS run_observability (
		run_id TEXT PRIMARY KEY, job_id TEXT NOT NULL DEFAULT '', job_type TEXT NOT NULL DEFAULT '',
		attempt_id TEXT NOT NULL DEFAULT '', status TEXT NOT NULL DEFAULT '',
		created_at TEXT NOT NULL DEFAULT '', started_at TEXT NOT NULL DEFAULT '',
		report_json TEXT NOT NULL DEFAULT '', workflow_payload_json TEXT NOT NULL DEFAULT '',
		updated_at TEXT NOT NULL DEFAULT '')`); err != nil {
		t.Fatal(err)
	}
	insertRun := func(runID, jobID, payload string) {
		t.Helper()
		if _, err := repo.db.ExecContext(ctx, `INSERT INTO run_observability
			(run_id, job_id, job_type, attempt_id, status, created_at, started_at, report_json, workflow_payload_json, updated_at)
			VALUES (?, ?, 'script.generate', ?, 'SUCCEEDED', '', '', '{}', ?, '')`,
			runID, jobID, runID+":script", payload); err != nil {
			t.Fatalf("insert run %s: %v", runID, err)
		}
	}
	provenPayload := `{"request":{"idempotency_key":"key-proven","project":"albano-romina","generation_item_id":"item-9","episode_revision":"3"}}`
	insertRun("run-proven", "job-proven", provenPayload)
	conflictPayload := `{"request":{"idempotency_key":"key-conflict","project":"albano-romina","generation_item_id":"item-OTHER","episode_revision":"1"}}`
	insertRun("run-conflict", "job-conflict", conflictPayload)

	save := func(metadata string) int64 {
		t.Helper()
		rec := sampleScriptRecord()
		rec.NarrativeText = "testo " + metadata
		rec.MetadataJSON = metadata
		id, err := repo.SaveScript(ctx, rec, nil, nil)
		if err != nil {
			t.Fatalf("save: %v", err)
		}
		return id
	}
	// Metadata carries only the idempotency key: identity comes from the run.
	proven := save(`{"idempotency_key":"key-proven"}`)
	// Metadata and run disagree: must stay ambiguous.
	conflicting := save(`{"project":"albano-romina","generation_item_id":"item-1","idempotency_key":"key-conflict"}`)

	report, err := ReconcileScriptEpisodeIDs(ctx, repo.db, false)
	if err != nil {
		t.Fatalf("dry-run reconcile: %v", err)
	}
	found := false
	for _, id := range report.Reconciled {
		if id == proven {
			found = true
		}
	}
	if !found {
		t.Fatalf("dry-run report = %+v, want proven script %d reconciled from run ledger", report, proven)
	}
	ambiguous := false
	for _, row := range report.Ambiguous {
		if row.ScriptID == conflicting {
			ambiguous = true
		}
	}
	if !ambiguous {
		t.Fatalf("conflicting script %d must stay ambiguous: %+v", conflicting, report)
	}

	applied, err := ReconcileScriptEpisodeIDs(ctx, repo.db, true)
	if err != nil || !applied.Applied {
		t.Fatalf("apply reconcile: %+v err=%v", applied, err)
	}
	got, _, _, err := repo.GetScriptByID(proven)
	if err != nil {
		t.Fatal(err)
	}
	if got.EpisodeID != "albano-romina:item-9" || got.EpisodeRevision != "3" {
		t.Fatalf("reconciled identity = %q rev %q, want albano-romina:item-9 rev 3", got.EpisodeID, got.EpisodeRevision)
	}
	var metadata map[string]any
	if err := json.Unmarshal([]byte(got.MetadataJSON), &metadata); err != nil {
		t.Fatal(err)
	}
	proof, ok := metadata["episode_reconciliation"].(map[string]any)
	if !ok || proof["source"] != "job_run" || proof["run_id"] != "run-proven" || proof["job_id"] != "job-proven" {
		t.Fatalf("episode_reconciliation = %#v", metadata["episode_reconciliation"])
	}
	row, _, _, err := repo.GetScriptByID(conflicting)
	if err != nil {
		t.Fatal(err)
	}
	if row.EpisodeID != "" {
		t.Fatalf("conflicting script was assigned %q", row.EpisodeID)
	}
}
