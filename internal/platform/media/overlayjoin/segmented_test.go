package overlayjoin

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/mediaexec"
	kernelmedia "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
)

// TestSegmentedAssemblyKeepsFrameCountAndDecodes proves compressed segments
// concatenate into a complete, decodable output without frame loss.
func TestSegmentedAssemblyKeepsFrameCountAndDecodes(t *testing.T) {
	for _, binary := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(binary); err != nil {
			t.Skipf("%s is not available", binary)
		}
	}
	dir := t.TempDir()
	spec := smallTimelineSpec(t, dir, 8, 500*time.Millisecond)
	spec.OutputPath = filepath.Join(dir, "segmented.mp4")

	oldThreshold, oldDuration := segmentedInputThreshold, segmentDuration
	defer func() { segmentedInputThreshold, segmentDuration = oldThreshold, oldDuration }()

	segmentedInputThreshold = 2
	segmentDuration = time.Second
	if _, err := Run(context.Background(), spec, ""); err != nil {
		t.Fatalf("segmented Run: %v", err)
	}

	segmentedInputThreshold = 1000
	spec.OutputPath = filepath.Join(dir, "single.mp4")
	if _, err := Run(context.Background(), spec, ""); err != nil {
		t.Fatalf("single Run: %v", err)
	}

	gotPath := filepath.Join(dir, "segmented.mp4")
	if got := decodedFrameCount(t, gotPath); got != 96 {
		t.Fatalf("segmented output has %d decoded frames, want 96", got)
	}
	decode := exec.Command("ffmpeg", "-v", "error", "-i", gotPath, "-f", "null", "-")
	if output, err := decode.CombinedOutput(); err != nil {
		t.Fatalf("full decode failed: %v: %s", err, output)
	}
}

// TestSegmentedAssemblyEmitsCanonicalAVCCAtDeliveryResolution exercises the
// production branch used by long overlay timelines. The single-graph AVCC test
// does not cover the continuous-background encode plus per-window segment
// re-encode that runSegmented uses for a 1080p delivery.
func TestSegmentedAssemblyEmitsCanonicalAVCCAtDeliveryResolution(t *testing.T) {
	for _, binary := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(binary); err != nil {
			t.Skipf("%s is not available", binary)
		}
	}
	dir := t.TempDir()
	bg := filepath.Join(dir, "bg.mp4")
	clip := filepath.Join(dir, "clip.mp4")
	audio := filepath.Join(dir, "audio.m4a")
	mustFFmpeg(t, "-f", "lavfi", "-i", "color=c=blue:s=1920x1080:r=24:d=3", "-pix_fmt", "yuv420p", bg)
	mustFFmpeg(t, "-f", "lavfi", "-i", "color=c=red:s=1920x1080:r=24:d=1", "-pix_fmt", "yuv420p", clip)
	mustFFmpeg(t, "-f", "lavfi", "-i", "sine=frequency=440:duration=3", "-c:a", "aac", audio)
	out := filepath.Join(dir, "segmented-final.mp4")
	spec := Spec{
		BackgroundPath: bg, AudioPath: audio, OutputPath: out,
		Width: 1920, Height: 1080, FPS: 24, DurationUS: 3_000_000,
		Encoder: mediaexec.EncoderPolicy{Codec: kernelmedia.CanonicalVideoCodec, Preset: kernelmedia.CanonicalVideoPreset, CRF: kernelmedia.CanonicalVideoCRF},
		Clips: []Clip{
			{Path: clip, StartUS: 0, DurationUS: 500_000},
			{Path: clip, StartUS: 1_000_000, DurationUS: 500_000},
			{Path: clip, StartUS: 2_000_000, DurationUS: 500_000},
		},
	}
	oldThreshold := segmentedInputThreshold
	segmentedInputThreshold = 2
	defer func() { segmentedInputThreshold = oldThreshold }()
	if _, err := Run(context.Background(), spec, ""); err != nil {
		t.Fatalf("segmented 1080p Run: %v", err)
	}
	if got := avccSHA256(t, out); got != kernelmedia.CanonicalVideoExtradataSHA256 {
		t.Fatalf("segmented joined avcC = %s, want the canonical %s", got, kernelmedia.CanonicalVideoExtradataSHA256)
	}
}

func TestNormalizeJoinPartRepairsNonCanonicalAVCC(t *testing.T) {
	for _, binary := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(binary); err != nil {
			t.Skipf("%s is not available", binary)
		}
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "noncanonical.mp4")
	mustFFmpeg(t, "-f", "lavfi", "-i", "color=c=blue:s=1920x1080:r=24:d=2", "-pix_fmt", "yuv420p", path)
	fact, err := probeJoinPart(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	if fact.extradata == kernelmedia.CanonicalVideoExtradataSHA256 {
		t.Skip("the installed ffmpeg default already matches the canonical avcC")
	}
	spec := Spec{Width: 1920, Height: 1080, FPS: 24}
	if err := normalizeJoinPart(context.Background(), "ffmpeg", path, fact.frames, spec); err != nil {
		t.Fatalf("normalizeJoinPart: %v", err)
	}
	got, err := probeJoinPart(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	if got.extradata != kernelmedia.CanonicalVideoExtradataSHA256 {
		t.Fatalf("canonicalized avcC = %s, want %s", got.extradata, kernelmedia.CanonicalVideoExtradataSHA256)
	}
	if got.frames != fact.frames {
		t.Fatalf("canonicalized frame count = %d, want %d", got.frames, fact.frames)
	}
}

func TestEstimateIntermediateBytesLongformIsBounded(t *testing.T) {
	clips := make([]Clip, 27)
	for i := range clips {
		clips[i] = Clip{Path: fmt.Sprintf("overlay-%02d.mp4", i), StartUS: int64(i) * 90 * 1_000_000, DurationUS: 60 * 1_000_000}
	}
	spec := Spec{Width: 1920, Height: 1080, FPS: 24, DurationUS: 45 * 60 * 1_000_000, Clips: clips}
	if len(spec.Clips) != 27 {
		t.Fatalf("longform fixture clips=%d, want 27", len(spec.Clips))
	}
	got, err := estimateIntermediateBytes(spec)
	if err != nil {
		t.Fatal(err)
	}
	if got >= 5<<30 {
		t.Fatalf("45-minute compressed staging estimate = %d bytes, want < 5 GiB", got)
	}
	spec.BackgroundPath = "background.mp4"
	got, err = estimateIntermediateBytes(spec)
	if err != nil {
		t.Fatal(err)
	}
	if got >= 6<<30 {
		t.Fatalf("45-minute staging estimate including continuous background = %d bytes, want < 6 GiB", got)
	}
}

func TestSegmentedLongform27OverlayUsesConfiguredRootAndCompressedCanvas(t *testing.T) {
	t.Setenv("OVERLAYJOIN_TEMP_DIR", "")
	t.Setenv("OVERLAYJOIN_KEEP_PARTS", "")
	root, err := os.MkdirTemp(".", ".overlayjoin-longform-")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.RemoveAll(root) }()
	root, err = filepath.Abs(root)
	if err != nil {
		t.Fatal(err)
	}
	workRoot := filepath.Join(root, "configured-temp")
	tracePath := filepath.Join(root, "ffmpeg-args.log")
	fakeFFmpeg := filepath.Join(root, "ffmpeg-stub")
	stub := "#!/bin/sh\nlast=\nfor arg in \"$@\"; do last=\"$arg\"; done\nprintf '%s\\n' \"$*\" >> \"$TRACE\"\nmkdir -p \"$(dirname \"$last\")\"\nprintf 'synthetic output\\n' > \"$last\"\n"
	if err := os.WriteFile(fakeFFmpeg, []byte(stub), 0o755); err != nil {
		t.Fatal(err)
	}
	// The topology test drives a stub renderer, so it must also drive a stub
	// probe: the join certifies every intermediate before it concatenates them.
	fakeProbe := filepath.Join(root, "ffprobe-stub")
	probeStub := "#!/bin/sh\ncat <<'JSON'\n{\"streams\":[{\"extradata_hash\":\"SHA256:" + kernelmedia.CanonicalVideoExtradataSHA256 + "\",\"nb_read_packets\":\"360\"}]}\nJSON\n"
	if err := os.WriteFile(fakeProbe, []byte(probeStub), 0o755); err != nil {
		t.Fatal(err)
	}
	oldProbe := ffprobeBinary
	ffprobeBinary = fakeProbe
	defer func() { ffprobeBinary = oldProbe }()
	t.Setenv("TRACE", tracePath)
	audioPath := filepath.Join(root, "audio.m4a")
	if err := os.WriteFile(audioPath, []byte("fixture"), 0o600); err != nil {
		t.Fatal(err)
	}
	clips := make([]Clip, 27)
	for i := range clips {
		path := filepath.Join(root, fmt.Sprintf("overlay-%02d.mp4", i))
		if err := os.WriteFile(path, []byte("fixture"), 0o600); err != nil {
			t.Fatal(err)
		}
		clips[i] = Clip{Path: path, StartUS: int64(i) * 90 * 1_000_000, DurationUS: 60 * 1_000_000}
	}
	backgroundPath := filepath.Join(root, "background.mp4")
	if err := os.WriteFile(backgroundPath, []byte("fixture"), 0o600); err != nil {
		t.Fatal(err)
	}
	spec := Spec{
		AudioPath: audioPath, OutputPath: filepath.Join(root, "final.mp4"),
		Width: 1920, Height: 1080, FPS: 24, BackgroundPath: backgroundPath,
		Encoder:    mediaexec.EncoderPolicy{Codec: kernelmedia.CanonicalVideoCodec, Preset: kernelmedia.CanonicalVideoPreset, CRF: kernelmedia.CanonicalVideoCRF},
		DurationUS: 45 * 60 * 1_000_000, Clips: clips, TempRoot: workRoot,
	}
	oldThreshold, oldDuration := segmentedInputThreshold, segmentDuration
	segmentedInputThreshold, segmentDuration = 16, 15*time.Second
	defer func() { segmentedInputThreshold, segmentDuration = oldThreshold, oldDuration }()
	oldStatfs := statfsAvailableBytes
	statfsAvailableBytes = func(string) (uint64, error) { return 100 << 30, nil }
	defer func() { statfsAvailableBytes = oldStatfs }()
	if _, err := Run(context.Background(), spec, fakeFFmpeg); err != nil {
		t.Fatalf("45-minute/27-overlay segmented topology: %v", err)
	}
	if _, err := os.Stat(spec.OutputPath); err != nil {
		t.Fatalf("synthetic final output was not produced: %v", err)
	}
	argsLog, err := os.ReadFile(tracePath)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(argsLog)), "\n")
	if len(lines) > 60 { // 27 active windows + 27 blank gaps + background + concat.
		t.Fatalf("FFmpeg calls = %d, want at most 60 compressed operations", len(lines))
	}
	allArgs := string(argsLog)
	for _, forbidden := range []string{"ffv1", "background.mov", os.TempDir()} {
		if strings.Contains(allArgs, forbidden) {
			t.Fatalf("longform command trace contains forbidden intermediate %q", forbidden)
		}
	}
	if !strings.Contains(allArgs, "-ss 90.000000") || !strings.Contains(allArgs, "libx264") {
		t.Fatalf("longform commands must preserve continuous background phase and encode H.264:\n%s", allArgs[:min(len(allArgs), 2000)])
	}
	entries, err := os.ReadDir(workRoot)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("longform join left temporary segments behind: %v", entries)
	}
}

func TestSegmentedFailureRemovesItsWorkDirectory(t *testing.T) {
	root := t.TempDir()
	fakeFFmpeg := filepath.Join(root, "ffmpeg-fail")
	if err := os.WriteFile(fakeFFmpeg, []byte("#!/bin/sh\nexit 23\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	oldStatfs := statfsAvailableBytes
	statfsAvailableBytes = func(string) (uint64, error) { return 100 << 30, nil }
	defer func() { statfsAvailableBytes = oldStatfs }()
	workRoot := filepath.Join(root, "persistent-work")
	spec := Spec{
		Width: 640, Height: 360, FPS: 24, DurationUS: 2_000_000,
		OutputPath: filepath.Join(root, "final.mp4"), TempRoot: workRoot,
	}
	if _, err := runSegmented(context.Background(), spec, fakeFFmpeg); err == nil {
		t.Fatal("segmented render unexpectedly succeeded with failing ffmpeg")
	}
	entries, err := os.ReadDir(workRoot)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("failed join left %d temp entries: %v", len(entries), entries)
	}
}

// TestSegmentedInsufficientTempSpaceFailsClosed proves the disk-space guard
// still rejects a render whose estimated intermediates exceed the free space,
// without depending on the host filesystem capacity.
func TestSegmentedInsufficientTempSpaceFailsClosed(t *testing.T) {
	root := t.TempDir()
	workRoot := filepath.Join(root, "small-work")
	clips := make([]Clip, 27)
	for i := range clips {
		clips[i] = Clip{Path: fmt.Sprintf("overlay-%02d.mp4", i), StartUS: int64(i) * 90 * 1_000_000, DurationUS: 60 * 1_000_000}
	}
	spec := Spec{
		Width: 1920, Height: 1080, FPS: 24, DurationUS: 45 * 60 * 1_000_000,
		Clips: clips, TempRoot: workRoot,
	}
	oldStatfs := statfsAvailableBytes
	statfsAvailableBytes = func(string) (uint64, error) { return 1 << 30, nil }
	defer func() { statfsAvailableBytes = oldStatfs }()
	_, err := runSegmented(context.Background(), spec, "/bin/true")
	if err == nil || !strings.Contains(err.Error(), "insufficient temp space") {
		t.Fatalf("expected insufficient temp space error, got %v", err)
	}
}

// TestSegmentArgsBudgetsFilterThreadsByActiveClips pins the same measured
// budget on the segmented path: only the clips visible in this segment count,
// so a 15 s part is not given the whole-timeline thread budget.
func TestSegmentArgsBudgetsFilterThreadsByActiveClips(t *testing.T) {
	dir := t.TempDir()
	clips := []Clip{
		{Path: touch(t, dir, "a.mp4"), StartUS: 0, DurationUS: 1_000_000},
		{Path: touch(t, dir, "b.mp4"), StartUS: 1_000_000, DurationUS: 1_000_000},
		{Path: touch(t, dir, "c.mp4"), StartUS: 9_000_000, DurationUS: 1_000_000},
	}
	spec := Spec{
		AudioPath:  touch(t, dir, "audio.m4a"),
		OutputPath: filepath.Join(dir, "out.mp4"),
		Width:      320, Height: 180, FPS: 24,
		Encoder:    mediaexec.EncoderPolicy{Codec: "libx264", Preset: "veryfast", CRF: 23},
		DurationUS: 10_000_000,
		Clips:      clips,
	}
	args := segmentArgs(spec, filepath.Join(dir, "bg.mov"), 0, 2_000_000, 48, filepath.Join(dir, "part.mov"))
	if got := args[indexOf(args, "-filter_complex_threads")+1]; got != "2" {
		t.Fatalf("2-active-clip segment filter threads = %q, want 2", got)
	}
}

func TestSegmentArgsTrimASegmentCrossingClip(t *testing.T) {
	dir := t.TempDir()
	clip := touch(t, dir, "clip.mp4")
	spec := Spec{
		AudioPath:  touch(t, dir, "audio.m4a"),
		OutputPath: filepath.Join(dir, "out.mp4"),
		Width:      320, Height: 180, FPS: 24,
		Encoder:    mediaexec.EncoderPolicy{Codec: "libx264", Preset: "veryfast", CRF: 23},
		DurationUS: 3_000_000,
		Clips:      []Clip{{Path: clip, StartUS: 800_000, DurationUS: 1_000_000}},
	}
	// The clip runs 0.8 s -> 1.8 s; the segment starts at 1.0 s, so 0.2 s of the
	// clip belong to the previous segment and the overlay starts at local 0.
	// 0.2 s is frame 4.8 at 24 fps, and overlay shows floor(4.8) = frame 4 in the
	// continuous graph, so the trim starts on that frame boundary (0.166667 s).
	args := segmentArgs(spec, filepath.Join(dir, "bg.mov"), 1_000_000, 2_000_000, 24, filepath.Join(dir, "part.mov"))
	graph := args[indexOf(args, "-filter_complex")+1]
	for _, want := range []string{
		"trim=start=0.166667:duration=0.800000",
		"setpts=PTS-STARTPTS+0.000000/TB",
		"enable='between(t,0.000000,0.800000)'",
	} {
		if !strings.Contains(graph, want) {
			t.Fatalf("segment graph missing %q:\n%s", want, graph)
		}
	}
	// The part is bounded by a FRAME COUNT, not by a float timestamp: `-t` can
	// drop the last frame, and the concat list would then declare a duration the
	// file does not carry.
	if indexOf(args, "-t") >= 0 {
		t.Fatalf("segment args still bound the part with -t: %v", args)
	}
	if got := args[indexOf(args, "-frames:v")+1]; got != "24" {
		t.Fatalf("segment frame bound = %q, want 24", got)
	}
}

// TestFrameGridKeepsPartsAndDeclaredDurationsOnOneGrid pins the arithmetic the
// concat demuxer relies on: a part boundary is a frame index converted with a
// floor, and the declared duration is the frame count divided by the rate.
func TestFrameGridKeepsPartsAndDeclaredDurationsOnOneGrid(t *testing.T) {
	if got := frameGridUS(0, 24); got != 0 {
		t.Fatalf("frameGridUS(0) = %d, want 0", got)
	}
	if got := frameGridUS(1, 24); got != 41_666 {
		t.Fatalf("frameGridUS(1) = %d, want 41666 (floor)", got)
	}
	if got := frameGridUS(360, 24); got != 15_000_000 {
		t.Fatalf("frameGridUS(360) = %d, want 15000000", got)
	}
	if got := framesSeconds(360, 24); got != "15.000000" {
		t.Fatalf("framesSeconds(360) = %q, want 15.000000", got)
	}
	if got := framesSeconds(1, 24); got != "0.041667" {
		t.Fatalf("framesSeconds(1) = %q, want 0.041667", got)
	}
}

func smallTimelineSpec(t *testing.T, dir string, clips int, window time.Duration) Spec {
	t.Helper()
	bg := filepath.Join(dir, "bg.mp4")
	audio := filepath.Join(dir, "audio.m4a")
	duration := time.Duration(clips) * window
	mustFFmpeg(t, "-f", "lavfi", "-i", "testsrc2=size=320x180:rate=24:duration=2", "-pix_fmt", "yuv420p", bg)
	mustFFmpeg(t, "-f", "lavfi", "-i", "sine=frequency=440:duration=10", "-c:a", "aac", audio)
	spec := Spec{
		BackgroundPath: bg,
		AudioPath:      audio,
		OutputPath:     filepath.Join(dir, "out.mp4"),
		Width:          320, Height: 180, FPS: 24,
		Encoder:    mediaexec.EncoderPolicy{Codec: kernelmedia.CanonicalVideoCodec, Preset: kernelmedia.CanonicalVideoPreset, CRF: kernelmedia.CanonicalVideoCRF},
		DurationUS: int64(duration / time.Microsecond),
	}
	for i := 0; i < clips; i++ {
		clip := filepath.Join(dir, fmt.Sprintf("clip-%02d.mp4", i))
		mustFFmpeg(t, "-f", "lavfi", "-i", "testsrc2=size=320x180:rate=24:duration=1",
			"-vf", fmt.Sprintf("hue=h=%d", (i*40)%360), "-pix_fmt", "yuv420p", clip)
		spec.Clips = append(spec.Clips, Clip{
			Path:       clip,
			StartUS:    int64(time.Duration(i) * window / time.Microsecond),
			DurationUS: int64(window / time.Microsecond),
		})
	}
	return spec
}

func decodedFrameCount(t *testing.T, path string) int {
	t.Helper()
	out, err := exec.Command("ffprobe", "-v", "error", "-count_frames", "-select_streams", "v:0", "-show_entries", "stream=nb_read_frames", "-of", "default=nokey=1:noprint_wrappers=1", path).Output()
	if err != nil {
		t.Fatalf("count frames %s: %v", path, err)
	}
	count, err := strconv.Atoi(strings.TrimSpace(string(out)))
	if err != nil {
		t.Fatalf("parse frame count %q: %v", out, err)
	}
	return count
}
