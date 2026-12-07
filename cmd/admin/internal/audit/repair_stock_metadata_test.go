package audit

import (
	"context"
	"database/sql"
	"reflect"
	"strings"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset/detail"
	pgbackfill "github.com/Marcuss-ops/PipelineGen/internal/platform/postgres/media/backfill"
	_ "github.com/mattn/go-sqlite3"
)

// sqliteSearchTextBackfillSource adapts the in-memory SQLite fixture to the
// repair's narrow searchTextBackfillSource port.
//
// The production read moved to the PostgreSQL media SSOT
// (pgbackfill.SearchTextBackfillReader) because media_assets and asset_text_tracks
// are PostgreSQL-owned and the operational mirror holds no committed media
// rows. These tests keep pinning the COMPOSITION behaviour — which rows are
// candidates, which are left alone, and that nothing is written on dry-run —
// against a deterministic in-memory fixture, so the adapter carries the retired
// SQLite statement (json_extract + `?` binds) verbatim. It is test-only by
// construction, which is the point: no production file reads media_assets from
// SQLite any more.
type sqliteSearchTextBackfillSource struct{ db *sql.DB }

func (s sqliteSearchTextBackfillSource) ListSearchTextBackfillCandidates(ctx context.Context, sources []string, limit int) ([]pgbackfill.SearchTextBackfillCandidate, error) {
	placeholders := make([]string, len(sources))
	args := make([]any, len(sources))
	for i, source := range sources {
		placeholders[i] = "?"
		args[i] = source
	}
	query := `
		SELECT m.id, COALESCE(m.source, ''), COALESCE(m.name, ''), COALESCE(m.category, ''),
		       COALESCE(m.tags, '[]'), COALESCE(m.source_url, ''),
		       COALESCE(json_extract(COALESCE(m.metadata_json, '{}'), '$.description'), ''),
		       COALESCE(json_extract(COALESCE(m.metadata_json, '{}'), '$.summary'), ''),
		       COALESCE(json_extract(COALESCE(m.metadata_json, '{}'), '$.title'), ''),
		       COALESCE((SELECT t.text_content FROM asset_text_tracks t
		                 WHERE t.asset_id = m.id AND t.text_kind = 'transcript' AND t.is_current = 1
		                 ORDER BY t.id LIMIT 1), '')
		FROM media_assets m
		WHERE (m.search_text IS NULL OR TRIM(m.search_text) = '')
		  AND m.source IN (` + strings.Join(placeholders, ",") + `)
		ORDER BY m.id`
	if limit > 0 {
		query += ` LIMIT ?`
		args = append(args, limit)
	}
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []pgbackfill.SearchTextBackfillCandidate
	for rows.Next() {
		var rec pgbackfill.SearchTextBackfillCandidate
		if err := rows.Scan(&rec.ID, &rec.Source, &rec.Name, &rec.Category, &rec.TagsJSON, &rec.SourceURL,
			&rec.Description, &rec.Summary, &rec.Title, &rec.Transcript); err != nil {
			return nil, err
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

// TestBackfillSearchText_ComposesOnlyMissing pins that the search_text
// repair composes canonical search text from existing fields, never
// overwrites a populated search_text, and only touches the target sources.
func TestBackfillSearchText_ComposesOnlyMissing(t *testing.T) {
	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	if _, err := db.Exec(`
		CREATE TABLE media_assets (
			id TEXT PRIMARY KEY,
			source TEXT NOT NULL DEFAULT '',
			name TEXT NOT NULL DEFAULT '',
			category TEXT NOT NULL DEFAULT '',
			tags TEXT NOT NULL DEFAULT '[]',
			source_url TEXT NOT NULL DEFAULT '',
			metadata_json TEXT NOT NULL DEFAULT '{}',
			search_text TEXT NOT NULL DEFAULT '',
			updated_at TEXT NOT NULL DEFAULT '',
    filename TEXT NOT NULL DEFAULT '',
    duration_ms INTEGER NOT NULL DEFAULT 0,
    lifecycle_state TEXT NOT NULL DEFAULT '',
    index_state TEXT NOT NULL DEFAULT '',
    source_version TEXT NOT NULL DEFAULT '',
    thumbnail_url TEXT NOT NULL DEFAULT '',
    url TEXT NOT NULL DEFAULT '',
    asset_version TEXT NOT NULL DEFAULT '',
    asset_location TEXT NOT NULL DEFAULT '',
    rendition TEXT NOT NULL DEFAULT '',
    source_provider TEXT NOT NULL DEFAULT '',
    source_video_id TEXT NOT NULL DEFAULT '',
    start_ms INTEGER NOT NULL DEFAULT 0,
    end_ms INTEGER NOT NULL DEFAULT 0,
    title TEXT NOT NULL DEFAULT '',
    origin TEXT NOT NULL DEFAULT '',
    provider TEXT NOT NULL DEFAULT '',
    namespace TEXT NOT NULL DEFAULT '',
    asset_kind TEXT NOT NULL DEFAULT '',
    source_type TEXT NOT NULL DEFAULT '',
    semantic_role TEXT NOT NULL DEFAULT '',
    drive_folder_id TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL DEFAULT '');
		CREATE TABLE asset_text_tracks (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			asset_id TEXT NOT NULL,
			text_kind TEXT NOT NULL DEFAULT '',
			is_current INTEGER NOT NULL DEFAULT 0,
			text_content TEXT NOT NULL DEFAULT ''
		);`); err != nil {
		t.Fatal(err)
	}
	seed := []string{
		// stock row with empty search_text → should be composed
		`('stock-1', 'stock', 'Boxing training', 'sports', '["boxing","gym"]', 'https://x/1', '{"description":"heavy bag drill"}', '', '')`,
		// youtube row with empty search_text + summary → should be composed
		`('yt-1', 'youtube', 'Mike Tyson interview', 'interview', '[]', 'https://y/2', '{"summary":"round one highlights"}', '', '')`,
		// row with populated search_text → never overwritten
		`('done-1', 'stock', 'Already done', 'sports', '[]', '', '{}', 'existing search text', '')`,
		// row from a non-target source → untouched
		`('vo-1', 'voiceover', 'Voiceover', 'audio', '[]', '', '{}', '', '')`,
	}
	for _, row := range seed {
		if _, err := db.Exec(`INSERT INTO media_assets (id, source, name, category, tags, source_url, metadata_json, search_text, updated_at) VALUES ` + row); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(`INSERT INTO asset_text_tracks (asset_id, text_kind, is_current, text_content) VALUES ('stock-1', 'transcript', 1, 'left jab right cross')`); err != nil {
		t.Fatal(err)
	}

	matched, updated, err := backfillSearchTextCanonical(context.Background(), sqliteSearchTextBackfillSource{db: db}, &testAssetMutator{db: db}, []string{"stock", "youtube"}, 0, true)
	if err != nil {
		t.Fatalf("backfillSearchText: %v", err)
	}
	if matched != 2 {
		t.Fatalf("matched = %d, want 2", matched)
	}
	if updated != 2 {
		t.Fatalf("updated = %d, want 2", updated)
	}

	var stockText, ytText, doneText, voText string
	_ = db.QueryRow(`SELECT search_text FROM media_assets WHERE id='stock-1'`).Scan(&stockText)
	_ = db.QueryRow(`SELECT search_text FROM media_assets WHERE id='yt-1'`).Scan(&ytText)
	_ = db.QueryRow(`SELECT search_text FROM media_assets WHERE id='done-1'`).Scan(&doneText)
	_ = db.QueryRow(`SELECT search_text FROM media_assets WHERE id='vo-1'`).Scan(&voText)

	if !strings.Contains(stockText, "Boxing training") {
		t.Fatalf("stock search_text = %q, want composed text containing the title", stockText)
	}
	if !strings.Contains(stockText, "boxing") || !strings.Contains(stockText, "gym") {
		t.Fatalf("stock search_text = %q, want tags included", stockText)
	}
	if !strings.Contains(ytText, "Mike Tyson interview") || !strings.Contains(ytText, "round one highlights") {
		t.Fatalf("youtube search_text = %q, want title + summary", ytText)
	}
	if doneText != "existing search text" {
		t.Fatalf("populated search_text was overwritten: %q", doneText)
	}
	if voText != "" {
		t.Fatalf("non-target source must be untouched, got %q", voText)
	}
}

// TestBackfillSearchText_DryRunCountsOnly pins that dry-run counts the
// candidates but writes nothing.
func TestBackfillSearchText_DryRunCountsOnly(t *testing.T) {
	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	if _, err := db.Exec(`
		CREATE TABLE media_assets (
			id TEXT PRIMARY KEY,
			source TEXT NOT NULL DEFAULT '',
			name TEXT NOT NULL DEFAULT '',
			category TEXT NOT NULL DEFAULT '',
			tags TEXT NOT NULL DEFAULT '[]',
			source_url TEXT NOT NULL DEFAULT '',
			metadata_json TEXT NOT NULL DEFAULT '{}',
			search_text TEXT NOT NULL DEFAULT '',
			updated_at TEXT NOT NULL DEFAULT ''
		);
		CREATE TABLE asset_text_tracks (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			asset_id TEXT NOT NULL,
			text_kind TEXT NOT NULL DEFAULT '',
			is_current INTEGER NOT NULL DEFAULT 0,
			text_content TEXT NOT NULL DEFAULT ''
		);`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO media_assets (id, source, name, search_text) VALUES ('stock-1', 'stock', 'Boxing', '')`); err != nil {
		t.Fatal(err)
	}

	matched, updated, err := backfillSearchTextCanonical(context.Background(), sqliteSearchTextBackfillSource{db: db}, &testAssetMutator{db: db}, []string{"stock"}, 0, false)
	if err != nil {
		t.Fatalf("backfillSearchText dry-run: %v", err)
	}
	if matched != 1 || updated != 0 {
		t.Fatalf("dry-run matched/updated = %d/%d, want 1/0", matched, updated)
	}
	var text string
	_ = db.QueryRow(`SELECT search_text FROM media_assets WHERE id='stock-1'`).Scan(&text)
	if text != "" {
		t.Fatalf("dry-run must not write search_text, got %q", text)
	}
}

// TestComposeRepairSearchText_ImageFallsBackToIdentity pins the missing
// recovery for the 217 legacy images: the image strategy only reads
// prompt/caption, so a row whose title is "Image for … found via duckduckgo"
// composed to "" and the repair silently skipped it.
func TestComposeRepairSearchText_ImageFallsBackToIdentity(t *testing.T) {
	registry := detail.NewComposerRegistry()
	candidate := pgbackfill.SearchTextBackfillCandidate{
		ID: "img-1", Source: "image", Name: "robot.jpg",
		Title:     "Image for intelligenza artificiale robot found via duckduckgo",
		SourceURL: "https://example.com/robot.jpg",
	}
	text, err := composeRepairSearchText(registry, candidate, candidate.Title, nil)
	if err != nil {
		t.Fatal(err)
	}
	if text != candidate.Title {
		t.Fatalf("fallback text = %q, want the row title %q", text, candidate.Title)
	}

	// The canonical strategy keeps priority when it produces text.
	stock := pgbackfill.SearchTextBackfillCandidate{
		ID: "stock-1", Source: "stock", Title: "Fight night", Category: "Boxe",
	}
	composed, err := composeRepairSearchText(registry, stock, stock.Title, nil)
	if err != nil {
		t.Fatal(err)
	}
	if composed == "" || composed == stock.Title {
		t.Fatalf("canonical composer must win for stock, got %q", composed)
	}
}

// TestParseRepairStockMetadataArgs pins default sources + --source override.
func TestParseRepairStockMetadataArgs(t *testing.T) {
	deps, err := parseRepairStockMetadataArgs(nil)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(deps.Sources, defaultRepairSources) {
		t.Fatalf("default sources = %v, want %v", deps.Sources, defaultRepairSources)
	}
	if deps.Apply || deps.SkipTaxonomy || deps.SkipSearchText || deps.SkipEmbeddings {
		t.Fatalf("defaults must be dry-run with all phases enabled: %+v", deps)
	}

	deps, err = parseRepairStockMetadataArgs([]string{"--apply", "--source=stock", "--limit=50", "--skip-embeddings"})
	if err != nil {
		t.Fatal(err)
	}
	if !deps.Apply || !deps.SkipEmbeddings {
		t.Fatalf("apply/skip-embeddings not parsed: %+v", deps)
	}
	if !reflect.DeepEqual(deps.Sources, []string{"stock"}) {
		t.Fatalf("sources = %v, want [stock]", deps.Sources)
	}
	if deps.Limit != 50 {
		t.Fatalf("limit = %d, want 50", deps.Limit)
	}
}

// TestTruncateSearchTextBytes pins the byte-bounded, word-boundary truncation.
func TestTruncateSearchTextBytes(t *testing.T) {
	short := "hello world"
	if got := truncateSearchTextBytes(short, 1024); got != short {
		t.Fatalf("short text must pass through unchanged, got %q", got)
	}
	long := strings.Repeat("word ", 300) // 1500 bytes, spaces at every 5th byte
	got := truncateSearchTextBytes(long, 1024)
	if len(got) > 1024 {
		t.Fatalf("truncated length = %d, want <= 1024", len(got))
	}
	if !strings.HasSuffix(got, "word") {
		t.Fatalf("truncation must end at a word boundary, got %q", got[len(got)-10:])
	}
}

// backfillSearchText is a legacy SQL fixture retained only for the historical
// unit tests above. Production repair uses backfillSearchTextCanonical, which
// routes writes through persistence.AssetMutator.
