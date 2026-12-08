package finaljob

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
	kernelmedia "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
	segment "github.com/Marcuss-ops/PipelineGen/internal/kernel/media/finaljob"
)

// The copy-only mux pins the FIRST copied source's SPS/PPS as the output
// decoder configuration and rejects every later source that differs byte for
// byte. A fragment certificate that only checks profile/level/geometry lets a
// foreign avcC through, and the rejection then lands on whichever innocent
// fragment came next. These tests pin the certificate to the bytes.
func TestFinalJobCertificateRequiresTheCanonicalDecoderConfiguration(t *testing.T) {
	probe := finalJobFragmentProbe{
		streamOK:        true,
		extradataSHA256: kernelmedia.CanonicalVideoExtradataSHA256,
		videoStreams:    1,
		startAtZero:     true,
		durationUS:      kernelmedia.FrameDurationUS(96),
		keyframeAt:      map[int64]bool{0: true, 48: true},
		packets:         96,
	}
	if err := probe.certify(96); err != nil {
		t.Fatalf("canonical avcC must certify: %v", err)
	}

	// Every declared stream fact still matches; only the decoder
	// configuration differs. This is exactly the shape the fragment cache
	// held for 54 of the 109 fragments prepared on 2026-11-16.
	probe.extradataSHA256 = strings.Repeat("a", 64)
	err := probe.certify(96)
	if err == nil {
		t.Fatal("a foreign decoder configuration must not certify")
	}
	if !strings.Contains(err.Error(), "decoder configuration") ||
		!strings.Contains(err.Error(), kernelmedia.CanonicalVideoExtradataSHA256) {
		t.Fatalf("certificate reason = %q, want the canonical avcC named", err)
	}

	probe.extradataSHA256 = ""
	if err := probe.certify(96); err == nil {
		t.Fatal("a fragment with no decoder configuration must not certify")
	}
}

// The published reference must carry the same decoder configuration it
// certifies, and reuse must refuse a reference that does not declare it: a
// ref from an older run cannot vouch for bytes it never identified.
func TestFinalJobPreparedFragmentRefCarriesTheCanonicalDecoderConfiguration(t *testing.T) {
	request := segment.VideoSegmentRequest{
		SegmentID: "segment-0000", FrameCount: 24, TimelineRevision: 3,
		TimelineSHA256: strings.Repeat("b", 64), TimelineStartFrame: 0,
	}
	durationUS := kernelmedia.FrameDurationUS(request.FrameCount)
	ref := finalJobPreparedRef(map[string]any{"role": "clip"}, strings.Repeat("c", 64), 4096, durationUS, request)
	if ref["extradata_sha256"] != kernelmedia.CanonicalVideoExtradataSHA256 {
		t.Fatalf("prepared ref avcC = %v, want %s", ref["extradata_sha256"], kernelmedia.CanonicalVideoExtradataSHA256)
	}
	if !finalJobSourceIsExactPreparedFragment(ref, request, durationUS) {
		t.Fatal("a freshly prepared ref must be reusable as an exact fragment")
	}
	delete(ref, "extradata_sha256")
	if finalJobSourceIsExactPreparedFragment(ref, request, durationUS) {
		t.Fatal("a ref with no decoder configuration identity must not be reused")
	}
}

// The cache contract: an entry only answers for fragments that carry the
// canonical decoder configuration, so entries written before that identity
// existed (or by a build that packet-copied a foreign SPS/PPS) are misses and
// get regenerated instead of poisoning the next mux.
func TestFinalJobFragmentCacheMissesNonCanonicalEntries(t *testing.T) {
	dir := t.TempDir()
	preparer := &SegmentPreparer{cacheDir: dir}
	key := strings.Repeat("d", 64)
	payload := filepath.Join(dir, key[:2], key+".mp4")
	if err := os.MkdirAll(filepath.Dir(payload), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(payload, []byte("fragment"), 0o600); err != nil {
		t.Fatal(err)
	}
	frames, durationUS := int64(24), kernelmedia.FrameDurationUS(24)
	bytesSHA, _, err := digest.SHA256File(payload)
	if err != nil {
		t.Fatal(err)
	}
	write := func(entry finalJobFragmentCacheEntry) {
		raw, err := json.Marshal(entry)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, key[:2], key+".json"), raw, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	base := finalJobFragmentCacheEntry{
		SHA256: bytesSHA, SizeBytes: int64(len("fragment")), FrameCount: frames, DurationUS: durationUS,
		ProfileID: finalJobSegmentProfile,
	}

	// The legacy entry shape (no avcC recorded) must not be trusted even
	// though its bytes hash to the recorded identity and it names the
	// certified profile.
	write(base)
	if _, _, _, ok := preparer.cachedFragment(key, frames, durationUS, kernelmedia.CanonicalVideoExtradataSHA256); ok {
		t.Fatal("a cache entry without a decoder configuration identity must be a miss")
	}

	foreign := base
	foreign.ExtradataSHA256 = strings.Repeat("f", 64)
	write(foreign)
	if _, _, _, ok := preparer.cachedFragment(key, frames, durationUS, kernelmedia.CanonicalVideoExtradataSHA256); ok {
		t.Fatal("a cache entry with a foreign decoder configuration must be a miss")
	}
}

// The fragment certificate must also enforce the two facts a packet-copy mux
// cannot repair: the stream count and the absence of audio. Before this rule the
// probe selected v:0 BEFORE counting streams, so the "no audio streams" half of
// its own error message could never fire.
func TestFinalJobFragmentCertificateRefusesAudioTracks(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg is not installed")
	}
	ctx := context.Background()
	dir := t.TempDir()
	videoOnly := writeFragmentFixture(t, dir, "video-only.mp4", true)
	probe, err := probeFinalJobFragment(ctx, videoOnly)
	if err != nil {
		t.Fatalf("probe video-only fragment: %v", err)
	}
	if probe.audioStreams != 0 || probe.videoStreams != 1 {
		t.Fatalf("video-only fixture probed as video=%d audio=%d", probe.videoStreams, probe.audioStreams)
	}
	if err := probe.certify(48); err != nil {
		t.Fatalf("video-only fragment must certify: %v", err)
	}

	withAudio := writeFragmentFixture(t, dir, "with-audio.mp4", false)
	probe, err = probeFinalJobFragment(ctx, withAudio)
	if err != nil {
		t.Fatalf("probe fragment with audio: %v", err)
	}
	if probe.audioStreams != 1 {
		t.Fatalf("audioStreams = %d, want 1", probe.audioStreams)
	}
	err = probe.certify(48)
	if err == nil {
		t.Fatal("a fragment carrying an audio track must not certify")
	}
	if !strings.Contains(err.Error(), "audio stream") {
		t.Fatalf("certificate reason = %q, want the audio track named", err)
	}
}

// writeFragmentFixture renders one 48-frame canonical H.264 fragment, optionally
// muxing one AAC track so the certificate has something to refuse.
func writeFragmentFixture(t *testing.T, dir, name string, videoOnly bool) string {
	t.Helper()
	path := filepath.Join(dir, name)
	args := []string{"-hide_banner", "-loglevel", "error", "-y",
		"-f", "lavfi", "-i", "testsrc2=size=1920x1080:rate=24:duration=2",
		"-frames:v", "48", "-an"}
	args = append(args, kernelmedia.CanonicalVideoEncoderArgs()...)
	args = append(args, path)
	if output, err := exec.Command("ffmpeg", args...).CombinedOutput(); err != nil {
		t.Fatalf("write %s: %v: %s", name, err, output)
	}
	if videoOnly {
		return path
	}
	muxed := filepath.Join(dir, "audio-"+name)
	audio := []string{"-hide_banner", "-loglevel", "error", "-y",
		"-i", path,
		"-f", "lavfi", "-i", "sine=frequency=440:duration=3",
		"-map", "0:v:0", "-map", "1:a:0", "-c:v", "copy", "-c:a", "aac", "-shortest", muxed}
	if output, err := exec.Command("ffmpeg", audio...).CombinedOutput(); err != nil {
		t.Fatalf("mux audio into %s: %v: %s", name, err, output)
	}
	return muxed
}

// Reuse-as-is is the only lane that publishes a source container without
// re-reading its streams, so it must be allowed only for bytes the producer
// declared video-only. Our own prepared refs declare audio_streams=0; a V1
// source that does not is sent to the copy lane, which drops audio with -an.
func TestFinalJobReuseRequiresAVideoOnlyCertificate(t *testing.T) {
	request := segment.VideoSegmentRequest{
		SegmentID: "segment-0001", FrameCount: 24, TimelineRevision: 3,
		TimelineSHA256: strings.Repeat("b", 64), TimelineStartFrame: 0,
	}
	durationUS := kernelmedia.FrameDurationUS(request.FrameCount)
	base := finalJobPreparedRef(map[string]any{"role": "clip"}, strings.Repeat("c", 64), 4096, durationUS, request)
	if !finalJobSourceIsExactPreparedFragment(base, request, durationUS) {
		t.Fatal("a prepared ref (audio_streams=0) must be reusable as-is")
	}

	legacy := make(map[string]any, len(base))
	for key, value := range base {
		legacy[key] = value
	}
	delete(legacy, "audio_streams")
	if finalJobSourceIsExactPreparedFragment(legacy, request, durationUS) {
		t.Fatal("a ref that does not declare its streams must not be reused as-is")
	}

	videoOnlyProfile := make(map[string]any, len(legacy))
	for key, value := range legacy {
		videoOnlyProfile[key] = value
	}
	videoOnlyProfile["profile_id"] = kernelmedia.OverlayVideoOnlyProfileID
	if !finalJobSourceIsExactPreparedFragment(videoOnlyProfile, request, durationUS) {
		t.Fatal("the video-only profile certifies its own stream count")
	}
}

// A declared time base is a fact the reuse lane cannot fix without a remux, so
// it must agree with the accepted delivery scales before the source is
// republished untouched.
func TestFinalJobReuseRefusesAForeignTimeBase(t *testing.T) {
	request := segment.VideoSegmentRequest{
		SegmentID: "segment-0002", FrameCount: 24, TimelineRevision: 3,
		TimelineSHA256: strings.Repeat("b", 64), TimelineStartFrame: 0,
	}
	durationUS := kernelmedia.FrameDurationUS(request.FrameCount)
	ref := finalJobPreparedRef(map[string]any{"role": "clip"}, strings.Repeat("c", 64), 4096, durationUS, request)
	ref["time_base"] = "1/24000"
	if finalJobSourceIsExactPreparedFragment(ref, request, durationUS) {
		t.Fatal("a source declaring a foreign time base must not be reused as-is")
	}
	ref["time_base"] = "1/90000"
	if !finalJobSourceIsExactPreparedFragment(ref, request, durationUS) {
		t.Fatal("the delivery time base must be reusable")
	}
}

// TestFragmentSettingsRejectANonCanonicalPolicy pins the early gate: the
// preparer normalises the constructor policy, but an explicit policy mutation
// must still fail before any work starts instead of emitting bytes the remote
// mux will reject.
func TestFragmentSettingsRejectANonCanonicalPolicy(t *testing.T) {
	preparer := &SegmentPreparer{policy: kernelmedia.EncoderPolicy{
		Codec: "h264_nvenc", Preset: "p1", CRF: 23,
	}}
	if _, _, err := preparer.fragmentEncoderSettings(); err == nil {
		t.Fatal("a non-canonical encoder policy must fail closed")
	}
}

// Corpus regression: every fragment the Producer has certified as
// VELOX_ASSEMBLY_READY_V1 must carry the one avcC the remote mux can copy. It
// runs on the real cache when it exists (the pipeline's own data directory)
// and skips otherwise, so CI without the corpus stays green without pretending
// the invariant was checked.
func TestFinalJobCertifiedFragmentsShareOneDecoderConfiguration(t *testing.T) {
	if testing.Short() {
		t.Skip("corpus probe reads the fragment cache")
	}
	dir := FragmentCacheDir(filepath.Join("..", "..", "..", "data"))
	if dir == "" {
		t.Skip("fragment cache is disabled")
	}
	entries, err := filepath.Glob(filepath.Join(dir, "*", "*.json"))
	if err != nil || len(entries) == 0 {
		t.Skipf("no fragment cache under %s", dir)
	}
	checked := 0
	for _, entryPath := range entries {
		raw, err := os.ReadFile(entryPath)
		if err != nil {
			continue
		}
		var entry finalJobFragmentCacheEntry
		if json.Unmarshal(raw, &entry) != nil || entry.ProfileID != finalJobSegmentProfile {
			continue
		}
		payload := strings.TrimSuffix(entryPath, ".json") + ".mp4"
		if _, err := os.Stat(payload); err != nil {
			continue
		}
		probe, err := probeFinalJobFragment(context.Background(), payload)
		if err != nil {
			t.Fatalf("%s: probe: %v", payload, err)
		}
		if !strings.EqualFold(probe.extradataSHA256, kernelmedia.CanonicalVideoExtradataSHA256) {
			t.Fatalf("%s claims %s but carries avcC %s", payload, finalJobSegmentProfile, probe.extradataSHA256)
		}
		checked++
	}
	if checked == 0 {
		t.Skip("fragment cache holds no certifiable entries")
	}
}
