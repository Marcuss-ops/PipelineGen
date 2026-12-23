package database

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestContainsLineMatchesPgRestoreListEntries(t *testing.T) {
	listing := `;
; Archive created at 2026-12-23 10:00:00 UTC
;
215; 1259 16384 TABLE public media_assets postgres
216; 1259 16390 TABLE public render_jobs postgres
`
	for _, want := range []string{"media_assets", "render_jobs"} {
		if !containsLine(listing, want) {
			t.Fatalf("containsLine(%q) = false, want true", want)
		}
	}
	if containsLine(listing, "thumb_url") {
		t.Fatal("containsLine matched a substring that is not a line field")
	}
	if containsLine(listing+`comment on column public.media_assets_extra`, "media_assets") {
		// media_assets_extra must not count as media_assets
		if containsLine("1; 0 0 COMMENT public media_assets_extra", "media_assets") {
			t.Fatal("containsLine must compare whole fields, not substrings")
		}
	}
}

func TestPruneOldDumpsKeepsNewest(t *testing.T) {
	dir := t.TempDir()
	names := []string{
		"pipelinegen_media-20261220T021500Z.dump",
		"pipelinegen_media-20261221T021500Z.dump",
		"pipelinegen_media-20261222T021500Z.dump",
		"other-db-20261222T021500Z.dump",
	}
	for i, name := range names {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte("x"), 0o640); err != nil {
			t.Fatal(err)
		}
		ts := time.Date(2026, 12, 20+i, 2, 15, 0, 0, time.UTC)
		if err := os.Chtimes(p, ts, ts); err != nil {
			t.Fatal(err)
		}
	}
	pruned, err := pruneOldDumps(dir, "pipelinegen_media", 2)
	if err != nil {
		t.Fatalf("pruneOldDumps: %v", err)
	}
	if pruned != 1 {
		t.Fatalf("pruned = %d, want 1", pruned)
	}
	if _, err := os.Stat(filepath.Join(dir, "pipelinegen_media-20261220T021500Z.dump")); !os.IsNotExist(err) {
		t.Fatalf("oldest dump was not pruned: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "other-db-20261222T021500Z.dump")); err != nil {
		t.Fatalf("unrelated dump was pruned: %v", err)
	}
}
