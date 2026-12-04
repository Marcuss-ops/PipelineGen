package finaljob

import (
	"context"
	"fmt"
	"os"
	"strings"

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
// serve every window. It is pure, so the rule is pinned without ffmpeg.
func finalJobNegotiateIdentity(sources []finalJobSourceIdentity, requests []segment.VideoSegmentRequest) string {
	canonical := kernelmedia.CanonicalVideoExtradataSHA256
	if len(sources) == 0 || len(requests) == 0 {
		return canonical
	}
	bySHA := make(map[string]finalJobSourceIdentity, len(sources))
	shared := ""
	for _, source := range sources {
		sha := strings.ToLower(strings.TrimSpace(source.SHA256))
		if !source.Copyable || source.Frames <= 0 || !kerneldigest.IsCanonicalSHA256(source.Extradata) {
			return canonical
		}
		bySHA[sha] = source
		if shared == "" {
			shared = source.Extradata
		} else if shared != source.Extradata {
			// Two producers rendered this plan: one of the two lanes has to be
			// re-encoded, and only the local encoder knows how to emit x264.
			return canonical
		}
	}
	if shared == "" {
		return canonical
	}
	// A packet copy can only start on a GOP boundary and only read bytes that
	// exist. Any other window needs a real encode, which the copy lane cannot do
	// under a foreign identity, so the whole handoff drops to the canonical one.
	for _, request := range requests {
		if !finalJobWindowOnGOPGrid(request) {
			return canonical
		}
		source := bySHA[strings.ToLower(strings.TrimSpace(request.SourceSHA256))]
		start := (request.SourceInUS / 2_000_000) * finalJobSegmentGOP
		if source.Frames <= 0 || start+request.FrameCount > source.Frames {
			return canonical
		}
	}
	return shared
}

// NegotiateVideoSegmentIdentity probes the SOURCE BYTES of one handoff and
// returns the single avcC its fragments will carry. It downloads each source
// once (the same staging the fragment lane reuses immediately afterwards), so
// negotiating costs one probe per source and no extra transfer.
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
		return canonical, nil
	}
	// Refuse before fetching a byte: a single off-grid window makes the copy
	// lane unusable for the whole plan.
	for _, request := range requests {
		if !finalJobWindowOnGOPGrid(request) {
			return canonical, nil
		}
	}
	staging, err := os.MkdirTemp("", "velox-final-negotiate-")
	if err != nil {
		return canonical, fmt.Errorf("create identity negotiation staging directory: %w", err)
	}
	defer func() { _ = os.RemoveAll(staging) }()
	identities := make([]finalJobSourceIdentity, 0, len(sources))
	seen := make(map[string]bool, len(sources))
	for index := range sources {
		source, err := sources[index].Map()
		if err != nil {
			return canonical, fmt.Errorf("decode negotiation source %d: %w", index, err)
		}
		sha := strings.ToLower(strings.TrimSpace(stringValue(source["sha256"])))
		if seen[sha] {
			continue
		}
		url := strings.TrimSpace(stringValue(source["source_uri"]))
		if url == "" {
			url = strings.TrimSpace(stringValue(source["url"]))
		}
		size := int64Value(source["size_bytes"])
		if len(sha) != 64 || size <= 0 || !strings.HasPrefix(strings.ToLower(url), "https://") {
			return canonical, nil
		}
		seen[sha] = true
		path, _, err := p.stagedSource(ctx, url, sha, size, staging)
		if err != nil {
			return canonical, fmt.Errorf("stage source %s for identity negotiation: %w", sha, err)
		}
		census, ok := p.sourceCensus(ctx, sha, path)
		if !ok {
			return canonical, nil
		}
		identities = append(identities, finalJobSourceIdentity{
			SHA256: sha, Extradata: census.extradataSHA256, Frames: census.frames,
			Copyable: census.sourceOK && census.gopOK,
		})
	}
	return finalJobNegotiateIdentity(identities, requests), nil
}
