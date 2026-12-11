package cliprender

// sound_effect_audibility_test.go proves the mixed source is AUDIBLE, not just
// structurally correct. The mix step can succeed, keep the AAC stream and still
// bury a 300ms cue under the clip: only a level measurement of the rendered
// bytes shows the foley landed in the window the caller asked for.
//
// The test mirrors the operator check used on the demo pack: extract the peak
// level of the cue window from the baseline source and from the mixed source,
// and require the cue to raise that window by a clear margin while leaving the
// audio outside the window untouched.

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
)

// peakDB reports the max_volume of a window start..start+dur, in dBFS.
func peakDB(t *testing.T, ffmpeg, path string, startMS, durMS int64) float64 {
	t.Helper()
	args := []string{"-hide_banner", "-nostats", "-ss",
		strconv.FormatFloat(float64(startMS)/1000, 'f', 3, 64),
		"-t", strconv.FormatFloat(float64(durMS)/1000, 'f', 3, 64),
		"-i", path, "-vn", "-af", "volumedetect", "-f", "null", "-"}
	out, err := exec.Command(ffmpeg, args...).CombinedOutput()
	if err != nil {
		t.Fatalf("ffmpeg volumedetect: %v: %s", err, out)
	}
	// volumedetect writes the summary to stderr.
	match := regexp.MustCompile(`max_volume:\s*(-?[0-9.]+) dB`).FindStringSubmatch(string(out))
	if match == nil {
		t.Fatalf("volumedetect produced no max_volume: %s", out)
	}
	value, err := strconv.ParseFloat(match[1], 64)
	if err != nil {
		t.Fatalf("parse max_volume %q: %v", match[1], err)
	}
	return value
}

func TestSoundEffectAudibleAgainstBaseline(t *testing.T) {
	if testing.Short() {
		t.Skip("end-to-end audio measurement skipped in -short")
	}
	ffmpeg, err := exec.LookPath(ffmpegPath())
	if err != nil {
		t.Skip("ffmpeg not available")
	}

	dir := t.TempDir()
	source := filepath.Join(dir, "source.mp4")
	sfx := filepath.Join(dir, "whoosh.m4a")
	mixed := filepath.Join(dir, "mixed.mp4")

	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command(ffmpeg, args...)
		if b, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("ffmpeg %v: %v: %s", args, err, b)
		}
	}
	// A quiet bed (-28 dBFS) with a black video track: the cue must stand out
	// from real programme audio, not from digital silence.
	run("-y", "-f", "lavfi", "-i", "color=c=black:s=320x180:r=24:d=3",
		"-f", "lavfi", "-i", "sine=frequency=220:sample_rate=48000:duration=3",
		"-af", "volume=-28dB",
		"-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac", "-shortest", source)
	// Broadband whoosh: noise shaped by a fast envelope, heavy in the same band
	// as the bed so a window measurement cannot win by picking a different band.
	run("-y", "-f", "lavfi", "-i",
		"anoisesrc=color=pink:sample_rate=48000:duration=0.3:amplitude=0.9",
		"-af", "afade=t=in:st=0:d=0.02,afade=t=out:st=0.2:d=0.1,aformat=channel_layouts=stereo",
		"-c:a", "aac", sfx)

	sha, size, err := digest.SHA256File(sfx)
	if err != nil || size == 0 {
		t.Fatalf("hash sfx: %v", err)
	}
	const cueStartMS, cueDurMS = 1000, 300
	cue := ResolvedSoundEffect{
		Asset:      &MaterializedAsset{AssetID: "sfx", LocalPath: sfx, SHA256: sha, SizeBytes: size},
		StartMS:    cueStartMS,
		DurationMS: cueDurMS,
		GainDB:     -3,
	}
	if err := mixSoundEffectsAudioOnly(context.Background(), source, 3000, []ResolvedSoundEffect{cue}, mixed); err != nil {
		t.Fatalf("mix: %v", err)
	}

	basePeak := peakDB(t, ffmpeg, source, cueStartMS, cueDurMS)
	mixedPeak := peakDB(t, ffmpeg, mixed, cueStartMS, cueDurMS)
	t.Logf("cue window %.0fms+%.0fms: baseline %.1f dBFS, mixed %.1f dBFS",
		float64(cueStartMS), float64(cueDurMS), basePeak, mixedPeak)

	// The bed is quiet, so the baseline window must not already be loud; a
	// regression that raises the bed would mask a missing cue.
	if basePeak > -20 {
		t.Fatalf("baseline cue window is loud (%.1f dBFS): fixture is not a quiet bed", basePeak)
	}
	// The cue is the ONLY change between the two files. 15 dB above the bed is
	// clearly audible on normal monitoring and matches the pack measurement.
	if got := mixedPeak - basePeak; got < 15 {
		t.Fatalf("cue window only rose %.1f dB (baseline %.1f, mixed %.1f): SFX is not audible",
			got, basePeak, mixedPeak)
	}
	if mixedPeak > 0.5 {
		t.Fatalf("mixed cue window clips at %.1f dBFS; gain staging regressed", mixedPeak)
	}

	// Outside the cue the mix must still carry the baseline bed, not a
	// different programme. The tolerance covers the single AAC re-encode the
	// mix performs (the baseline is the original encode), not a level change.
	const afterStartMS, afterDurMS = 1700, 1000
	baseAfter := peakDB(t, ffmpeg, source, afterStartMS, afterDurMS)
	mixedAfter := peakDB(t, ffmpeg, mixed, afterStartMS, afterDurMS)
	if delta := mixedAfter - baseAfter; delta > 3 || delta < -3 {
		t.Errorf("audio outside the cue changed by %.1f dB (baseline %.1f, mixed %.1f)",
			delta, baseAfter, mixedAfter)
	}
	if st, statErr := os.Stat(mixed); statErr != nil || st.Size() == 0 {
		t.Fatalf("mixed output missing: %v", statErr)
	}
	probe, err := exec.Command(ffprobePath(), "-v", "error", "-select_streams", "a:0",
		"-show_entries", "stream=codec_name,sample_rate,channels", "-of", "csv=p=0", mixed).Output()
	if err != nil {
		t.Fatalf("ffprobe mixed: %v", err)
	}
	if !strings.Contains(string(probe), "aac") || !strings.Contains(string(probe), "48000") {
		t.Errorf("mixed audio stream: %q", probe)
	}
}
