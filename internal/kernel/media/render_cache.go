package media

import (
	"context"
	"errors"
)

// RenderBackend identifies the execution backend that rendered a sealed plan.
// It is a REPORTED identity, not a selector: the worker validates the
// artifact's certified backend against the Chronon contract and fails closed
// on any other value.
//
// The contract lives in the kernel because both the cliprender capability and
// the PostgreSQL cache adapter read it. Keeping it here is what lets the
// adapter implement the port without importing the capability (RA-11).
type RenderBackend string

// BackendChrononVulkan is the ONLY permitted render backend: the Chronon3d GPU
// compositor (NVDEC → CUDA/Vulkan surface → render graph → NVENC) executed by
// RenderingGen behind the shared queue boundary.
const BackendChrononVulkan RenderBackend = "chronon_vulkan"

// IsGPUBackend reports whether the backend executes on GPU hardware. Chronon
// is the only render backend and is GPU-native, so it is the single authority
// of "GPU-ness" for the worker's ExecutionSpec.RequireGPU gate.
func (b RenderBackend) IsGPUBackend() bool {
	return b == BackendChrononVulkan
}

// RenderCacheRecord is the durable cache value addressed by fingerprint.
type RenderCacheRecord struct {
	Fingerprint string
	// RenderFingerprint is the DESTINATION-INDEPENDENT identity of the same
	// render. It lets a different destination reuse the certified artifact
	// (one GPU render, N deliveries) without letting a cache hit return the
	// wrong folder's locator: Fingerprint stays the delivery-aware key.
	RenderFingerprint string
	// InputSHA256 is the revision digest of the RESOLVED inputs (source,
	// background, watermark, transcript, overlays). It is what proves that the
	// artifact still corresponds to the current bytes, not merely to the same
	// asset ids (CRA-03). Empty means not instrumented.
	InputSHA256 string
	// SourceTitle/Language are carried so a delivery-only reuse can name the
	// file and build search_text without re-running preparation.
	SourceTitle string
	Language    string
	AssetID     string
	StorageKey  string
	ArtifactURL string
	ContentType string
	SHA256      string
	SizeBytes   int64
	DurationSec float64
	Width       uint32
	Height      uint32
	FPSNum      uint32
	FPSDen      uint32
	Backend     RenderBackend
	// DeliveryStatus/DriveFileID come from the joined media_assets row. They
	// answer the second question a cache hit must not confuse with "the bytes
	// exist": is the Drive delivery complete? Empty means not instrumented.
	DeliveryStatus string
	DriveFileID    string `json:"-"`
	// Sidecars are part of the certified render bundle. Empty is valid for old
	// cache rows and means a sidecar request must fall back to rendering.
	Sidecars []CachedSidecarArtifact
}

// CachedSidecarArtifact is the durable content identity for one render
// sidecar plus the location facts a warm cache needs to hand the worker the
// same certified bytes. SHA256 stays the identity; where those bytes live is
// the separate CachedSidecarLocation value, so no consumer can read a path as
// a second source of truth (media identity gate, one owner per fact).
type CachedSidecarArtifact struct {
	Kind        string `json:"kind"`
	Format      string `json:"format"`
	Language    string `json:"language"`
	StyleID     string `json:"style_id"`
	SHA256      string `json:"sha256"`
	SizeBytes   int64  `json:"size_bytes"`
	StorageKey  string `json:"storage_key,omitempty"`
	ArtifactURL string `json:"artifact_url,omitempty"`
	// Embedded without a tag on purpose: encoding/json flattens it, so the
	// persisted sidecars_json column keeps its existing `local_path` key while
	// the location fact lives in its own value instead of beside the identity.
	CachedSidecarLocation
}

// CachedSidecarLocation is the provider-location portion of a cached sidecar.
// LocalPath is accepted only when it points at the publisher's durable staging
// area; a per-job workspace path is never cacheable.
type CachedSidecarLocation struct {
	LocalPath string `json:"local_path,omitempty"`
}

// RenderCache is the port for the deterministic render cache.
type RenderCache interface {
	Get(ctx context.Context, fingerprint string) (*RenderCacheRecord, error)
	Put(ctx context.Context, rec *RenderCacheRecord) error
}

// RenderCacheByRender is the OPTIONAL destination-independent lookup used to
// reuse a certified render for another delivery. A cache that cannot answer it
// keeps the delivery-aware Get path only.
type RenderCacheByRender interface {
	GetByRender(ctx context.Context, renderFingerprint string) (*RenderCacheRecord, error)
}

// ErrCacheMiss is returned when no cache entry exists for a fingerprint.
var ErrCacheMiss = errors.New("clip.render cache: miss")
