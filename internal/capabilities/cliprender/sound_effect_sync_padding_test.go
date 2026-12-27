package cliprender

import (
	"context"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
)

func TestSoundEffectAnchorResolvesToLightLeakStart(t *testing.T) {
	leak := &LightLeakSpec{MotionID: "lightleak_edge_warm", DurationMS: 900}
	const dur = int64(8000)

	// No explicit anchor, at_ms 0, leak declared: automatic sync to leak start,
	// which is the clip's first frame.
	start, err := SoundEffectStartMS(SoundEffectSpec{}, dur, leak)
	if err != nil || start != 0 {
		t.Fatalf("auto anchor start = %d err=%v, want 0", start, err)
	}
	// at_ms is an offset from the leak start.
	start, err = SoundEffectStartMS(SoundEffectSpec{Anchor: SoundEffectAnchorLightLeakStart, AtMS: 50}, dur, leak)
	if err != nil || start != 50 {
		t.Fatalf("leak-start offset = %d err=%v, want 50", start, err)
	}
	// Explicit clip_start wins over the leak (even with at_ms 0).
	start, err = SoundEffectStartMS(SoundEffectSpec{Anchor: SoundEffectAnchorClipStart}, dur, leak)
	if err != nil || start != 0 {
		t.Fatalf("clip_start = %d err=%v, want 0", start, err)
	}
	// Without a leak the same cue stays at the clip start.
	start, err = SoundEffectStartMS(SoundEffectSpec{}, dur, nil)
	if err != nil || start != 0 {
		t.Fatalf("no-leak cue = %d err=%v, want 0", start, err)
	}
	// Explicit leak anchor without a leak is refused, not silently misplaced.
	if _, err := SoundEffectStartMS(SoundEffectSpec{Anchor: SoundEffectAnchorLightLeakStart}, dur, nil); err == nil {
		t.Fatal("light_leak_start anchor without a declared leak must fail")
	}
}

func TestSoundEffectAnchorValidationAtRequestBoundary(t *testing.T) {
	req := &RenderRequest{SourceAssetID: "clip:source"}
	req.Normalize()
	req.Audio.SoundEffects = []SoundEffectSpec{{Anchor: "middle"}}
	if err := req.Validate(); err == nil || !strings.Contains(err.Error(), "anchor") {
		t.Fatalf("unknown anchor error = %v, want named rejection", err)
	}
	req = &RenderRequest{SourceAssetID: "clip:source"}
	req.Normalize()
	req.Audio.SoundEffects = []SoundEffectSpec{{Anchor: SoundEffectAnchorLightLeakStart}}
	if err := req.Validate(); err == nil || !strings.Contains(err.Error(), "requires light_leak") {
		t.Fatalf("leak anchor without leak error = %v, want requires light_leak", err)
	}
	req = &RenderRequest{SourceAssetID: "clip:source", LightLeak: &LightLeakSpec{MotionID: "lightleak_edge_warm", DurationMS: 900}}
	req.Normalize()
	req.Audio.SoundEffects = []SoundEffectSpec{{Anchor: SoundEffectAnchorLightLeakStart, DurationMS: 300}}
	if err := req.Validate(); err != nil {
		t.Fatalf("valid leak-anchored cue rejected: %v", err)
	}
}

func runFFmpegTest(t *testing.T, args ...string) {
	t.Helper()
	cmd := exec.Command(ffmpegPath(), args...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("ffmpeg %v: %v: %s", args, err, out)
	}
}

func probeDurationSeconds(t *testing.T, path string) float64 {
	t.Helper()
	out, err := exec.Command(ffprobePath(), "-v", "error", "-show_entries", "format=duration", "-of", "default=nw=1:nk=1", path).Output()
	if err != nil {
		t.Fatalf("ffprobe duration: %v", err)
	}
	sec, err := strconv.ParseFloat(strings.TrimSpace(string(out)), 64)
	if err != nil {
		t.Fatalf("parse duration %q: %v", out, err)
	}
	return sec
}

func TestMixPadsShortSourceAudioToClipDuration(t *testing.T) {
	if _, err := exec.LookPath(ffmpegPath()); err != nil {
		t.Skip("ffmpeg not available")
	}
	dir := t.TempDir()
	source := filepath.Join(dir, "short-audio.mp4")
	sfx := filepath.Join(dir, "noise.m4a")
	out := filepath.Join(dir, "mixed.m4a")

	// 3s video but only 1s of audio: the old amix duration=first ended the
	// master at 1s and truncated a tail cue at 2.6s.
	runFFmpegTest(t, "-y",
		"-f", "lavfi", "-i", "color=c=black:s=320x180:r=24:d=3",
		"-f", "lavfi", "-i", "sine=frequency=220:sample_rate=48000:duration=1",
		"-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac", "-shortest", source)
	runFFmpegTest(t, "-y", "-f", "lavfi", "-i",
		"anoisesrc=color=pink:sample_rate=48000:duration=0.3:amplitude=0.9",
		"-af", "afade=t=in:st=0:d=0.02,afade=t=out:st=0.2:d=0.1,aformat=channel_layouts=stereo",
		"-c:a", "aac", sfx)

	sha, size, err := digest.SHA256File(sfx)
	if err != nil {
		t.Fatal(err)
	}
	cue := ResolvedSoundEffect{
		Asset:   &MaterializedAsset{AssetID: "sfx", LocalPath: sfx, SHA256: sha, SizeBytes: size},
		StartMS: 2600, DurationMS: 300, GainDB: 0,
	}
	if err := mixSoundEffectsAudioOnly(context.Background(), source, 3000, []ResolvedSoundEffect{cue}, out); err != nil {
		t.Fatalf("mix: %v", err)
	}
	if sec := probeDurationSeconds(t, out); sec < 2.9 || sec > 3.2 {
		t.Fatalf("mixed duration = %.3fs, want ~3.0s (short source audio must be padded)", sec)
	}
	peak := peakDB(t, ffmpegPath(), out, 2600, 300)
	if peak < -20 {
		t.Fatalf("tail cue peak = %.1f dBFS, want audible cue near the clip end", peak)
	}
}

func TestMixOnVideoOnlySourceSynthesizesAudioBed(t *testing.T) {
	if _, err := exec.LookPath(ffmpegPath()); err != nil {
		t.Skip("ffmpeg not available")
	}
	dir := t.TempDir()
	source := filepath.Join(dir, "silent.mp4")
	sfx := filepath.Join(dir, "tone.m4a")
	out := filepath.Join(dir, "mixed.m4a")

	runFFmpegTest(t, "-y", "-f", "lavfi", "-i", "color=c=black:s=320x180:r=24:d=3",
		"-c:v", "libx264", "-pix_fmt", "yuv420p", "-an", source)
	runFFmpegTest(t, "-y", "-f", "lavfi", "-i", "sine=frequency=880:sample_rate=48000:duration=0.3",
		"-c:a", "aac", sfx)

	sha, size, err := digest.SHA256File(sfx)
	if err != nil {
		t.Fatal(err)
	}
	cue := ResolvedSoundEffect{
		Asset:   &MaterializedAsset{AssetID: "sfx", LocalPath: sfx, SHA256: sha, SizeBytes: size},
		StartMS: 2600, DurationMS: 300, GainDB: 0,
	}
	if err := mixSoundEffectsAudioOnly(context.Background(), source, 3000, []ResolvedSoundEffect{cue}, out); err != nil {
		t.Fatalf("mix on audio-less source: %v", err)
	}
	if sec := probeDurationSeconds(t, out); sec < 2.9 || sec > 3.2 {
		t.Fatalf("mixed duration = %.3fs, want ~3.0s", sec)
	}
	peak := peakDB(t, ffmpegPath(), out, 2600, 300)
	if peak < -20 {
		t.Fatalf("cue peak on silent source = %.1f dBFS, want audible cue", peak)
	}
	// Silence before the cue: bed must not blast noise.
	quiet := peakDB(t, ffmpegPath(), out, 0, 500)
	if quiet > -40 {
		t.Fatalf("synthetic bed should be silent before the cue, peak %.1f dBFS", quiet)
	}
}
