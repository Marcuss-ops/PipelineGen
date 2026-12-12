package scriptgeneration

// overlay_transition_sfx_onset_test.go measures the cue the renderer actually
// receives against the real waveform it plays.
//
// A plan assertion cannot catch a silent entrance cue: the intent is valid, the
// event is on the sealed SFX track, and the cue is simply inside the asset's
// attack. `whoosh1` reaches 10% of its peak only at ~310 ms, so a 300 ms cue that
// starts at 0 plays the ramp and nothing else — exactly what the 2026-12-08
// certification run measured on the master (no energy in the first 300 ms).
// This test reproduces that envelope from bytes, then proves the declared
// `source_in_ms` trim moves the played window onto the audible body.

import (
	"context"
	"encoding/binary"
	"math"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"

	capabilityaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	capmodel "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays/model"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	"go.uber.org/zap"
)

const onsetFixtureRate = 16000

// generateSlowAttackAsset writes a 980 ms mono fixture whose audible body starts
// at 310 ms: the same shape as the indexed whoosh files, which open with a long
// silent ramp instead of a transient.
func generateSlowAttackAsset(t *testing.T, ffmpegPath string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "slow_attack.wav")
	cmd := exec.Command(ffmpegPath,
		"-v", "error", "-y",
		"-f", "lavfi", "-i", "sine=frequency=3000:duration=0.67:sample_rate=48000",
		"-af", "adelay=310:all=1",
		"-t", "0.98", "-ac", "1",
		path)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("generate slow-attack fixture: %v: %s", err, out)
	}
	return path
}

// decodeMonoF32 decodes any audio file to mono float32 at onsetFixtureRate, the
// same view of the bytes an onset measurement needs.
func decodeMonoF32(t *testing.T, ffmpegPath, path string) []float32 {
	t.Helper()
	cmd := exec.Command(ffmpegPath, "-v", "error", "-i", path,
		"-ac", "1", "-ar", strconv.Itoa(onsetFixtureRate), "-f", "f32le", "pipe:1")
	raw, err := cmd.Output()
	if err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	if len(raw)%4 != 0 {
		t.Fatalf("decoded %s: %d bytes is not float32-aligned", path, len(raw))
	}
	samples := make([]float32, len(raw)/4)
	for i := range samples {
		samples[i] = math.Float32frombits(binary.LittleEndian.Uint32(raw[i*4:]))
	}
	return samples
}

// windowRMS returns the RMS of the millisecond window [startMS, endMS).
func windowRMS(samples []float32, startMS, endMS int64) float64 {
	start := int(startMS) * onsetFixtureRate / 1000
	end := int(endMS) * onsetFixtureRate / 1000
	if start < 0 {
		start = 0
	}
	if end > len(samples) {
		end = len(samples)
	}
	if end <= start {
		return 0
	}
	var sum float64
	for _, sample := range samples[start:end] {
		sum += float64(sample) * float64(sample)
	}
	return math.Sqrt(sum / float64(end-start))
}

// measuredOnsetMS is the first 10 ms frame that reaches 10% of the file's peak
// frame, the definition the operational measurement used on whoosh1.
func measuredOnsetMS(samples []float32) int64 {
	frame := onsetFixtureRate / 100
	if frame == 0 || len(samples) < frame {
		return 0
	}
	peak := 0.0
	frames := len(samples) / frame
	for i := 0; i < frames; i++ {
		if value := windowRMS(samples, int64(i)*10, int64(i+1)*10); value > peak {
			peak = value
		}
	}
	if peak == 0 {
		return 0
	}
	for i := 0; i < frames; i++ {
		if windowRMS(samples, int64(i)*10, int64(i+1)*10) >= 0.1*peak {
			return int64(i) * 10
		}
	}
	return 0
}

func requireFFmpeg(t *testing.T) string {
	t.Helper()
	ffmpegPath, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg not installed; the onset measurement needs it")
	}
	return ffmpegPath
}

// TestOverlayTransitionInCueSkipsMeasuredSlowAttack is the regression for the
// 2026-12-08 finding: the same fixture, the same 300 ms entrance cue, silent
// without the trim and audible with it, both measured from the decoded file.
func TestOverlayTransitionInCueSkipsMeasuredSlowAttack(t *testing.T) {
	ffmpegPath := requireFFmpeg(t)
	path := generateSlowAttackAsset(t, ffmpegPath)
	samples := decodeMonoF32(t, ffmpegPath, path)
	durationUS := int64(len(samples)) * 1_000_000 / onsetFixtureRate

	onsetMS := measuredOnsetMS(samples)
	if onsetMS < 280 || onsetMS > 340 {
		t.Fatalf("measured onset = %dms, want the slow attack near 310ms", onsetMS)
	}

	attackOnly := windowRMS(samples, 0, 300)
	body := windowRMS(samples, 280, 580)
	if body <= 0 || body < 10*attackOnly {
		t.Fatalf("window [0,300)=%.6f vs [280,580)=%.6f: the fixture must be silent on the attack and loud on the body", attackOnly, body)
	}

	trim := int64(280)
	// The cue is deliberately short so the window lands on the measured body;
	// the entrance cap is not the subject of this test.
	cueDuration := int64(300)
	style := &scriptpkg.OverlayStyleSpec{
		TransitionIn: &scriptpkg.OverlayTransitionSpec{
			Preset: "fade_in", DurationFrames: 12,
			SoundEffect: &scriptpkg.OverlayImageSoundEffect{
				AssetID: "whoosh1", DurationMS: &cueDuration, SourceInMS: &trim,
			},
		},
	}
	plan := &capmodel.OverlayPlan{
		PlanID: "plan-onset", VideoID: "video",
		Items: []capmodel.OverlayItem{{
			ID: "phrase", SceneID: "s1", Kind: "important_phrase", TemplateID: "IMPORTANT_PHRASE",
			StartMs: 0, EndMs: 3000,
		}},
	}
	timeline := capabilityaudio.CanonicalTimeline{
		Version: capabilityaudio.TimelineVersion, DurationUS: 5_000_000,
		Segments: []capabilityaudio.TimelineSegment{{
			ID: "scene_1", Index: 0, TimelineStartUS: 0, DurationUS: 5_000_000,
		}},
	}
	compiled, err := capabilityaudio.Compile(timeline, capabilityaudio.DefaultAudioProfile())
	if err != nil {
		t.Fatalf("compile fixture plan: %v", err)
	}
	source := newFakeAudioAssetSource(nil)
	canonical := capabilityaudio.CanonicalAssetID("whoosh1")
	source.assets[canonical] = capabilityaudio.ResolvedAudioAsset{AssetID: canonical, Path: path, DurationUS: durationUS}

	extended, _, err := (&Runner{audioAssetSource: source, log: zap.NewNop()}).extendAudioPlanWithOverlaySFX(
		context.Background(), "run", GenerateRequest{OverlayStyle: style},
		&GenerateResult{OverlayPlan: plan}, timeline, compiled, nil)
	if err != nil {
		t.Fatalf("extend master plan: %v", err)
	}
	var event capabilityaudio.AudioEvent
	found := false
	for _, track := range extended.Tracks {
		if track.Role != capabilityaudio.TrackSFX || len(track.Events) == 0 {
			continue
		}
		event, found = track.Events[0], true
	}
	if !found {
		t.Fatal("the entrance cue never reached the sealed SFX track")
	}

	// The window the renderer plays is [source_in, source_in+duration) of the
	// file; that is the energy the master will carry.
	playedStartMS := event.SourceInUS / 1000
	playedEndMS := (event.SourceInUS + event.DurationUS) / 1000
	played := windowRMS(samples, playedStartMS, playedEndMS)
	if played < 10*attackOnly {
		t.Fatalf("sealed cue plays [%d,%d) of the file with RMS %.6f, a cue at 0 measured %.6f: the source trim did not move the window onto the body",
			playedStartMS, playedEndMS, played, attackOnly)
	}
	if playedStartMS != 280 || playedEndMS != 580 {
		t.Fatalf("sealed cue plays [%d,%d) ms, want [280,580)", playedStartMS, playedEndMS)
	}
	if event.TimelineStartUS != 0 {
		t.Fatalf("sealed cue starts at %dus, want the item start", event.TimelineStartUS)
	}
}

// TestOverlayTransitionInWithoutTrimPlaysTheAttack pins the defect this test
// suite exists for: the same cue with no source_in_ms covers only the silent
// ramp, so the fix is the trim and not a change to the cue length.
func TestOverlayTransitionInWithoutTrimPlaysTheAttack(t *testing.T) {
	ffmpegPath := requireFFmpeg(t)
	path := generateSlowAttackAsset(t, ffmpegPath)
	samples := decodeMonoF32(t, ffmpegPath, path)

	layer, err := overlaySFXLayer(scriptpkg.SoundEffectIntent{
		AssetID: "whoosh1", AtMS: 0, DurationMS: 300,
	}, int64(len(samples))*1_000_000/onsetFixtureRate, 5_000_000)
	if err != nil {
		t.Fatalf("build layer: %v", err)
	}
	if layer.SourceInUS != 0 {
		t.Fatalf("layer source_in = %dus, want 0 when the payload declares no trim", layer.SourceInUS)
	}
	played := windowRMS(samples, layer.SourceInUS/1000, (layer.SourceInUS+layer.DurationUS)/1000)
	body := windowRMS(samples, 280, 580)
	if played >= body/10 {
		t.Fatalf("untrimmed cue RMS %.6f is not the silent attack body %.6f", played, body)
	}
}
