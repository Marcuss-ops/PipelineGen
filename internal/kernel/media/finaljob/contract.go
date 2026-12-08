// Package finaljob owns the neutral contracts for the Producer-side
// final-job segment handoff. The capability builds the request and consumes
// the receipt; platform/media/finaljob implements the mechanics. Neither side
// owns the type, so the adapter does not import the scripts business package.
package finaljob

import (
	"context"
	"errors"

	scriptfinaljob "github.com/Marcuss-ops/PipelineGen/internal/kernel/script/finaljob"
)

// ErrFragmentNotCopyable marks a window that a negotiated (non-canonical)
// handoff promised to packet-copy but could not. The plan builder answers it by
// re-running the handoff under the canonical libx264 identity instead of failing
// the job: the slow lane is still correct, and it is always available.
var ErrFragmentNotCopyable = errors.New("final-job window is not packet-copyable under the handoff identity")

// VideoSegmentRequest identifies a complete non-stock source window that must
// be certified for the remote copy assembler. Stock-pool slots never enter
// this interface; the Master owns those sources.
type VideoSegmentRequest struct {
	SegmentID          string
	SourceAssetID      string
	SourceSHA256       string
	SourceInUS         int64
	SourceDurationUS   int64
	TimelineStartFrame int64
	FrameCount         int64
	TimelineRevision   int64
	TimelineSHA256     string
	PlacementTag       string
	ReuseFromSHA256    string
	ReuseFromURI       string
	// ExtradataSHA256 is the avcC (SPS/PPS) identity this handoff targets.
	// Every fragment of one assembly must carry the SAME decoder configuration,
	// because a `concat -c copy` writes only the first segment's avcC and the
	// remote gate rejects any later input whose parameter sets differ. The value
	// is negotiated once per handoff from the source bytes
	// (VideoSegmentIdentityNegotiator); empty means the canonical libx264
	// identity, which is the only safe choice for a mixed-lane plan.
	ExtradataSHA256 string
}

// VideoSegmentPreparer is the capability-facing port. The implementation lives
// in platform/media/finaljob; the interface and its DTOs live in the kernel.
type VideoSegmentPreparer interface {
	PrepareFinalJobVideoSegment(context.Context, scriptfinaljob.RuntimeAssetV1, VideoSegmentRequest) (scriptfinaljob.RuntimeAssetV1, error)
}

// VideoSegmentIdentityNegotiator is the optional port a preparer implements when
// it can decide, from the SOURCE BYTES, which single avcC every fragment of one
// handoff will carry. Returning the canonical libx264 identity (or an empty
// string) means "no packet-copy fast path": the preparer re-encodes each window
// into the canonical lane, which is the historical behaviour and stays the
// fallback. A non-canonical identity is a promise that every requested window is
// packet-copyable from bytes that already carry it.
type VideoSegmentIdentityNegotiator interface {
	NegotiateVideoSegmentIdentity(context.Context, []scriptfinaljob.RuntimeAssetV1, []VideoSegmentRequest) (string, error)
}

// SegmentPrepTiming records Producer-side preparation for the non-stock clip
// and overlay windows included in one final-job handoff. JSON tags are the
// receipt wire contract: moving the type must not rename a field.
type SegmentPrepTiming struct {
	Segments     int   `json:"segments,omitempty"`
	Reused       int   `json:"reused,omitempty"`
	Cached       int   `json:"cached,omitempty"`
	Derived      int   `json:"derived,omitempty"`
	Copied       int   `json:"copied,omitempty"`
	DownloadMS   int64 `json:"download_ms,omitempty"`
	EncodeMS     int64 `json:"encode_ms,omitempty"`
	VerifyMS     int64 `json:"verify_ms,omitempty"`
	PublishMS    int64 `json:"publish_ms,omitempty"`
	Bytes        int64 `json:"bytes,omitempty"`
	PaddedFrames int64 `json:"padded_frames,omitempty"`
	// NegotiationVeto names why the handoff could not keep one shared
	// non-canonical source identity and fell back to the canonical lane. Empty
	// means the negotiation found a shared identity (or was not needed). It is
	// diagnostics only: the canonical lane is always executable.
	NegotiationVeto string              `json:"negotiation_veto,omitempty"`
	Windows         []SegmentPrepWindow `json:"windows,omitempty"`
}

// SegmentPrepWindow identifies the work for one non-stock timeline placement.
// Paths are local diagnostics and never source stock.
type SegmentPrepWindow struct {
	SegmentID    string `json:"segment_id,omitempty"`
	SourceSHA256 string `json:"source_sha256,omitempty"`
	Normalized   bool   `json:"normalized,omitempty"`
	// Reason names WHY this window left the cheapest lane: a copied window is
	// silent, an encoded one states the fact that blocked the copy (avcC
	// identity, GOP grid, window range). It is diagnostics only; no decision
	// reads it, and its absence keeps older receipts byte-identical.
	Reason       string `json:"reason,omitempty"`
	Path         string `json:"path,omitempty"`
	Frames       int64  `json:"frames,omitempty"`
	DownloadMS   int64  `json:"download_ms,omitempty"`
	CopyMS       int64  `json:"copy_ms,omitempty"`
	EncodeMS     int64  `json:"encode_ms,omitempty"`
	VerifyMS     int64  `json:"verify_ms,omitempty"`
	PublishMS    int64  `json:"publish_ms,omitempty"`
	Bytes        int64  `json:"bytes,omitempty"`
	PaddedFrames int64  `json:"padded_frames,omitempty"`
}
