package finaljob

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	kerneldigest "github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
	kernelmedia "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
	segment "github.com/Marcuss-ops/PipelineGen/internal/kernel/media/finaljob"
	scriptfinaljob "github.com/Marcuss-ops/PipelineGen/internal/kernel/script/finaljob"
)

// Handoff stream identity: the ONE avcC (SPS/PPS) every fragment of an assembly
// carries.
//
// The remote assembler concatenates by packet copy, and a `concat -c copy`
// writes only the FIRST input's decoder configuration. Every later input is
// decoded with it, so a plan that mixes two avcC identities produces the
// green/rainbow flash defect the assembly contract names. The remote gate
// therefore requires all inputs to agree with each other — it does not require
// them to agree with libx264. The Producer used to require the libx264 identity
// unconditionally, which rejected every clip the renderer had already produced
// with NVENC and forced a full second encode per segment.
//
// The identity is now negotiated per handoff from the source bytes: when every
// window can be cut by packet copy from bytes that all carry one avcC, the
// fragments are copied and keep it; otherwise the handoff falls back to the
// canonical libx264 lane, which the local encoder can always produce.

// finalJobNormalizeExtradata resolves a requested identity. An empty value means
// the canonical libx264 lane; anything that is not a valid SHA-256 is ignored
// rather than trusted, so a malformed identity can never become a wildcard.
func finalJobNormalizeExtradata(identity string) string {
	if id := strings.ToLower(strings.TrimSpace(identity)); kerneldigest.IsCanonicalSHA256(id) {
		return id
	}
	return kernelmedia.CanonicalVideoExtradataSHA256
}

// finalJobFragmentExtradata is the avcC identity a request targets.
func finalJobFragmentExtradata(request segment.VideoSegmentRequest) string {
	return finalJobNormalizeExtradata(request.ExtradataSHA256)
}

// finalJobSourceIdentity is what negotiation learned about one SOURCE (not one
// window): the bytes every window of it would be copied from. Copyable is the
// byte census verdict, never a declaration.
type finalJobSourceIdentity struct {
	SHA256    string
	Extradata string
	Frames    int64
	Copyable  bool
}

// finalJobNegotiateIdentity picks the avcC the whole handoff will carry, falling
// back to the canonical identity whenever no single non-canonical stream can
// serve every window. It is pure, so the rule is pinned without ffmpeg. The
// second return is the veto: empty when a shared identity was found, otherwise
// the fact that made the canonical lane necessary.
func finalJobNegotiateIdentity(sources []finalJobSourceIdentity, requests []segment.VideoSegmentRequest) (string, string) {
	canonical := kernelmedia.CanonicalVideoExtradataSHA256
	if len(sources) == 0 || len(requests) == 0 {
		return canonical, ""
	}
	bySHA := make(map[string]finalJobSourceIdentity, len(sources))
	shared := ""
	for _, source := range sources {
		sha := strings.ToLower(strings.TrimSpace(source.SHA256))
		if !source.Copyable || source.Frames <= 0 || !kerneldigest.IsCanonicalSHA256(source.Extradata) {
			return canonical, finalJobReasonNegotiationSource
		}
		bySHA[sha] = source
		if shared == "" {
			shared = source.Extradata
		} else if shared != source.Extradata {
			// Two producers rendered this plan: one of the two lanes has to be
			// re-encoded, and only the local encoder knows how to emit x264.
			return canonical, finalJobReasonNegotiationMixed
		}
	}
	if shared == "" {
		return canonical, finalJobReasonNegotiationMixed
	}
	// A packet copy can only start on a GOP boundary and only read bytes that
	// exist. Any other window needs a real encode, which the copy lane cannot do
	// under a foreign identity, so the whole handoff drops to the canonical one.
	for _, request := range requests {
		if !finalJobWindowOnGOPGrid(request) {
			return canonical, finalJobReasonOffGOPGrid
		}
		source := bySHA[strings.ToLower(strings.TrimSpace(request.SourceSHA256))]
		start := (request.SourceInUS / 2_000_000) * finalJobSegmentGOP
		if source.Frames <= 0 || start+request.FrameCount > source.Frames {
			return canonical, finalJobReasonWindowPastSource
		}
	}
	return shared, ""
}

// finalJobNegotiationProbe is one UNCERTIFIED source that must be inspected
// before the handoff identity can be negotiated. Certified render artifacts
// never enter this list: their certificate already answers every question the
// probe would ask.
type finalJobNegotiationProbe struct {
	sha       string
	url       string
	localPath string
	size      int64
}

// finalJobCertifiedSourceIdentity reads the certificate a rendered artifact
// already carries instead of re-deriving it from bytes. A clip.render output
// certifies its profile, avcC, frame count, closed GOP and first keyframe; the
// final-job lane used to download and ffprobe that same file anyway, which was
// the dominant cost of negotiating a longform handoff.
//
// The projection is fail-closed: the profile must be one the renderer
// certifies, every copy fact must be true, the avcC must be a canonical digest,
// and any optional fact that IS present must agree with the delivery contract.
// A declaration that contradicts the contract falls back to the byte probe,
// never into a packet copy.
func finalJobCertifiedSourceIdentity(source scriptfinaljob.RuntimeAssetV1) (finalJobSourceIdentity, bool) {
	sha := strings.ToLower(strings.TrimSpace(source.SHA256))
	if len(sha) != 64 {
		return finalJobSourceIdentity{}, false
	}
	profile := finalJobAdditionalString(source, "profile_id")
	if !strings.EqualFold(profile, kernelmedia.AssemblyMediaContractID) &&
		!strings.EqualFold(profile, kernelmedia.OverlayVideoOnlyProfileID) {
		return finalJobSourceIdentity{}, false
	}
	if !finalJobAdditionalBool(source, "copy_eligible") ||
		!finalJobAdditionalBool(source, "first_frame_keyframe") ||
		!finalJobAdditionalBool(source, "closed_gop") {
		return finalJobSourceIdentity{}, false
	}
	extradata := strings.ToLower(strings.TrimSpace(finalJobAdditionalString(source, "extradata_sha256")))
	if !kerneldigest.IsCanonicalSHA256(extradata) {
		return finalJobSourceIdentity{}, false
	}
	frames := finalJobAdditionalInt64(source, "frame_count")
	if frames <= 0 {
		return finalJobSourceIdentity{}, false
	}
	if durationUS := finalJobAdditionalInt64(source, "duration_us"); durationUS > 0 && durationUS != kernelmedia.FrameDurationUS(frames) {
		return finalJobSourceIdentity{}, false
	}
	if width := finalJobAdditionalInt64(source, "width"); width != 0 && width != int64(finalJobDelivery.Width) {
		return finalJobSourceIdentity{}, false
	}
	if height := finalJobAdditionalInt64(source, "height"); height != 0 && height != int64(finalJobDelivery.Height) {
		return finalJobSourceIdentity{}, false
	}
	if fpsNum := finalJobAdditionalInt64(source, "fps_num"); fpsNum != 0 && fpsNum != finalJobSegmentFPS {
		return finalJobSourceIdentity{}, false
	}
	if fpsDen := finalJobAdditionalInt64(source, "fps_den"); fpsDen != 0 && fpsDen != int64(finalJobDelivery.FPS.Den) {
		return finalJobSourceIdentity{}, false
	}
	if sourceInUS := finalJobAdditionalInt64(source, "source_in_us"); sourceInUS != 0 {
		return finalJobSourceIdentity{}, false
	}
	return finalJobSourceIdentity{SHA256: sha, Extradata: extradata, Frames: frames, Copyable: true}, true
}

func finalJobAdditionalString(source scriptfinaljob.RuntimeAssetV1, key string) string {
	raw, ok := source.Additional[key]
	if !ok {
		return ""
	}
	var value string
	if err := json.Unmarshal(raw, &value); err != nil {
		return ""
	}
	return strings.TrimSpace(value)
}

func finalJobAdditionalBool(source scriptfinaljob.RuntimeAssetV1, key string) bool {
	raw, ok := source.Additional[key]
	if !ok {
		return false
	}
	var value bool
	if err := json.Unmarshal(raw, &value); err != nil {
		return false
	}
	return value
}

func finalJobAdditionalInt64(source scriptfinaljob.RuntimeAssetV1, key string) int64 {
	raw, ok := source.Additional[key]
	if !ok {
		return 0
	}
	var value int64
	if err := json.Unmarshal(raw, &value); err != nil {
		return 0
	}
	return value
}

// stagedSourceLocalFirst reuses bytes this host already owns before it pays the
// network. The digest and the declared size are both authorities, so a stale or
// truncated local file falls back to the HTTPS stage instead of entering the
// census. This is what lets an uncertified clip be probed without downloading
// bytes the producer just wrote.
func (p *SegmentPreparer) stagedSourceLocalFirst(ctx context.Context, sourceURL, expectedSHA string, expectedSize int64, localPath, workDir string) (string, time.Duration, error) {
	if path := strings.TrimSpace(localPath); path != "" {
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() && info.Size() == expectedSize {
			if sha, size, verifyErr := p.verifyLocalFile(path); verifyErr == nil && size == expectedSize && strings.EqualFold(sha, expectedSHA) {
				return path, 0, nil
			}
		}
	}
	return p.stagedSource(ctx, sourceURL, expectedSHA, expectedSize, workDir)
}

// NegotiateVideoSegmentIdentity resolves the single avcC one handoff will
// carry. A source that already presents a render certificate is accepted from
// that certificate; every other source is staged ONCE and inspected by the byte
// census. Uncapped by the old serial loop, the probes run on the preparer's
// lanes, and each one prefers local_path/CAS over HTTPS.
//
// It returns the canonical identity — never an error — for anything it cannot
// prove, because that path is always executable: the local encoder emits the
// canonical stream.
func (p *SegmentPreparer) NegotiateVideoSegmentIdentity(ctx context.Context, sources []scriptfinaljob.RuntimeAssetV1, requests []segment.VideoSegmentRequest) (string, error) {
	canonical := kernelmedia.CanonicalVideoExtradataSHA256
	if p == nil || p.client == nil || len(sources) == 0 || len(requests) == 0 {
		return canonical, nil
	}
	// An A/B run that disabled the copy lane must not negotiate an identity only
	// the copy lane can serve: the retry would pay the download twice.
	if !finalJobCopyWindowsEnabled() {
		p.recordNegotiationVeto(ctx, finalJobReasonCopyDisabled)
		return canonical, nil
	}
	// Refuse before fetching a byte: a single off-grid window makes the copy
	// lane unusable for the whole plan.
	for _, request := range requests {
		if !finalJobWindowOnGOPGrid(request) {
			p.recordNegotiationVeto(ctx, finalJobReasonOffGOPGrid)
			return canonical, nil
		}
	}
	identities := make([]finalJobSourceIdentity, 0, len(sources))
	pending := make([]finalJobNegotiationProbe, 0, len(sources))
	seen := make(map[string]bool, len(sources))
	for index := range sources {
		source := sources[index]
		sha := strings.ToLower(strings.TrimSpace(source.SHA256))
		if seen[sha] {
			continue
		}
		url := strings.TrimSpace(source.SourceURI)
		if url == "" {
			url = strings.TrimSpace(source.URL)
		}
		size := source.SizeBytes
		if len(sha) != 64 || size <= 0 || !strings.HasPrefix(strings.ToLower(url), "https://") {
			p.recordNegotiationVeto(ctx, finalJobReasonNegotiationSource)
			return canonical, nil
		}
		seen[sha] = true
		if identity, ok := finalJobCertifiedSourceIdentity(source); ok {
			identities = append(identities, identity)
			continue
		}
		pending = append(pending, finalJobNegotiationProbe{
			sha: sha, url: url, size: size,
			localPath: finalJobAdditionalString(source, "local_path"),
		})
	}
	if len(pending) == 0 {
		identity, veto := finalJobNegotiateIdentity(identities, requests)
		p.recordNegotiationVeto(ctx, veto)
		return identity, nil
	}
	staging, err := os.MkdirTemp("", "velox-final-negotiate-")
	if err != nil {
		return canonical, fmt.Errorf("create identity negotiation staging directory: %w", err)
	}
	defer func() { _ = os.RemoveAll(staging) }()
	lanes := p.Parallelism()
	if lanes > len(pending) {
		lanes = len(pending)
	}
	sem := make(chan struct{}, lanes)
	var wg sync.WaitGroup
	var mu sync.Mutex
	var fatal error
	probed := make([]finalJobSourceIdentity, 0, len(pending))
	for _, item := range pending {
		item := item
		wg.Add(1)
		go func() {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
			case <-ctx.Done():
				mu.Lock()
				if fatal == nil {
					fatal = ctx.Err()
				}
				mu.Unlock()
				return
			}
			defer func() { <-sem }()
			path, _, stageErr := p.stagedSourceLocalFirst(ctx, item.url, item.sha, item.size, item.localPath, staging)
			if stageErr != nil {
				mu.Lock()
				if fatal == nil {
					fatal = fmt.Errorf("stage source %s for identity negotiation: %w", item.sha, stageErr)
				}
				mu.Unlock()
				return
			}
			census, ok := p.sourceCensus(ctx, item.sha, path)
			identity := finalJobSourceIdentity{SHA256: item.sha}
			if ok {
				identity.Extradata = census.extradataSHA256
				identity.Frames = census.frames
				identity.Copyable = census.sourceOK && census.gopOK
			}
			mu.Lock()
			probed = append(probed, identity)
			mu.Unlock()
		}()
	}
	wg.Wait()
	if fatal != nil {
		return canonical, fatal
	}
	identities = append(identities, probed...)
	identity, veto := finalJobNegotiateIdentity(identities, requests)
	p.recordNegotiationVeto(ctx, veto)
	return identity, nil
}
