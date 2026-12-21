package dto

import (
	"fmt"
	"strings"
)

// ClipDriveDeliverySchemaV1 is the envelope version stamped into every
// deferred Drive delivery intent. The consumer fails fast on a mismatch: a
// producer that stamps a different string would otherwise be silently
// reinterpreted under the old shape.
const ClipDriveDeliverySchemaV1 = "youtube.clip.drive_delivery.v1"

// Delivery statuses surfaced on ExtractItem.DeliveryStatus.
const (
	// DeliveryStatusPending: the clip is durable and the delivery intent is
	// committed, but the Drive upload has not completed yet.
	DeliveryStatusPending = "pending"
	// DeliveryStatusCompleted: the outbox consumer published the bytes and
	// reconciled drive_file_id/drive_link onto the clip row.
	DeliveryStatusCompleted = "completed"
	// DeliveryStatusFailed: the delivery intent exhausted its retries; the
	// bytes exist locally and the outbox row is terminal for operators.
	DeliveryStatusFailed = "failed"
)

// ClipDriveDeliveryRequest is the durable intent to publish one EXTRACTED
// YouTube clip to Google Drive.
//
// It exists because the extraction job used to upload the video and its
// transcript sidecar BEFORE committing the clip row, which put two Drive
// round-trips (create + upload + verify each) on the critical path of every
// clip. The commit now carries this intent in the same PostgreSQL
// transaction and the media outbox worker performs the upload, so the
// obligation to archive the clip can never be lost once the row is durable.
//
// Identity and locator are SEPARATE values on purpose (media-identity policy):
// Bytes says what the artifact IS, Source says where it currently sits. The
// bytes are unarchived by definition at commit time, and a struct that bound
// the two would make "this hash" and "this path" look interchangeable — the
// defect the identity gate exists to prevent.
//
// FolderID is the RESOLVED Drive leaf the extraction orchestrator pinned for
// the video (payload-selected channel folder); FolderID on the sidecar is the
// subtitle root for the per-video folder. Group/Subject are carried verbatim
// because the canonical publisher derives its idempotency identity from them
// and a re-derivation from the segment payload could drift.
type ClipDriveDeliveryRequest struct {
	SchemaVersion string                  `json:"schema_version"`
	ClipID        string                  `json:"clip_id"`
	Bytes         ClipDriveDeliveryBytes  `json:"bytes"`
	Source        ClipDriveDeliverySource `json:"source"`
	Filename      string                  `json:"filename"`
	FolderID      string                  `json:"folder_id"`
	Group         string                  `json:"group"`
	Subject       string                  `json:"subject"`
	// PreviousDriveFileID is the Drive object that represented this clip before
	// a StrategyReplace re-extract. When present, the deferred publisher
	// overwrites THAT object in place (asset-ID identity) instead of creating a
	// new file under a new slug, which used to leave the superseded file in the
	// delivery folder (ticket rai-garlasco-20261221/RJ-02).
	PreviousDriveFileID string `json:"previous_drive_file_id,omitempty"`
	// Subtitle is the optional transcript sidecar (.txt) that belongs to the
	// same clip. Absent when no transcript was acquired or no subtitle
	// destination is configured.
	Subtitle *ClipDriveDeliverySidecar `json:"subtitle,omitempty"`
}

// ClipDriveDeliveryBytes is the byte identity of the artifact the intent
// promises to archive: the Step 5 SHA-256 and the measured size.
//
// The publisher re-checks the local bytes against this hash and verifies the
// uploaded object, so a file swapped between commit and delivery is refused
// instead of archived under the wrong identity.
type ClipDriveDeliveryBytes struct {
	SHA256    string `json:"sha256"`
	SizeBytes int64  `json:"size_bytes"`
}

// ClipDriveDeliverySource is where the bytes live until the upload runs. It is
// a locator, never an identity: the same artifact may be re-staged elsewhere.
type ClipDriveDeliverySource struct {
	LocalPath string `json:"local_path"`
}

// ClipDriveDeliverySidecar is one transcript sidecar file to publish
// alongside the clip.
type ClipDriveDeliverySidecar struct {
	LocalPath string `json:"local_path"`
	Filename  string `json:"filename"`
	FolderID  string `json:"folder_id"`
	Group     string `json:"group"`
	Subject   string `json:"subject"`
}

// Validate fails closed on an incomplete intent. Every field checked here is
// one the publisher cannot recover at delivery time: the local file and folder
// are gone from the request context by then, so a missing value must be a
// rejected commit rather than an upload into an unknown destination.
func (r ClipDriveDeliveryRequest) Validate() error {
	if r.SchemaVersion != ClipDriveDeliverySchemaV1 {
		return fmt.Errorf("drive delivery: schema_version %q, want %q", r.SchemaVersion, ClipDriveDeliverySchemaV1)
	}
	if strings.TrimSpace(r.ClipID) == "" {
		return fmt.Errorf("drive delivery: clip_id is required")
	}
	if strings.TrimSpace(r.Source.LocalPath) == "" {
		return fmt.Errorf("drive delivery: source.local_path is required")
	}
	if strings.TrimSpace(r.Filename) == "" {
		return fmt.Errorf("drive delivery: filename is required")
	}
	if strings.TrimSpace(r.FolderID) == "" {
		return fmt.Errorf("drive delivery: folder_id is required")
	}
	if strings.TrimSpace(r.Bytes.SHA256) == "" {
		return fmt.Errorf("drive delivery: bytes.sha256 is required")
	}
	if r.Bytes.SizeBytes <= 0 {
		return fmt.Errorf("drive delivery: bytes.size_bytes must be > 0 (got %d)", r.Bytes.SizeBytes)
	}
	if s := r.Subtitle; s != nil {
		if strings.TrimSpace(s.LocalPath) == "" || strings.TrimSpace(s.Filename) == "" {
			return fmt.Errorf("drive delivery: subtitle sidecar requires local_path and filename")
		}
		if strings.TrimSpace(s.FolderID) == "" {
			return fmt.Errorf("drive delivery: subtitle sidecar requires folder_id")
		}
	}
	return nil
}
