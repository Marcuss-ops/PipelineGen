package finaljob

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	kerneldigest "github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
	kernelmedia "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
	segment "github.com/Marcuss-ops/PipelineGen/internal/kernel/media/finaljob"
	scriptfinaljob "github.com/Marcuss-ops/PipelineGen/internal/kernel/script/finaljob"
)

type recordingRoundTripper struct {
	mu    sync.Mutex
	calls int
}

func (r *recordingRoundTripper) RoundTrip(*http.Request) (*http.Response, error) {
	r.mu.Lock()
	r.calls++
	r.mu.Unlock()
	return nil, errors.New("network disabled in this test")
}

func (r *recordingRoundTripper) Calls() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.calls
}

func certifiedNegotiationSource(native string) scriptfinaljob.RuntimeAssetV1 {
	additional := map[string]any{
		"profile_id":           kernelmedia.AssemblyMediaContractID,
		"copy_eligible":        true,
		"first_frame_keyframe": true,
		"closed_gop":           true,
		"extradata_sha256":     native,
		"frame_count":          int64(480),
		"duration_us":          kernelmedia.FrameDurationUS(480),
		"width":                1920,
		"height":               1080,
		"fps_num":              24,
		"fps_den":              1,
		"source_in_us":         int64(0),
	}
	raw := make(map[string]json.RawMessage, len(additional))
	for key, value := range additional {
		encoded, err := json.Marshal(value)
		if err != nil {
			panic(err)
		}
		raw[key] = encoded
	}
	return scriptfinaljob.RuntimeAssetV1{
		AssetID:    "clip-render-1",
		SHA256:     strings.Repeat("1", 64),
		SizeBytes:  2048,
		Role:       "clip",
		SourceURI:  "https://objects.example/clip-render-1.mp4",
		Additional: raw,
	}
}

// A render artifact already certifies the exact facts the byte census would
// recover. Negotiation must read them and never download or ffprobe the file.
func TestNegotiateVideoSegmentIdentityTrustsTheRenderCertificate(t *testing.T) {
	// The certificate names the second certified lane (fixed-GOP NVENC): the
	// negotiator keeps the identity it proves instead of forcing libx264.
	native := kernelmedia.NVENCVideoExtradataSHA256
	source := certifiedNegotiationSource(native)
	transport := &recordingRoundTripper{}
	preparer := &SegmentPreparer{client: &http.Client{Transport: transport}, lanes: 4}
	request := segment.VideoSegmentRequest{
		SegmentID:          "segment-0000",
		SourceSHA256:       source.SHA256,
		SourceInUS:         2_000_000,
		SourceDurationUS:   2_000_000,
		TimelineStartFrame: 0,
		FrameCount:         48,
		TimelineRevision:   1,
		TimelineSHA256:     strings.Repeat("b", 64),
	}
	got, err := preparer.NegotiateVideoSegmentIdentity(context.Background(), []scriptfinaljob.RuntimeAssetV1{source}, []segment.VideoSegmentRequest{request})
	if err != nil {
		t.Fatalf("NegotiateVideoSegmentIdentity: %v", err)
	}
	if got != native {
		t.Fatalf("negotiated identity = %q, want the certificate's avcC %q", got, native)
	}
	if calls := transport.Calls(); calls != 0 {
		t.Fatalf("network calls = %d, want 0: a certified source must answer from its certificate", calls)
	}
}

// A certificate that contradicts the delivery contract is not a weaker
// declaration to be repaired: it falls back to the byte probe (and therefore to
// the canonical lane when those bytes cannot be staged).
func TestNegotiateVideoSegmentIdentityRejectsAContradictoryCertificate(t *testing.T) {
	native := strings.Repeat("a", 64)
	source := certifiedNegotiationSource(native)
	// 479 frames cannot have the duration of 480 frames.
	source.Additional["frame_count"] = json.RawMessage("479")
	preparer := &SegmentPreparer{
		client: &http.Client{Transport: &recordingRoundTripper{}},
		lanes:  4,
	}
	request := segment.VideoSegmentRequest{
		SegmentID: "segment-0000", SourceSHA256: source.SHA256,
		SourceInUS: 0, SourceDurationUS: 2_000_000, FrameCount: 48,
		TimelineRevision: 1, TimelineSHA256: strings.Repeat("b", 64),
	}
	got, err := preparer.NegotiateVideoSegmentIdentity(context.Background(), []scriptfinaljob.RuntimeAssetV1{source}, []segment.VideoSegmentRequest{request})
	if err == nil {
		t.Fatal("a contradictory certificate must be re-probed from bytes, not trusted")
	}
	if got != kernelmedia.CanonicalVideoExtradataSHA256 {
		t.Fatalf("identity = %q, want the canonical fallback", got)
	}
}

// Uncertified sources are probed from bytes the host already owns before any
// HTTPS transfer is attempted.
func TestStagedSourceLocalFirstReusesVerifiedLocalBytes(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "source.mp4")
	data := bytes.Repeat([]byte{0x5a}, 4096)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatalf("write local source: %v", err)
	}
	sha, _, err := kerneldigest.SHA256File(path)
	if err != nil {
		t.Fatalf("hash local source: %v", err)
	}
	transport := &recordingRoundTripper{}
	preparer := &SegmentPreparer{client: &http.Client{Transport: transport}}
	got, elapsed, err := preparer.stagedSourceLocalFirst(context.Background(), "https://objects.example/source.mp4", sha, int64(len(data)), path, dir)
	if err != nil {
		t.Fatalf("stagedSourceLocalFirst: %v", err)
	}
	if got != path {
		t.Fatalf("staged path = %q, want the local file %q", got, path)
	}
	if elapsed != 0 {
		t.Fatalf("local reuse elapsed = %v, want zero transfer time", elapsed)
	}
	if calls := transport.Calls(); calls != 0 {
		t.Fatalf("network calls = %d, want 0 for verified local bytes", calls)
	}
}

// A local file that does not match the declared identity must not become the
// census input; the stage falls back to HTTPS.
func TestStagedSourceLocalFirstRejectsAStaleLocalFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "source.mp4")
	if err := os.WriteFile(path, bytes.Repeat([]byte{0x11}, 128), 0o600); err != nil {
		t.Fatalf("write local source: %v", err)
	}
	transport := &recordingRoundTripper{}
	preparer := &SegmentPreparer{client: &http.Client{Transport: transport}}
	if _, _, err := preparer.stagedSourceLocalFirst(context.Background(), "https://objects.example/source.mp4", strings.Repeat("9", 64), 128, path, dir); err == nil {
		t.Fatal("a mismatched local file must fall through to the HTTPS stage")
	}
	if calls := transport.Calls(); calls == 0 {
		t.Fatal("a mismatched local file must not be trusted in place of the HTTPS stage")
	}
}

// A handoff that never asks the copy lane still owes the operator the fact that
// made the canonical identity necessary. The canonical lane is executable, so
// this is a receipt veto, not an error.
func TestNegotiationVetoReachesTheHandoffReceipt(t *testing.T) {
	t.Setenv("VELOX_FINAL_JOB_COPY_CERTIFIED_WINDOWS", "false")
	preparer := &SegmentPreparer{client: &http.Client{}}
	ctx, scope := preparer.BeginHandoff(context.Background())
	identity, err := preparer.NegotiateVideoSegmentIdentity(ctx,
		[]scriptfinaljob.RuntimeAssetV1{{
			SHA256: strings.Repeat("a", 64), SizeBytes: 1, SourceURI: "https://objects.example/a.mp4",
		}},
		[]segment.VideoSegmentRequest{{SourceSHA256: strings.Repeat("a", 64), SourceInUS: 0, FrameCount: 48}})
	if err != nil {
		t.Fatalf("negotiate: %v", err)
	}
	if identity != kernelmedia.CanonicalVideoExtradataSHA256 {
		t.Fatalf("identity = %q, want the canonical lane", identity)
	}
	if got := preparer.Timing(scope).NegotiationVeto; got != finalJobReasonCopyDisabled {
		t.Fatalf("receipt veto = %q, want %q", got, finalJobReasonCopyDisabled)
	}
}
