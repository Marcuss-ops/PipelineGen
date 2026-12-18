package finaljob

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
	kernelmedia "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
	segment "github.com/Marcuss-ops/PipelineGen/internal/kernel/media/finaljob"
	scriptfinaljob "github.com/Marcuss-ops/PipelineGen/internal/kernel/script/finaljob"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/observability"
	"golang.org/x/sync/singleflight"
)

const (
	// A fragment is a video-only assembly input: the final audio is a separate
	// asset, so VELOX_ASSEMBLY_READY_V1 (which pins one audio stream) would be a
	// certificate nobody can honour. The registered video-only profile describes
	// these bytes exactly; plan.Output keeps V1 for the assembled FILM.
	// The assembler's copy gate binds a prepared fragment to the profile IT
	// certifies against (VELOX_ASSEMBLY_READY_V1). r90 proved the coupling: with
	// VELOX_OVERLAY_VIDEO_ONLY_V1 on the fragment, the remote rejected the plan
	// (`segment "segment-0000" manifest binding is not exact`) even though the
	// bytes were exact (86/86 frame counts, durations, zero start). The
	// video-only profile keeps describing the RENDER ARTIFACT (plan
	// output_profile_id); the fragment certificate stays V1 until the gate
	// learns the video-only profile.
	finalJobSegmentProfile = kernelmedia.AssemblyMediaContractID
	finalJobSegmentMaxSize = int64(2 << 30)
	// Four lanes keep the fragment encode inside the CPU budget the map
	// compositor and the GPU lanes already use on the same host while cutting
	// the serial handoff to roughly a quarter.
	defaultFinalJobFragmentLanes = 4
	maxFinalJobFragmentLanes     = 16
	// finalJobFragmentFormatVersion is part of every cache key. It changes when
	// the BYTES of a fragment can change for the same work — the container of a
	// tagged placement did (v2) — so a cache written by an older build can never
	// answer for the newer layout. Bumping it costs one re-encode of the corpus.
	// v4: a duplicate placement is now DERIVED from the certified object by a
	// packet-copy remux instead of being encoded a second time.
	// v5 distinguishes the actual encoder selected by the codec override.
	// v6 separates optional packet-copy windows from encoded fragments.
	// v7: the key no longer carries the producing path (copy vs encode), which
	// was a distinction without a difference for the certified bytes.
	// v8: copy and remux force a zero start timestamp, so the same window can
	// produce different container bytes than v7.
	// v9: distinguish a copy-enabled request from encode-only work so an A/B
	// cannot silently return a cached artifact produced by the other path.
	// v10: a source whose avcC is not the canonical one is no longer packet
	// copied, it is encoded, so the same work key now produces different bytes
	// (the canonical SPS/PPS the remote mux requires).
	// v11: the fragment identity is the handoff's negotiated avcC, not a global
	// constant, so the same window can now legitimately produce either lane's
	// bytes. Keeping them apart stops a canonical entry from answering a
	// negotiated copy (and vice versa).
	// v12: runtime encoding is forbidden; discard fragments produced by the
	// previous encode fallback and only reuse/copy certified source bytes.
	finalJobFragmentFormatVersion = 12
)

// finalJobDelivery is the ONE declaration of a fragment's delivery geometry.
// The encoder filters, the source census, the reuse gate and the receipt all
// read it from the kernel media contract instead of restating 1920x1080 / 24 /
// yuv420p: a second copy of that rule is exactly how a window and the
// certificate that describes it drift apart.
var finalJobDelivery = kernelmedia.DefaultAssemblyMediaContract()

// The frame math derives from that same contract, so a change to the contract
// moves the GOP grid and the microsecond conversion with it.
var (
	finalJobSegmentFPS = int64(finalJobDelivery.FPS.Num)
	finalJobSegmentGOP = int64(finalJobDelivery.KeyframeInterval)
)

// finalJobDeliveryMatches reports whether an observed stream already carries the
// contract's delivery geometry. The source census and the fragment probe share
// this ONE comparison, so the encoder cannot "normalize" a source that the
// reuse gate already accepted as conformant.
// finalJobDeliveryLevelCode is the H.264 level as ffprobe reports it (40 for
// "4.0"), derived from the contract so the census and the muxer share one level.
func finalJobDeliveryLevelCode() int {
	code, err := strconv.Atoi(strings.ReplaceAll(finalJobDelivery.VideoLevel, ".", ""))
	if err != nil {
		return 0
	}
	return code
}

func finalJobDeliveryMatches(width, height int, avgFPS, pixelFmt string) bool {
	return width == finalJobDelivery.Width && height == finalJobDelivery.Height &&
		avgFPS == fmt.Sprintf("%d/%d", finalJobDelivery.FPS.Num, finalJobDelivery.FPS.Den) &&
		pixelFmt == finalJobDelivery.PixelFormat
}

// SegmentPreparer creates only timeline fragments, never the final
// video. Inputs that already carry a complete, trusted assembly certificate
// are reused or packet-copied; incompatible sources fail closed and must be
// normalized before a job is submitted. Worker 51 receives only HTTPS,
// copy-ready pieces.
// ObjectPublisher is the platform-side port for the HTTPS Objectstore
// publication the fragment lane already performs. The composition root
// injects the scripts implementation so the adapter never imports it.
type ObjectPublisher interface {
	PublishLocalObjectVerified(context.Context, string, string, string, int64) (map[string]any, error)
}

// PublishFunc adapts a plain function to ObjectPublisher.
type PublishFunc func(context.Context, string, string, string, int64) (map[string]any, error)

func (f PublishFunc) PublishLocalObjectVerified(ctx context.Context, preferredID, path, sha string, sizeBytes int64) (map[string]any, error) {
	return f(ctx, preferredID, path, sha, sizeBytes)
}

type SegmentPreparer struct {
	ffmpeg string
	policy kernelmedia.EncoderPolicy
	client *http.Client
	// cacheDir holds certified fragments keyed by their WORK identity (source
	// bytes + source in-point + frame count + encoder policy). Empty disables
	// reuse, which is how an A/B run measures the cache itself.
	cacheDir string
	// lanes bounds how many fragments may be prepared at once.
	lanes int
	// publisher is injected by the composition root; nil fails closed before
	// any fragment bytes are uploaded.
	publisher ObjectPublisher

	// stats accumulates the measured phase cost of every fragment this
	// preparer produced, so the receipt can say whether the local handoff is
	// dominated by transferring sources or by encoding windows instead of
	// leaving one opaque number. It is diagnostics only: no decision reads it.
	mu    sync.Mutex
	stats finalJobSegmentStats
	// sources serializes the one download of a given source hash. Several
	// fragments are windows of the SAME asset, and downloading the whole source
	// again for each window is a repeated identical transfer, not work.
	sourcesMu sync.Mutex
	sources   map[string]*sync.Mutex
	// certificates memoizes the source census by content hash. Every window of
	// one source asks the same question ("are these bytes really
	// VELOX_ASSEMBLY_READY_V1 with a closed fixed GOP?") and the answer cannot
	// change within a run: the source is content-addressed. Probing it once per
	// source is what makes a copied window cheaper than an encoded one.
	certificatesMu sync.Mutex
	certificates   map[string]finalJobSourceCensus
	// censusFlights makes the first probe for one content identity shared by
	// all lanes. The map above handles completed results; this group handles
	// callers that arrive while the same ffprobe is still running.
	censusFlights singleflight.Group
	// verifier is the shared digest policy applied to this preparer's
	// local artifacts. It avoids rereading an immutable cache hit for every
	// placement while invalidating whenever size or mtime changes.
	verifier *digest.Verifier
	// fragmentLocks coalesces identical cacheable work within this preparer.
	// Entries are removed when the last holder or waiter leaves.
	fragmentLocksMu sync.Mutex
	fragmentLocks   map[string]*finalJobFragmentLock
	// paths maps a certified fragment's SHA-256 to the local file that holds
	// its bytes in this process. A duplicate placement is normally derived
	// from a fragment produced seconds earlier by the same run, so the bytes
	// never have to cross the network a second time.
	pathsMu sync.Mutex
	paths   map[string]string
	// scopeSeq allocates the identity of one handoff, so the counters a receipt
	// publishes cannot mix in another run's work when two handoffs share this
	// preparer.
	scopeSeq atomic.Uint64
	// scoped holds one accumulator per live handoff. The aggregate above stays a
	// log surface only: a receipt reads its own entry, never the difference of
	// two process-wide snapshots that a concurrent handoff can move in between.
	scoped map[uint64]finalJobSegmentStats
}

// The producing lanes a window can take. They are the receipt's vocabulary, so
// they are constants instead of free strings.
const (
	finalJobWindowReuse   = "reuse"
	finalJobWindowCache   = "cache"
	finalJobWindowCopy    = "copy"
	finalJobWindowEncode  = "encode"
	finalJobWindowDerived = "derived"
)

// Why a window left the cheapest lane. A count of encodes answers "how much",
// never "why": these reasons are the per-placement answer, and they are the only
// way the residual cost of a handoff is measurable from its receipt.
const (
	finalJobReasonCopyDisabled     = "copy_disabled"
	finalJobReasonCopyFailed       = "copy_failed"
	finalJobReasonOffGOPGrid       = "off_gop_grid"
	finalJobReasonWindowPastSource = "window_past_source"
	finalJobReasonSourceProbe      = "source_probe_failed"
	finalJobReasonSourceContract   = "source_stream_contract"
	finalJobReasonSourceDecoder    = "source_decoder_configuration"
	finalJobReasonSourceGOP        = "source_gop_not_closed"
	// Negotiation-only vetoes: they explain why a handoff never even asked the
	// copy lane, so they are distinct from a window's copy-miss reason.
	finalJobReasonNegotiationSource = "source_identity_unusable"
	finalJobReasonNegotiationMixed  = "mixed_extradata"
)

// observeCopyMiss records the bounded reason a segment was refused by the copy
// lane. It is the alertable half of the receipt: the metric answers "how often,
// by which fact" without parsing job errors.
func observeCopyMiss(reason string) {
	if strings.TrimSpace(reason) == "" {
		return
	}
	observability.FinalJobCopyMissReasonTotal.WithLabelValues(reason).Inc()
}

// finalJobCopyMissReason names the fact that forced a window out of the copy
// lane. It reads the same facts the gate above read, so the receipt can never
// claim a reason the decision did not use.
func finalJobCopyMissReason(request segment.VideoSegmentRequest, census finalJobSourceCensus, ok bool, identity string) string {
	switch {
	case !finalJobCopyWindowsEnabled():
		return finalJobReasonCopyDisabled
	case !finalJobWindowOnGOPGrid(request):
		return finalJobReasonOffGOPGrid
	case !ok:
		return finalJobReasonSourceProbe
	}
	if reason := census.encodeReason(identity); reason != "" {
		return reason
	}
	start := (request.SourceInUS / 2_000_000) * finalJobSegmentGOP
	if start+request.FrameCount > census.frames {
		return finalJobReasonWindowPastSource
	}
	return finalJobReasonCopyFailed
}

// FragmentLanes reads VELOX_FINAL_JOB_PREPARE_LANES: how many fragments
// are prepared at once. The work is independent per fragment, so lanes only
// trade wall time for CPU; 0 or a malformed value is a configuration error, not
// a silent default.
func FragmentLanes() (int, error) {
	raw := strings.TrimSpace(os.Getenv("VELOX_FINAL_JOB_PREPARE_LANES"))
	if raw == "" {
		return defaultFinalJobFragmentLanes, nil
	}
	lanes, err := strconv.Atoi(raw)
	if err != nil || lanes < 1 || lanes > maxFinalJobFragmentLanes {
		return 0, fmt.Errorf("VELOX_FINAL_JOB_PREPARE_LANES must be an integer between 1 and %d, got %q", maxFinalJobFragmentLanes, raw)
	}
	return lanes, nil
}

// finalJobCopyWindowsEnabled reports whether an aligned certified window may be
// extracted by packet copy instead of being encoded again. Copy is the default
// because it produces the same pictures for a fraction of the cost and every
// copy is still verified before it is published; VELOX_FINAL_JOB_COPY_CERTIFIED_WINDOWS
// exists only to measure the two paths against each other in an A/B run.
// A malformed value is not a silent enable: it falls back to the encoded path.
func finalJobCopyWindowsEnabled() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("VELOX_FINAL_JOB_COPY_CERTIFIED_WINDOWS"))) {
	case "", "1", "true", "on", "enabled", "yes":
		return true
	default:
		return false
	}
}

func NewSegmentPreparer(ffmpeg string, _ kernelmedia.EncoderPolicy, cacheDir string, lanes int, publishers ...ObjectPublisher) *SegmentPreparer {
	if lanes < 1 {
		lanes = 1
	}
	// The fragment certificate is the canonical libx264 avcC, so this lane
	// must never inherit the user-facing renderer policy: production may select
	// h264_nvenc, which cannot emit those parameter sets. Pinning here keeps a
	// configuration change from turning every handoff into a late failure.
	policy := kernelmedia.EncoderPolicy{
		Codec:  kernelmedia.CanonicalVideoCodec,
		Preset: kernelmedia.CanonicalVideoPreset,
		CRF:    kernelmedia.CanonicalVideoCRF,
	}
	var publisher ObjectPublisher
	if len(publishers) > 0 {
		publisher = publishers[0]
	}
	return &SegmentPreparer{
		publisher: publisher,
		ffmpeg:    strings.TrimSpace(ffmpeg),
		policy:    policy,
		client:    &http.Client{Timeout: 20 * time.Minute},
		cacheDir:  strings.TrimSpace(cacheDir),
		lanes:     lanes,
		verifier:  digest.Shared(),
	}
}

// publishVerified is the only upload path of the fragment lane. It fails
// closed when the composition root did not inject a publisher.
func (p *SegmentPreparer) publishVerified(ctx context.Context, preferredID, path, sha string, sizeBytes int64) (map[string]any, error) {
	if p == nil || p.publisher == nil {
		return nil, fmt.Errorf("final_job segment publisher is not configured")
	}
	return p.publisher.PublishLocalObjectVerified(ctx, preferredID, path, sha, sizeBytes)
}

// Parallelism lets the plan builder prepare independent fragments concurrently;
// it never changes WHICH fragments are prepared or in what order they bind.
func (p *SegmentPreparer) Parallelism() int {
	if p == nil || p.lanes < 1 {
		return 1
	}
	return p.lanes
}

func (p *SegmentPreparer) PrepareFinalJobVideoSegment(ctx context.Context, source scriptfinaljob.RuntimeAssetV1, request segment.VideoSegmentRequest) (scriptfinaljob.RuntimeAssetV1, error) {
	sourceMap, err := source.Map()
	if err != nil {
		return scriptfinaljob.RuntimeAssetV1{}, fmt.Errorf("decode final_job segment source: %w", err)
	}
	prepared, err := p.prepareFinalJobVideoSegmentMap(ctx, sourceMap, request)
	if err != nil || prepared == nil {
		return scriptfinaljob.RuntimeAssetV1{}, err
	}
	return scriptfinaljob.RuntimeAssetFromMap(prepared)
}

// reuseExactPreparedFragment returns the prepared reference when the incoming
// source already IS the exact certified fragment for this window. It only
// changes the per-segment identity: the signed URL is bound to the immutable
// hash-addressed object, not to asset_id.
//
// Split out of prepareFinalJobVideoSegmentMap so the entry point stays inside
// the complexity budget while this rule keeps one purpose.
func (p *SegmentPreparer) reuseExactPreparedFragment(
	ctx context.Context,
	source map[string]any,
	request segment.VideoSegmentRequest,
	assetID, inputSHA string,
	inputSize, durationUS int64,
) (map[string]any, bool) {
	if request.PlacementTag != "" || !finalJobSourceIsExactPreparedFragment(source, request, durationUS) {
		return nil, false
	}
	ref := make(map[string]any, len(source)+1)
	for key, value := range source {
		if key == "drive_file_id" || key == "url" || key == "local_path" {
			continue
		}
		ref[key] = value
	}
	ref["asset_id"] = assetID
	// Reuse costs no phase time, but it is counted so a handoff that prepared
	// nothing cannot be mistaken for one that encoded cheaply.
	return p.finishFragment(ctx, request, ref, stringValue(source["role"]), inputSHA, inputSize, durationUS,
		finalJobSegmentWindow{
			segmentID: request.SegmentID, sourceSHA: inputSHA, path: finalJobWindowReuse,
			frames: request.FrameCount, bytes: inputSize,
		},
		func(s *finalJobSegmentStats) { s.segments++; s.reused++ }), true
}

func (p *SegmentPreparer) prepareFinalJobVideoSegmentMap(ctx context.Context, source map[string]any, request segment.VideoSegmentRequest) (map[string]any, error) {
	if p == nil || p.client == nil {
		return nil, fmt.Errorf("local fragment encoder is unavailable")
	}
	if request.FrameCount <= 0 || request.SourceInUS < 0 || request.SourceDurationUS <= 0 || request.TimelineStartFrame < 0 || request.TimelineRevision <= 0 || len(request.TimelineSHA256) != 64 {
		return nil, fmt.Errorf("segment has invalid source or timeline bounds")
	}
	inputID := strings.TrimSpace(stringValue(source["asset_id"]))
	inputSHA := strings.ToLower(strings.TrimSpace(stringValue(source["sha256"])))
	inputSize := int64Value(source["size_bytes"])
	sourceURL := strings.TrimSpace(stringValue(source["source_uri"]))
	if sourceURL == "" {
		sourceURL = strings.TrimSpace(stringValue(source["url"]))
	}
	if inputID == "" || len(inputSHA) != 64 || inputSize <= 0 || !strings.HasPrefix(strings.ToLower(sourceURL), "https://") {
		return nil, fmt.Errorf("source asset is missing an immutable HTTPS identity")
	}
	assetID := finalJobPreparedAssetID(request, inputSHA)
	durationUS := kernelmedia.FrameDurationUS(request.FrameCount)
	if strings.TrimSpace(request.PlacementTag) != "" && len(strings.TrimSpace(request.ReuseFromSHA256)) == 64 {
		// A second placement of bytes this run already certified. Encoding the
		// same window again produces the same pictures at full encode cost, so
		// the placement is DERIVED: the certified bitstream is copied into a
		// distinct container. Same frames, new bytes, no second render.
		return p.derivePlacement(ctx, request, assetID, durationUS, stringValue(source["role"]))
	}
	if ref, ok := p.reuseExactPreparedFragment(ctx, source, request, assetID, inputSHA, inputSize, durationUS); ok {
		return ref, nil
	}
	// Cache: the same source bytes, window, encoder policy and requested
	// preparation path are the same fragment. Keeping copy-enabled and
	// encode-only identities separate prevents a warm cache from masking an A/B
	// change in the operation being measured.
	codec, _, err := p.fragmentEncoderSettings()
	if err != nil {
		return nil, err
	}
	copyCandidate := finalJobWindowOnGOPGrid(request) && finalJobCopyWindowsEnabled()
	cacheKey := p.fragmentWorkKey(request, inputSHA, codec)
	if p.cacheDir != "" {
		unlock, err := p.lockFragment(ctx, cacheKey)
		if err != nil {
			return nil, err
		}
		defer unlock()
	}
	cacheStarted := time.Now()
	identity := finalJobFragmentExtradata(request)
	if cachedPath, cachedSHA, cachedSize, ok := p.cachedFragment(cacheKey, request.FrameCount, durationUS, identity); ok {
		// cachedFragment already obtained the identity from the kernel verifier;
		// publishing must not read and digest the same bytes a second time.
		if ref, publishErr := p.publishVerified(ctx, assetID, cachedPath, cachedSHA, cachedSize); publishErr == nil {
			elapsed := time.Since(cacheStarted).Milliseconds()
			// The bytes are on this disk: a duplicate placement later in the
			// same run derives its object from them, not from the network.
			p.rememberFragmentPath(cachedSHA, cachedPath)
			return p.finishFragment(ctx, request, ref, stringValue(source["role"]), cachedSHA, cachedSize, durationUS,
				finalJobSegmentWindow{
					segmentID: request.SegmentID, sourceSHA: inputSHA, path: finalJobWindowCache,
					frames: request.FrameCount, publishMS: elapsed, bytes: cachedSize,
				},
				func(s *finalJobSegmentStats) { s.segments++; s.cached++; s.publishMS += elapsed }), nil
		}
	}

	tmpDir, err := os.MkdirTemp("", "velox-final-fragment-")
	if err != nil {
		return nil, fmt.Errorf("create fragment staging directory: %w", err)
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()
	// The producer just wrote this source on the same host: prefer its
	// local_path when digest and size match instead of paying an HTTPS
	// round-trip for bytes we already own. A stale local file falls back to
	// the network inside stagedSourceLocalFirst.
	sourcePath, downloaded, err := p.stagedSourceLocalFirst(ctx, sourceURL, inputSHA, inputSize, stringValue(source["local_path"]), tmpDir)
	if err != nil {
		return nil, err
	}
	outPath := filepath.Join(tmpDir, "fragment.mp4")
	var encoded, verified time.Duration
	var paddedFrames int64
	copied := false
	normalized := false
	// The census is both the copy gate and the frame authority for padding, so
	// it is asked once per source whether or not a packet copy is considered.
	// Declarations are not proof: the bytes decide, not the metadata block.
	censusStarted := time.Now()
	census, censusOK := p.sourceCensus(ctx, inputSHA, sourcePath)
	verified += time.Since(censusStarted)
	if copyCandidate {
		start := (request.SourceInUS / 2_000_000) * finalJobSegmentGOP
		if censusOK && census.certifiedFor(identity) && start+request.FrameCount <= census.frames {
			// The certificate of a copied window is DERIVED, never re-probed:
			// the census already proved the closed fixed GOP, the first keyframe
			// and the packet count of these bytes, and the window starts on a
			// GOP boundary, so a packet copy cannot change the pictures, the
			// cadence or the frame count. A second ffprobe here would just
			// repeat the census it ran one line above.
			started := time.Now()
			copyErr := p.copyCertifiedWindow(ctx, sourcePath, outPath, request)
			encoded += time.Since(started)
			copied = copyErr == nil
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}
	reason := ""
	if !copied {
		reason = finalJobCopyMissReason(request, census, censusOK, identity)
		observeCopyMiss(reason)
		// Runtime preparation is copy-only. Normalizing a source here would
		// consume local CPU and could produce bytes whose SPS/PPS differs from
		// the handoff identity. Normalize and certify sources during ingest;
		// then retry with a new source SHA.
		sourceAssetID := strings.TrimSpace(stringValue(source["source_asset_id"]))
		if sourceAssetID == "" {
			sourceAssetID = assetID
		}
		sourceDriveID := strings.TrimSpace(stringValue(source["source_drive_file_id"]))
		if sourceDriveID == "" {
			sourceDriveID = strings.TrimSpace(stringValue(source["drive_file_id"]))
		}
		return nil, finalJobLocalEncodeForbiddenDetailed(request, sourceAssetID, sourceDriveID, inputSHA, reason, census, identity, stringValue(source["profile_id"]), stringValue(source["role"]))
	}
	sha, size, err := p.verifyLocalFile(outPath)
	if err != nil {
		return nil, fmt.Errorf("hash prepared fragment: %w", err)
	}
	// Certify the exact bytes before either publication or cache insertion.
	// Hash integrity alone says nothing about the decoder configuration.
	probe, probeErr := probeFinalJobFragment(ctx, outPath)
	if probeErr != nil {
		return nil, fmt.Errorf("certify prepared fragment before publication: %w", probeErr)
	}
	if err := probe.certifyFragment(identity, request.FrameCount); err != nil {
		return nil, fmt.Errorf("certify prepared fragment before publication: %w", err)
	}
	publishStarted := time.Now()
	ref, err := p.publishVerified(ctx, assetID, outPath, sha, size)
	if err != nil {
		return nil, fmt.Errorf("publish prepared fragment to HTTPS Objectstore: %w", err)
	}
	published := time.Since(publishStarted)
	p.storeFragment(cacheKey, outPath, sha, size, request.FrameCount, durationUS, identity)
	if p.cacheDir != "" {
		p.rememberFragmentPath(sha, filepath.Join(p.cacheDir, cacheKey[:2], cacheKey+".mp4"))
	}
	// One record per produced window. The producing lane is what separates the
	// copy lever from the encoder; `encoded` above deliberately counts both so
	// the aggregate keeps one meaning per field.
	window := finalJobSegmentWindow{
		segmentID: request.SegmentID, sourceSHA: inputSHA, normalized: normalized, path: finalJobWindowEncode,
		reason: reason, frames: request.FrameCount, downloadMS: downloaded.Milliseconds(),
		verifyMS: verified.Milliseconds(), publishMS: published.Milliseconds(), bytes: size,
		paddedFrames: paddedFrames,
	}
	if copied {
		window.path = finalJobWindowCopy
		window.copyMS = encoded.Milliseconds()
	} else {
		window.encodeMS = encoded.Milliseconds()
	}
	return p.finishFragment(ctx, request, ref, stringValue(source["role"]), sha, size, durationUS, window,
		func(s *finalJobSegmentStats) {
			s.segments++
			if copied {
				s.copied++
			}
			s.paddedFrames += paddedFrames
			s.downloadMS += downloaded.Milliseconds()
			s.encodeMS += encoded.Milliseconds()
			s.verifyMS += verified.Milliseconds()
			s.publishMS += published.Milliseconds()
			s.bytes += size
		}), nil
}

// finalJobLocalEncodeForbidden is the copy-only lane's ONE refusal. Runtime
// preparation never re-encodes: a source that is not copyable must be
// normalized and certified off-runtime, then retried with a new source SHA.
// The message names the segment, the asset and the bounded reason so an
// operator can act without opening the receipt.
func finalJobLocalEncodeForbidden(request segment.VideoSegmentRequest, assetID, driveID, sha, reason string) error {
	return finalJobLocalEncodeForbiddenDetailed(request, assetID, driveID, sha, reason, finalJobSourceCensus{}, "", "", "")
}

// finalJobLocalEncodeForbiddenDetailed keeps every fact an operator needs to
// diagnose a refusal before the mux: segment, source digest, required and
// measured avcC, profile, provenance and the requested window. The compact
// wrapper above stays source-compatible for existing callers/tests.
func finalJobLocalEncodeForbiddenDetailed(request segment.VideoSegmentRequest, assetID, driveID, sha, reason string, census finalJobSourceCensus, identity, profile, role string) error {
	detail := ""
	if strings.TrimSpace(identity) != "" || strings.TrimSpace(census.extradataSHA256) != "" {
		detail = fmt.Sprintf(" required_avcc=%s measured_avcc=%s", firstNonEmptyFinalJobValue(identity, kernelmedia.CanonicalVideoExtradataSHA256), census.extradataSHA256)
	}
	if strings.TrimSpace(profile) != "" {
		detail += " profile=" + strings.TrimSpace(profile)
	}
	if strings.TrimSpace(role) != "" {
		detail += " provenance=" + strings.TrimSpace(role)
	}
	detail += fmt.Sprintf(" window=[%d,%d) frames=%d", request.SourceInUS, request.SourceInUS+request.FrameCount, request.FrameCount)
	return fmt.Errorf("LOCAL_ENCODE_FORBIDDEN: segment %q asset %s drive_file_id %s source_sha256 %s is not copyable (%s);%s; normalize and certify the source off-runtime", request.SegmentID, assetID, driveID, sha, reason, detail)
}

func firstNonEmptyFinalJobValue(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

// finishFragment is the ONE exit of every fragment-producing lane: it stamps the
// plan reference, names the producing role, and attributes the work to the
// handoff that asked for it. Keeping reuse, cache, derived placement and fresh
// production on this path is what stops the reference shape and the receipt
// from drifting when one lane changes.
func (p *SegmentPreparer) finishFragment(
	ctx context.Context,
	request segment.VideoSegmentRequest,
	base map[string]any,
	role, sha string,
	size, durationUS int64,
	window finalJobSegmentWindow,
	update func(*finalJobSegmentStats),
) map[string]any {
	prepared := finalJobPreparedRef(base, sha, size, durationUS, request)
	prepared["role"] = role
	p.record(ctx, update)
	p.recordWindow(ctx, window)
	return prepared
}

var _ segment.VideoSegmentPreparer = (*SegmentPreparer)(nil)

// --- per-source census: one probe per content identity ---

// The per-source census: the one probe that answers whether a window of these bytes can
// be cut by packet copy, shared by every window of the same source.
// sourceCensus answers "can a window of this source be cut by
// packet copy?" and it is derived, never declared: the frame count comes from
// the packets, the GOP cadence from the packet flags, the stream contract from
// the stream header, and the decoder configuration from the bytes themselves
// (the avcC the remote copy-only mux compares exactly). A source whose metadata
// claims VELOX_ASSEMBLY_READY_V1 but whose bytes do not is not copyable, and a
// source that declares nothing but whose bytes are conformant is.
func (p *SegmentPreparer) sourceCensus(ctx context.Context, sha, path string) (finalJobSourceCensus, bool) {
	key := strings.ToLower(strings.TrimSpace(sha))
	p.certificatesMu.Lock()
	census, ok := p.certificates[key]
	p.certificatesMu.Unlock()
	if ok {
		return census, true
	}
	value, err, _ := p.censusFlights.Do(key, func() (any, error) {
		// Another lane may have completed the census after our first lookup.
		p.certificatesMu.Lock()
		cached, found := p.certificates[key]
		p.certificatesMu.Unlock()
		if found {
			return cached, nil
		}
		probe, probeErr := probeFinalJobFragment(ctx, path)
		if probeErr != nil {
			return nil, probeErr
		}
		if err := ctx.Err(); err != nil {
			// Cancellation says nothing about the bytes; do not memoize it.
			return nil, err
		}
		result := finalJobSourceCensus{
			frames:             probe.frames(),
			extradataSHA256:    strings.ToLower(strings.TrimSpace(probe.extradataSHA256)),
			sourceOK:           probe.sourceContractOK(),
			gopOK:              probe.gopCloses(probe.frames()),
			needsNormalization: probe.needsDeliveryGeometry(),
		}
		p.certificatesMu.Lock()
		if p.certificates == nil {
			p.certificates = make(map[string]finalJobSourceCensus)
		}
		p.certificates[key] = result
		p.certificatesMu.Unlock()
		return result, nil
	})
	if err != nil {
		return finalJobSourceCensus{}, false
	}
	census, ok = value.(finalJobSourceCensus)
	if !ok {
		return finalJobSourceCensus{}, false
	}
	return census, true
}

// finalJobSourceCensus is what one ffprobe of a SOURCE established. The facts
// are kept apart instead of collapsed into one boolean so the copy gate can
// answer "can these bytes be cut for THIS handoff?" and the receipt can name the
// fact that blocked it.
type finalJobSourceCensus struct {
	frames int64
	// extradataSHA256 is the decoder configuration the bytes actually carry.
	extradataSHA256 string
	// sourceOK is the stream contract: delivery geometry and cadence, one video
	// stream, high 4.0, no B-frames, zero start, packets agree with the header.
	sourceOK bool
	// gopOK is the closed fixed GOP: an IDR at frame 0 and at every boundary.
	gopOK              bool
	needsNormalization bool
}

// certifiedFor reports whether a window of these bytes can be packet-copied into
// an assembly whose fragments all carry identity.
func (c finalJobSourceCensus) certifiedFor(identity string) bool {
	return c.sourceOK && c.gopOK && strings.EqualFold(c.extradataSHA256, identity)
}

// encodeReason names the first fact that blocks a packet copy. It is the
// receipt's answer to "why did this placement cost an encode?", ordered by the
// blocker an operator can act on: a foreign decoder configuration is a plan-level
// negotiation problem, a stream-contract or GOP failure is a source problem.
func (c finalJobSourceCensus) encodeReason(identity string) string {
	switch {
	case !strings.EqualFold(c.extradataSHA256, identity):
		return finalJobReasonSourceDecoder
	case !c.sourceOK:
		return finalJobReasonSourceContract
	case !c.gopOK:
		return finalJobReasonSourceGOP
	}
	return ""
}

// Package-local aliases over the one final-job coercion family. Keeping them
// here avoids adding another file to the wiring hotspot.
var (
	stringValue = scriptfinaljob.String
	int64Value  = scriptfinaljob.Int64
	boolFromAny = scriptfinaljob.Bool
)
