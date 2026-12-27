package ports

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	job "github.com/Marcuss-ops/PipelineGen/internal/kernel/job"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

var (
	ErrVidRushProviderNotFound       = errors.New("vidrush provider not registered")
	ErrVidRushProviderDuplicate      = errors.New("vidrush provider already registered")
	ErrVidRushProviderRegistryFrozen = errors.New("vidrush provider registry is frozen")
)

// VidRushSearchRequest is shared by all visual providers. Provider-specific
// transport details stay behind the provider implementation.
type VidRushSearchRequest struct {
	SegmentID string
	Position  int
	SceneID   string
	TextHash  string
	Text      string
	Query     string
	// Entity preserves the canonical subject identity separately from Query,
	// which may carry provider-specific retrieval hints.
	Entity string `json:"entity,omitempty"`
	// QueryClass preserves the semantic retrieval lane through provider routing.
	// Empty retains the provider's default behavior.
	QueryClass string `json:"query_class,omitempty"`
	Language   string `json:"language,omitempty"`
	// ForceRefresh bypasses provider-side discovery caches for this search.
	ForceRefresh bool `json:"force_refresh,omitempty"`
	Limit        int
	// TargetDurationMs is the desired clip length derived from the
	// segment timing budget (voiceover > scene > estimated). Zero means
	// the provider falls back to its own default.
	TargetDurationMs int64 `json:"target_duration_ms,omitempty"`
	MinDurationMs    int64 `json:"min_duration_ms,omitempty"`
	MaxDurationMs    int64 `json:"max_duration_ms,omitempty"`
	// SceneDurationMs is the duration available from the visual scene when
	// voiceover timing is not available. It is intentionally separate from
	// TargetDurationMs so callers can preserve the timing-source precedence.
	SceneDurationMs int64 `json:"scene_duration_ms,omitempty"`
	// EstimatedDurationMs is the final caller-provided estimate based on
	// words/language when neither voiceover nor scene timing is available.
	EstimatedDurationMs int64 `json:"estimated_duration_ms,omitempty"`
	// SemanticProfile is the segment understanding (SSOT) handed to
	// providers that build queries from meaning. Optional.
	SemanticProfile *scriptpkg.SegmentSemanticProfile `json:"semantic_profile,omitempty"`
	// Sources are bounded, caller-supplied URLs. Providers that do not
	// support source hints may ignore them; YouTube requires them.
	Sources []VidRushSourceHint
}

// VidRushSourceHint identifies a provider source associated with the
// requesting segment. It is a candidate input, not a selected asset.
type VidRushSourceHint struct {
	URL      string `json:"url"`
	Priority int    `json:"priority,omitempty"`
	Required bool   `json:"required,omitempty"`
}

// LocalArtifact is the provider-to-verifier handoff. Providers may resolve a
// stream URL and download into LocalPath, but they do not write media_assets.
type LocalArtifact struct {
	Candidate     scriptpkg.SegmentAssetCandidate
	LocalPath     string `json:"-"`
	MIMEType      string
	SizeBytes     int64
	ContentSHA256 string
	Manifest      *job.ArtifactManifest
}

// VerifiedArtifact is the only artifact shape accepted by the common
// finalization path. The kernel owns the shape; this port re-exports it.
type VerifiedArtifact = scriptpkg.VerifiedArtifact

// retrieval and image generation. Persistence remains outside this interface.
type VidRushAssetProvider interface {
	Name() string
	Search(context.Context, VidRushSearchRequest) ([]scriptpkg.SegmentAssetCandidate, error)
	Acquire(context.Context, scriptpkg.SegmentAssetCandidate) (LocalArtifact, error)
	Verify(context.Context, LocalArtifact) (VerifiedArtifact, error)
}

// VidRushArtifactFinalizer is the common persistence boundary. Concrete
// providers stop at VerifiedArtifact; this port owns the canonical
// VerifiedArtifact -> Drive -> SQLite/media_assets -> outbox -> pgvector path.
type VidRushArtifactFinalizer interface {
	Finalize(context.Context, VerifiedArtifact) (scriptpkg.SegmentAssetCandidate, error)
}

// VidRushDriveLinkWaiter is an optional extension of the finalizer for
// deployments that enqueue Google Drive publication asynchronously. The
// finalizer returns as soon as the durable archive intent is committed, so an
// explicit upload_to_drive contract must observe the projection before the
// candidate is accepted. A finalizer that publishes synchronously does not
// need to implement it.
type VidRushDriveLinkWaiter interface {
	AwaitDriveLink(context.Context, string, time.Duration) (string, error)
}

// VidRushDrivePublicationPolicy reports whether the active deployment policy
// requires a Drive link for this materialized candidate. The payload flag is
// only intent; deployments using deliverables-only publication may keep entity
// images in the local content-addressed store for rendering.
type VidRushDrivePublicationPolicy interface {
	RequiresDrivePublication(scriptpkg.SegmentAssetCandidate, bool) bool
}

// VidRushCachePort is the durable L2 cache for provider discovery and
// materialization. Implementations belong to infrastructure; processors only
// exchange JSON payloads through this typed port so warm replay survives a
// process restart without coupling application code to SQLite.
type VidRushCachePort interface {
	Get(context.Context, string, string) ([]byte, bool, error)
	Put(context.Context, string, string, []byte) error
}

// ValidateVidRushCachePayload keeps cache writes deterministic and prevents a
// malformed value from becoming a durable successful hit.
func ValidateVidRushCachePayload(payload []byte) error {
	var value json.RawMessage
	if err := json.Unmarshal(payload, &value); err != nil {
		return err
	}
	if len(value) == 0 || string(value) == "null" {
		return errors.New("empty or null cache payload")
	}
	return nil
}
