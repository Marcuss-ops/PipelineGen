package asset

import (
	"errors"
	"testing"
)

// TestCanonicalLocationKind pins the ONE mapping between the provider label a
// producer carries and the closed set of location kinds the media schema
// accepts. The regression this prevents: the artifact finalizer copied
// "objectstore" into asset_locations.location_kind, violating
// asset_locations_location_kind_check and silently dropping every entity image
// of a run.
func TestCanonicalLocationKind(t *testing.T) {
	tests := map[string]LocationKind{
		"local":          LocationKindLocal,
		"filesystem":     LocationKindLocal,
		"drive":          LocationKindDrive,
		"google_drive":   LocationKindDrive,
		"google-drive":   LocationKindDrive,
		"gdrive":         LocationKindDrive,
		"objectstore":    LocationKindObjectStorage,
		"object_storage": LocationKindObjectStorage,
		"object-storage": LocationKindObjectStorage,
		"  ObjectStore ": LocationKindObjectStorage,
	}
	for provider, want := range tests {
		got, err := CanonicalLocationKind(provider)
		if err != nil {
			t.Fatalf("CanonicalLocationKind(%q): %v", provider, err)
		}
		if got != want {
			t.Fatalf("CanonicalLocationKind(%q) = %q, want %q", provider, got, want)
		}
	}
}

// TestCanonicalLocationKindFailsClosed proves an unknown provider cannot reach
// the database as an invalid enum value: it is a typed error, not a pass-through.
func TestCanonicalLocationKindFailsClosed(t *testing.T) {
	for _, provider := range []string{"", "ftp", "renderinggen", "s3"} {
		got, err := CanonicalLocationKind(provider)
		if !errors.Is(err, ErrUnknownLocationProvider) {
			t.Fatalf("CanonicalLocationKind(%q) error = %v, want ErrUnknownLocationProvider", provider, err)
		}
		if got != "" {
			t.Fatalf("CanonicalLocationKind(%q) = %q, want empty on error", provider, got)
		}
	}
}
