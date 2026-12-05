package driveurl

import (
	"errors"
	"testing"
)

// TestFileIDFromAssetLinks pins the fail-closed contract the delete paths rely
// on: a non-Drive link is skipped (same outcome for `/uc?id=` and for a
// non-Drive `/d/` path), a Drive link that cannot yield an ID is an ERROR, and
// "" only ever means "this asset has no Drive presence".
func TestFileIDFromAssetLinks(t *testing.T) {
	ok := []struct {
		name     string
		explicit string
		links    []string
		want     string
	}{
		{"explicit id wins", "id-from-column", []string{"https://drive.google.com/file/d/other/view"}, "id-from-column"},
		{"file url", "", []string{"https://drive.google.com/file/d/abc123/view"}, "abc123"},
		{"uc query", "", []string{"https://drive.google.com/uc?id=abc123&export=download"}, "abc123"},
		{"non-drive download link", "", []string{"https://example.com/d/ABC"}, ""},
		{"no links", "", nil, ""},
		{"second link resolves", "", []string{"https://example.com/media.mp4", "https://drive.google.com/file/d/abc123/view"}, "abc123"},
	}
	for _, c := range ok {
		t.Run(c.name, func(t *testing.T) {
			got, err := FileIDFromAssetLinks(c.explicit, c.links...)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != c.want {
				t.Fatalf("got %q, want %q", got, c.want)
			}
		})
	}

	// Destructive paths must not read an unreadable Drive link as "nothing to
	// delete": folder links and unknown Drive paths fail closed.
	for _, link := range []string{
		"https://drive.google.com/drive/folders/folder123",
		"https://drive.google.com/some/unknown/path",
		"https://drive.google.com/file/d//view",
	} {
		_, err := FileIDFromAssetLinks("", link)
		if err == nil {
			t.Errorf("FileIDFromAssetLinks(%q) = nil error, want fail-closed error", link)
			continue
		}
		if !errors.Is(err, ErrDriveLinkUnparseable) {
			t.Errorf("FileIDFromAssetLinks(%q) error is not ErrDriveLinkUnparseable: %v", link, err)
		}
	}
}

func TestURLHelpersAreCanonical(t *testing.T) {
	if got, want := FileURLFromID("abc"), "https://drive.google.com/file/d/abc"; got != want {
		t.Fatalf("FileURLFromID = %q, want %q", got, want)
	}
	if got, want := FolderURLFromID("abc"), "https://drive.google.com/drive/folders/abc"; got != want {
		t.Fatalf("FolderURLFromID = %q, want %q", got, want)
	}
	if got := FileIDFromLink(FileURLFromID("abc")); got != "abc" {
		t.Fatalf("FileIDFromLink(FileURLFromID(abc)) = %q, want abc", got)
	}
	if got := FileIDFromLink("https://drive.google.com/uc?id=xyz&export=download"); got != "xyz" {
		t.Fatalf("FileIDFromLink(/uc?id=xyz) = %q, want xyz", got)
	}
}
