package drive

import (
	"strings"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset"
)

// A reindex must not let the manifest rewrite editorial identity: the row's
// name, category, group and tags are what the operator curated. Only the
// measured facts and the CAS location are refreshed.
func TestReindexManifestKeepsEditorialIdentity(t *testing.T) {
	existing := &asset.Asset{
		ID:       "yt_NBttSMRwBAk_951_1043_v1",
		Name:     "Bolloré Africa",
		Filename: "clip.mp4",
		Category: "news",
		Group:    "bollore",
		Tags:     []string{"bollore", "africa"},
		Source:   asset.Source("clip_drive"),
	}
	existing.SetDriveFileID("drive-file-1")

	manifest := reindexManifest(existing, "drive-file-1")
	if manifest.Name != existing.Name {
		t.Fatalf("name=%q, want %q", manifest.Name, existing.Name)
	}
	if manifest.Category != "news" {
		t.Fatalf("category=%q, want news", manifest.Category)
	}
	if manifest.Group != "bollore" {
		t.Fatalf("group=%q, want bollore", manifest.Group)
	}
	if strings.Join(manifest.Tags, ",") != "bollore,africa" {
		t.Fatalf("tags=%v, want [bollore africa]", manifest.Tags)
	}
	if manifest.Description != "" {
		t.Fatalf("description=%q: a reindex must not invent editorial text", manifest.Description)
	}
	if manifest.DriveFileID != "drive-file-1" {
		t.Fatalf("drive_file_id=%q", manifest.DriveFileID)
	}
}

// Rebinding a row to another Drive file would rewrite the identity payloads and
// pools already reference. The same file and an unbound row are admitted.
func TestValidateReindexBindingRefusesAnotherDriveFile(t *testing.T) {
	existing := &asset.Asset{ID: "asset-1"}
	existing.SetDriveFileID("drive-1")

	if err := validateReindexBinding(existing, "drive-1"); err != nil {
		t.Fatalf("same file refused: %v", err)
	}
	err := validateReindexBinding(existing, "drive-2")
	if err == nil {
		t.Fatal("a different Drive file was accepted, want refusal")
	}
	if !strings.Contains(err.Error(), "refuses to silently rebind") {
		t.Fatalf("error=%v, want the rebind refusal", err)
	}

	unbound := &asset.Asset{ID: "asset-2"}
	if err := validateReindexBinding(unbound, "drive-3"); err != nil {
		t.Fatalf("an unbound row must accept its first Drive file: %v", err)
	}
}
