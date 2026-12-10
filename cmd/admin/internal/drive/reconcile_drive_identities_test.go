package drive

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestSelectCurrentDriveRowPrefersCanonicalMatch(t *testing.T) {
	locator := "drive-1"
	rows := []driveIdentityRow{
		{ID: "legacy-newest", DriveFileID: locator, ContentSHA256: strings.Repeat("a", 64), SortTS: "2026-12-10T12:00:00Z"},
		{ID: locator, DriveFileID: locator, BinarySHA256: strings.Repeat("a", 64), SortTS: "2026-01-01T00:00:00Z"},
		{ID: "legacy-old", DriveFileID: locator, ContentSHA256: strings.Repeat("b", 64), SortTS: "2026-01-02T00:00:00Z"},
	}
	winner, rest := selectCurrentDriveRow(rows, locator, strings.Repeat("a", 64))
	if winner == nil || winner.ID != locator {
		t.Fatalf("winner = %+v, want canonical row %s", winner, locator)
	}
	if len(rest) != 1 || rest[0].ID != "legacy-newest" {
		t.Fatalf("remaining matches = %+v, want legacy-newest", rest)
	}
}

func TestSelectCurrentDriveRowPrefersNewestWhenNoCanonical(t *testing.T) {
	locator := "drive-2"
	rows := []driveIdentityRow{
		{ID: "older", DriveFileID: locator, ContentSHA256: strings.Repeat("c", 64), SortTS: "2026-01-01T00:00:00Z"},
		{ID: "newer", DriveFileID: locator, BinarySHA256: strings.Repeat("c", 64), SortTS: "2026-02-01T00:00:00Z"},
	}
	winner, rest := selectCurrentDriveRow(rows, locator, strings.Repeat("c", 64))
	if winner == nil || winner.ID != "newer" {
		t.Fatalf("winner = %+v, want newer", winner)
	}
	if len(rest) != 1 || rest[0].ID != "older" {
		t.Fatalf("remaining matches = %+v, want older", rest)
	}
}

func TestSplitLegacyDriveRowsIncludesUnverifiedRows(t *testing.T) {
	rows := []driveIdentityRow{
		{ID: "winner", ContentSHA256: strings.Repeat("a", 64)},
		{ID: "legacy", ContentSHA256: strings.Repeat("b", 64)},
		{ID: "empty"},
	}
	legacy, unverified := splitLegacyDriveRows(rows, "winner")
	if len(legacy) != 2 || len(unverified) != 1 || unverified[0] != "empty" {
		t.Fatalf("legacy=%+v unverified=%+v, want legacy [empty legacy] and unverified [empty]", legacy, unverified)
	}
	if legacy[0].ID != "empty" || legacy[1].ID != "legacy" {
		t.Fatalf("legacy order = %+v, want sorted by ID", legacy)
	}
}

func TestSelectCurrentDriveRowNoMatch(t *testing.T) {
	rows := []driveIdentityRow{{ID: "a", DriveFileID: "d", ContentSHA256: strings.Repeat("d", 64)}}
	winner, rest := selectCurrentDriveRow(rows, "d", strings.Repeat("e", 64))
	if winner != nil || len(rest) != 0 {
		t.Fatalf("winner=%+v rest=%+v, want no match", winner, rest)
	}
}

func TestMarkSupersededMetadataPreservesExistingKeys(t *testing.T) {
	raw := `{"title":"Clip","size_bytes":123,"nested":{"keep":true}}`
	out, err := markSupersededMetadata(raw, "drive-9", "winner-9", "2026-12-10T20:00:00Z")
	if err != nil {
		t.Fatalf("markSupersededMetadata: %v", err)
	}
	var metadata map[string]any
	if err := json.Unmarshal([]byte(out), &metadata); err != nil {
		t.Fatalf("decode metadata: %v", err)
	}
	if metadata["title"] != "Clip" {
		t.Fatalf("title = %v, want Clip", metadata["title"])
	}
	if metadata["size_bytes"] != float64(123) {
		t.Fatalf("size_bytes = %v, want 123", metadata["size_bytes"])
	}
	if metadata["superseded_drive_file_id"] != "drive-9" {
		t.Fatalf("superseded_drive_file_id = %v", metadata["superseded_drive_file_id"])
	}
	if metadata["superseded_by_asset_id"] != "winner-9" {
		t.Fatalf("superseded_by_asset_id = %v", metadata["superseded_by_asset_id"])
	}
	if metadata["superseded_reason"] != "drive_identity_reconciliation" {
		t.Fatalf("superseded_reason = %v", metadata["superseded_reason"])
	}
}

func TestMarkSupersededMetadataRefusesInvalidJSON(t *testing.T) {
	if _, err := markSupersededMetadata("{not-json", "drive-9", "winner-9", "2026-12-10T20:00:00Z"); err == nil {
		t.Fatal("markSupersededMetadata accepted invalid JSON")
	}
}

func TestAssetMetadataSizeFallsBackToDriveBytes(t *testing.T) {
	if got := assetMetadataSize(`{"size_bytes":42}`); got != 42 {
		t.Fatalf("size_bytes = %d, want 42", got)
	}
	if got := assetMetadataSize(`{"drive_bytes":"17"}`); got != 17 {
		t.Fatalf("drive_bytes = %d, want 17", got)
	}
	if got := assetMetadataSize(`not-json`); got != 0 {
		t.Fatalf("invalid metadata size = %d, want 0", got)
	}
}
