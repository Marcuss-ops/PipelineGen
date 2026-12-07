package asset

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// LocationKind categorises where a Location physically lives.
type LocationKind string

const (
	LocationKindLocal         LocationKind = "local"
	LocationKindDrive         LocationKind = "drive"
	LocationKindObjectStorage LocationKind = "object_storage"
)

// ErrUnknownLocationProvider is returned when a provider cannot be mapped to
// one of the three location kinds the media schema accepts.
var ErrUnknownLocationProvider = errors.New("asset: unknown location provider")

// CanonicalLocationKind maps a provider (the provenance label a producer
// carries) to the canonical storage category written to
// asset_locations.location_kind.
//
// The media schema accepts exactly three kinds:
//
//	CHECK (location_kind IN ('local', 'drive', 'object_storage'))
//
// Producers, however, name the provider in their own vocabulary: the
// intermediate artifact policy calls the content-addressed store
// "objectstore", the image ingest calls the filesystem "filesystem", and the
// canonical clip committer says "google_drive". Copying the provider straight
// into the kind (what the artifact finalizer used to do) violated the CHECK
// and silently dropped every entity image of the run.
//
// This is the ONE mapping every commit boundary must call; unknown providers
// fail closed instead of reaching the database as an invalid enum value.
func CanonicalLocationKind(provider string) (LocationKind, error) {
	switch strings.ToLower(strings.TrimSpace(provider)) {
	case "local", "filesystem":
		return LocationKindLocal, nil
	case "drive", "google_drive", "google-drive", "gdrive":
		return LocationKindDrive, nil
	case "objectstore", "object_storage", "object-storage":
		return LocationKindObjectStorage, nil
	}
	return "", fmt.Errorf("%w: %q (want local|drive|object_storage)", ErrUnknownLocationProvider, strings.TrimSpace(provider))
}

// Location is the canonical domain entity for an asset location record.
type Location struct {
	ID            int64        `json:"id"`
	AssetID       string       `json:"asset_id"`
	LocationKind  LocationKind `json:"location_kind"`
	URI           string       `json:"uri"`
	ExternalID    string       `json:"external_id,omitempty"`
	AccessURL     string       `json:"access_url,omitempty"`
	DownloadURL   string       `json:"download_url,omitempty"`
	MimeType      string       `json:"mime_type"`
	FileSizeBytes int64        `json:"file_size_bytes"`
	ContentSHA256 string       `json:"content_sha256"`
	IsPrimary     bool         `json:"is_primary"`
	CreatedAt     time.Time    `json:"created_at"`
	UpdatedAt     time.Time    `json:"updated_at"`
}
