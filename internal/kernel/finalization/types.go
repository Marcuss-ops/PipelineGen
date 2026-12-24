// Package finalization owns the pure value objects of the artifact
// finalization domain so infrastructure adapters can depend on the kernel
// instead of the finalization capability.
package finalization

import "context"

// ArtifactKind classifies the high-level category of a produced artifact.
type ArtifactKind string

const (
	KindVideo       ArtifactKind = "video"
	KindImage       ArtifactKind = "image"
	KindAudio       ArtifactKind = "audio"
	KindDocument    ArtifactKind = "document"
	KindScript      ArtifactKind = "script"
	KindVoiceover   ArtifactKind = "voiceover"
	KindSoundEffect ArtifactKind = "sound_effect"
	KindMetadata    ArtifactKind = "metadata"
	KindArchive     ArtifactKind = "archive"
)

// ArtifactRequirement classifies whether an artifact blocks job completion.
type ArtifactRequirement int

const (
	ArtifactRequirementInvalid ArtifactRequirement = iota
	ArtifactRequirementRequired
	ArtifactRequirementOptional
)

// Valid returns true for the two canonical values.
func (r ArtifactRequirement) Valid() bool {
	switch r {
	case ArtifactRequirementRequired, ArtifactRequirementOptional:
		return true
	}
	return false
}

// String returns the human-readable label used in logs and audit rows.
func (r ArtifactRequirement) String() string {
	switch r {
	case ArtifactRequirementRequired:
		return "REQUIRED"
	case ArtifactRequirementOptional:
		return "OPTIONAL"
	}
	return "INVALID"
}

// PublishAction describes what the publisher actually did on the remote
// storage backend.
type PublishAction string

const (
	PublishCreated PublishAction = "created"
	PublishUpdated PublishAction = "updated"
	PublishSkipped PublishAction = "skipped"
	PublishRenamed PublishAction = "renamed"
	PublishReused  PublishAction = "reused"
)

// Valid returns true if a is one of the canonical actions.
func (a PublishAction) Valid() bool {
	switch a {
	case PublishCreated, PublishUpdated, PublishSkipped, PublishRenamed, PublishReused:
		return true
	}
	return false
}

// OverlayChildFolder is the deterministic child folder below the
// operator-configured overlay parent that receives rendered overlay videos.
const OverlayChildFolder = "overlay"

// VerifiedArtifact represents an artifact that has been locally validated
// but has NOT yet been published to a remote location.
type VerifiedArtifact struct {
	ArtifactID         string              `json:"artifact_id"`
	Kind               ArtifactKind        `json:"kind"`
	Filename           string              `json:"filename"`
	LocalPath          string              `json:"local_path"`
	MIMEType           string              `json:"mime_type"`
	SizeBytes          int64               `json:"size_bytes"`
	SHA256             string              `json:"sha256"`
	SourceVersion      int64               `json:"source_version"`
	Requirement        ArtifactRequirement `json:"requirement"`
	IdempotencyKey     string              `json:"idempotency_key"`
	RootFolderName     string              `json:"root_folder_name,omitempty"`
	ParentFolderID     string              `json:"parent_folder_id,omitempty"`
	ResolvedFolderID   string              `json:"resolved_folder_id,omitempty"`
	RootFolderResolved bool                `json:"root_folder_resolved,omitempty"`
	Description        string              `json:"description,omitempty"`
	PathLeafName       string              `json:"path_leaf_name,omitempty"`
	Source             string              `json:"source,omitempty"`
	ArtifactMetadata   map[string]any      `json:"artifact_metadata,omitempty"`
	DriveSubpath       []string            `json:"drive_subpath,omitempty"`
	ProjectID          string              `json:"project_id,omitempty"`
	Language           string              `json:"language,omitempty"`
}

// AssetLocation is the canonical descriptor for where a published artifact
// physically lives.
type AssetLocation struct {
	Provider     string        `json:"provider"`
	FileID       string        `json:"file_id"`
	WebViewLink  string        `json:"web_view_link,omitempty"`
	DownloadLink string        `json:"download_link,omitempty"`
	Checksum     string        `json:"checksum,omitempty"`
	FolderID     string        `json:"folder_id,omitempty"`
	FolderPath   string        `json:"folder_path,omitempty"`
	Action       PublishAction `json:"action,omitempty"`
}

// PublisherPort uploads an artifact and returns its canonical location.
type PublisherPort interface {
	Publish(ctx context.Context, artifact VerifiedArtifact) (AssetLocation, error)
}
