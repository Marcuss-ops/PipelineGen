package finaljob

import (
	"strings"
	"testing"

	kernelmedia "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
	segment "github.com/Marcuss-ops/PipelineGen/internal/kernel/media/finaljob"
)

// The certificate is relative to the handoff, not to libx264. A rendered clip
// whose avcC is one consistent non-canonical identity is exactly as
// concatenable as an x264 one — the remote mux compares the inputs against each
// other — so the certificate must accept the identity the plan negotiated and
// nothing else.
func TestFinalJobCertificateIsRelativeToTheHandoffIdentity(t *testing.T) {
	native := strings.Repeat("a", 64)
	probe := finalJobFragmentProbe{
		streamOK:        true,
		extradataSHA256: native,
		videoStreams:    1,
		startAtZero:     true,
		durationUS:      kernelmedia.FrameDurationUS(96),
		keyframeAt:      map[int64]bool{0: true, 48: true},
		packets:         96,
	}
	if err := probe.certifyFragment(native, 96); err != nil {
		t.Fatalf("the negotiated avcC must certify: %v", err)
	}
	if err := probe.certify(96); err == nil {
		t.Fatal("the canonical certificate must not accept a fragment of another lane")
	}
	if err := probe.certifyFragment(strings.Repeat("b", 64), 96); err == nil {
		t.Fatal("a fragment must never certify against an identity other than the handoff's")
	}
	// The census predicate is what the copy gate reads: a source carrying the
	// handoff identity is copyable, and the same bytes are not copyable into a
	// handoff of another lane.
	census := finalJobSourceCensus{
		frames: 96, extradataSHA256: native,
		sourceOK: probe.sourceContractOK(), gopOK: probe.gopCloses(96),
	}
	if !census.certifiedFor(native) {
		t.Fatal("a source carrying the handoff identity must certify for packet copy")
	}
	if census.certifiedFor(kernelmedia.CanonicalVideoExtradataSHA256) {
		t.Fatal("a source of another lane must not certify for this handoff")
	}
}

// The V3 video-only lane is the shape clip.render emits for final jobs: an
// assembly input with no audio. A scene-sized artifact of that lane is an exact
// fragment exactly like a canonical V1 one.
func TestFinalJobExactFragmentAcceptsTheVideoOnlyLane(t *testing.T) {
	request := segment.VideoSegmentRequest{FrameCount: 48, ExtradataSHA256: kernelmedia.CanonicalVideoExtradataSHA256}
	durationUS := kernelmedia.FrameDurationUS(48)
	ref := map[string]any{
		"profile_id":           kernelmedia.OverlayVideoOnlyProfileID,
		"extradata_sha256":     kernelmedia.CanonicalVideoExtradataSHA256,
		"copy_eligible":        true,
		"first_frame_keyframe": true,
		"closed_gop":           true,
		"source_in_us":         int64(0),
		"duration_us":          durationUS,
		"frame_count":          int64(48),
		"width":                finalJobDelivery.Width,
		"height":               finalJobDelivery.Height,
		"fps_num":              finalJobSegmentFPS,
		"fps_den":              int64(1),
	}
	if !finalJobSourceIsExactPreparedFragment(ref, request, durationUS) {
		t.Fatal("a certified V3 video-only artifact must be an exact fragment")
	}
	ref["profile_id"] = "SOME_OTHER_PROFILE"
	if finalJobSourceIsExactPreparedFragment(ref, request, durationUS) {
		t.Fatal("an uncertified profile must never be accepted as an exact fragment")
	}
}

// One copyable lane is the only case in which no segment is re-encoded.
func TestFinalJobNegotiatesTheSingleCopyableSourceIdentity(t *testing.T) {
	native := strings.Repeat("a", 64)
	sources := []finalJobSourceIdentity{
		{SHA256: strings.Repeat("1", 64), Extradata: native, Frames: 1152, Copyable: true},
		{SHA256: strings.Repeat("2", 64), Extradata: native, Frames: 720, Copyable: true},
	}
	requests := []segment.VideoSegmentRequest{
		{SourceSHA256: strings.Repeat("1", 64), SourceInUS: 0, FrameCount: 144},
		{SourceSHA256: strings.Repeat("2", 64), SourceInUS: 2_000_000, FrameCount: 24},
	}
	got, veto := finalJobNegotiateIdentity(sources, requests)
	if got != native || veto != "" {
		t.Fatalf("negotiated identity = %q (veto %q), want the shared source avcC %q with no veto", got, veto, native)
	}
}

// Every case that cannot be served by one packet-copy lane must fall back to the
// canonical libx264 identity, which the local encoder can always produce.
func TestFinalJobNegotiationFallsBackToTheCanonicalIdentity(t *testing.T) {
	canonical := kernelmedia.CanonicalVideoExtradataSHA256
	native := strings.Repeat("a", 64)
	copyable := []finalJobSourceIdentity{{SHA256: strings.Repeat("1", 64), Extradata: native, Frames: 480, Copyable: true}}
	onGrid := []segment.VideoSegmentRequest{{SourceSHA256: strings.Repeat("1", 64), SourceInUS: 0, FrameCount: 48}}

	cases := []struct {
		name     string
		sources  []finalJobSourceIdentity
		requests []segment.VideoSegmentRequest
	}{
		{
			name: "mixed lanes",
			sources: []finalJobSourceIdentity{
				{SHA256: strings.Repeat("1", 64), Extradata: native, Frames: 480, Copyable: true},
				{SHA256: strings.Repeat("2", 64), Extradata: canonical, Frames: 480, Copyable: true},
			},
			requests: onGrid,
		},
		{
			name:     "source not copyable",
			sources:  []finalJobSourceIdentity{{SHA256: strings.Repeat("1", 64), Extradata: native, Frames: 480}},
			requests: onGrid,
		},
		{
			name:     "window off the GOP grid",
			sources:  copyable,
			requests: []segment.VideoSegmentRequest{{SourceSHA256: strings.Repeat("1", 64), SourceInUS: 1_500_000, FrameCount: 48}},
		},
		{
			name:     "window past the source",
			sources:  copyable,
			requests: []segment.VideoSegmentRequest{{SourceSHA256: strings.Repeat("1", 64), SourceInUS: 0, FrameCount: 481}},
		},
		{
			name:     "unknown source",
			sources:  copyable,
			requests: []segment.VideoSegmentRequest{{SourceSHA256: strings.Repeat("9", 64), SourceInUS: 0, FrameCount: 48}},
		},
		{
			name:     "nothing to negotiate",
			sources:  nil,
			requests: onGrid,
		},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			got, veto := finalJobNegotiateIdentity(test.sources, test.requests)
			if got != canonical {
				t.Fatalf("negotiated identity = %q, want the canonical %q", got, canonical)
			}
			if veto == "" && test.name != "nothing to negotiate" {
				t.Fatalf("a canonical fallback must name its veto, got none for %q", test.name)
			}
		})
	}
}

// The published reference carries the handoff identity, and reuse only accepts a
// source that declares that same identity.
func TestFinalJobPreparedRefCarriesTheNegotiatedIdentity(t *testing.T) {
	native := strings.Repeat("a", 64)
	request := segment.VideoSegmentRequest{
		SegmentID: "segment-0000", FrameCount: 24, TimelineRevision: 3,
		TimelineSHA256: strings.Repeat("b", 64), ExtradataSHA256: native,
	}
	durationUS := kernelmedia.FrameDurationUS(request.FrameCount)
	ref := finalJobPreparedRef(map[string]any{"role": "clip"}, strings.Repeat("c", 64), 4096, durationUS, request)
	if ref["extradata_sha256"] != native {
		t.Fatalf("prepared ref avcC = %v, want the negotiated %s", ref["extradata_sha256"], native)
	}
	if !finalJobSourceIsExactPreparedFragment(ref, request, durationUS) {
		t.Fatal("a freshly prepared ref must be reusable as an exact fragment of its own handoff")
	}
	canonical := request
	canonical.ExtradataSHA256 = ""
	if finalJobSourceIsExactPreparedFragment(ref, canonical, durationUS) {
		t.Fatal("a ref of the negotiated lane must not be reused by a canonical handoff")
	}
	// A malformed identity is not a wildcard: it resolves to the canonical lane.
	malformed := request
	malformed.ExtradataSHA256 = "not-a-digest"
	if got := finalJobFragmentExtradata(malformed); got != kernelmedia.CanonicalVideoExtradataSHA256 {
		t.Fatalf("malformed identity resolved to %q, want the canonical lane", got)
	}
}

// The receipt must name the fact that forced the encode, not just count it.
func TestFinalJobCopyMissReasonNamesTheBlocker(t *testing.T) {
	canonical := kernelmedia.CanonicalVideoExtradataSHA256
	native := strings.Repeat("a", 64)
	request := segment.VideoSegmentRequest{SourceInUS: 0, FrameCount: 48}
	healthy := finalJobSourceCensus{frames: 480, extradataSHA256: canonical, sourceOK: true, gopOK: true}

	cases := []struct {
		name     string
		census   finalJobSourceCensus
		ok       bool
		identity string
		request  segment.VideoSegmentRequest
		want     string
	}{
		{name: "foreign decoder configuration", census: finalJobSourceCensus{frames: 480, extradataSHA256: native, sourceOK: true, gopOK: true}, ok: true, identity: canonical, request: request, want: finalJobReasonSourceDecoder},
		{name: "stream contract", census: finalJobSourceCensus{frames: 480, extradataSHA256: canonical, gopOK: true}, ok: true, identity: canonical, request: request, want: finalJobReasonSourceContract},
		{name: "open GOP", census: finalJobSourceCensus{frames: 480, extradataSHA256: canonical, sourceOK: true}, ok: true, identity: canonical, request: request, want: finalJobReasonSourceGOP},
		{name: "window past the source", census: finalJobSourceCensus{frames: 24, extradataSHA256: canonical, sourceOK: true, gopOK: true}, ok: true, identity: canonical, request: request, want: finalJobReasonWindowPastSource},
		{name: "off the GOP grid", census: healthy, ok: true, identity: canonical, request: segment.VideoSegmentRequest{SourceInUS: 1_500_000, FrameCount: 48}, want: finalJobReasonOffGOPGrid},
		{name: "census unavailable", census: finalJobSourceCensus{}, ok: false, identity: canonical, request: request, want: finalJobReasonSourceProbe},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			if got := finalJobCopyMissReason(test.request, test.census, test.ok, test.identity); got != test.want {
				t.Fatalf("reason = %q, want %q", got, test.want)
			}
		})
	}
	if got := finalJobCopyMissReason(request, healthy, true, canonical); got != finalJobReasonCopyFailed {
		t.Fatalf("a certifiable window that still failed to copy reports %q, want %q", got, finalJobReasonCopyFailed)
	}
}
