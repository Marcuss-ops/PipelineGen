package media_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	pgmedia "github.com/Marcuss-ops/PipelineGen/internal/platform/postgres/media"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/postgres/media/pgtest"
)

func TestRepairClipSpeakersLive(t *testing.T) {
	db := pgtest.NewTruncatedDB(t)
	ctx := context.Background()
	meta, _ := json.Marshal(map[string]any{
		"speakers":         []string{"Luciano Garofano", "Marco Travaglio"},
		"content_hash":     "abc123",
		"mentioned_people": []string{"Chiara Poggi"},
		"topics":           []string{"garofano"},
		"summary":          "Garofano in Procura",
		"source_url":       "https://youtube.com/watch?v=x",
	})
	const id = "yt_TESTVIDEO01_0_9_v1"
	if _, err := db.ExecContext(ctx, `
		INSERT INTO media_assets (id, source, name, title, media_type, category, tags, metadata_json, search_text, index_state)
		VALUES ($1, 'youtube', 'clip', 'Tg1 Garofano', 'video', 'interview', '["garlasco"]', $2, 'old search text', 'INDEXED')
	`, id, string(meta)); err != nil {
		t.Fatalf("insert asset: %v", err)
	}
	box := pgmedia.NewOutboxRepository(db)
	ledger, err := pgmedia.NewRegistry(db)
	if err != nil {
		t.Fatal(err)
	}
	committer := pgmedia.NewPostgresMediaCommitter(db, box, ledger, nil)
	req := pgmedia.RepairSpeakersRequest{
		ClipID:           id,
		ExpectedSpeakers: []string{"Luciano Garofano", "Marco Travaglio"},
		NewSpeakers:      []string{},
	}
	dry, err := committer.RepairClipSpeakers(ctx, pgmedia.RepairSpeakersRequest{ClipID: req.ClipID, ExpectedSpeakers: req.ExpectedSpeakers, NewSpeakers: req.NewSpeakers, DryRun: true})
	if err != nil {
		t.Fatalf("dry run: %v", err)
	}
	if dry.Status != "dry_run" || dry.NewIndexRevision == "" || dry.NewIndexRevision == dry.OldIndexRevision {
		t.Fatalf("dry result = %+v", dry)
	}
	// dry run must not mutate
	var curMeta string
	if err := db.QueryRowContext(ctx, `SELECT metadata_json FROM media_assets WHERE id=$1`, id).Scan(&curMeta); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(curMeta, "Marco Travaglio") {
		t.Fatalf("dry run mutated metadata: %s", curMeta)
	}
	res, err := committer.RepairClipSpeakers(ctx, req)
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if res.Status != "applied" || res.ContentHash != "abc123" || res.EventKey == "" {
		t.Fatalf("result = %+v", res)
	}
	// second apply is idempotent
	again, err := committer.RepairClipSpeakers(ctx, req)
	if err != nil || again.Status != "unchanged" {
		t.Fatalf("idempotent apply: %+v err=%v", again, err)
	}
	var newMeta, newSearch, state string
	if err := db.QueryRowContext(ctx, `SELECT metadata_json, search_text, index_state FROM media_assets WHERE id=$1`, id).Scan(&newMeta, &newSearch, &state); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(newMeta, "Marco Travaglio") || !strings.Contains(newMeta, "abc123") || state != "PENDING" {
		t.Fatalf("post state meta=%s state=%s", newMeta, state)
	}
	if !strings.Contains(newSearch, "Tg1 Garofano") || strings.Contains(newSearch, "Marco Travaglio") {
		t.Fatalf("search text not recomposed: %q", newSearch)
	}
	var events int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM outbox_events WHERE event_key=$1`, res.EventKey).Scan(&events); err != nil || events != 1 {
		t.Fatalf("outbox events=%d err=%v key=%s", events, err, res.EventKey)
	}
	// conflict when baseline does not match current speakers
	_, err = committer.RepairClipSpeakers(ctx, pgmedia.RepairSpeakersRequest{
		ClipID: id, ExpectedSpeakers: []string{"Luciano Garofano", "Marco Travaglio"}, NewSpeakers: []string{"X"},
	})
	if err == nil || !strings.Contains(err.Error(), "do not match expected") {
		t.Fatalf("expected conflict, got %v", err)
	}
}
