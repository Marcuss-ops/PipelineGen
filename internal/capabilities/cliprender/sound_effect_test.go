package cliprender

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
)

func TestSoundEffectDefaultsAndRandomPick(t *testing.T) {
	req := &RenderRequest{SourceAssetID: "clip:source"}
	req.Normalize()
	if len(req.Audio.SoundEffects) != 0 {
		t.Fatalf("no cues requested, got %d", len(req.Audio.SoundEffects))
	}

	req.Audio.SoundEffects = []SoundEffectSpec{{AtMS: 500}, {AtMS: 500}, {AtMS: 1500, DurationMS: 200, GainDB: -6}}
	req.Normalize()
	for i, cue := range req.Audio.SoundEffects {
		if cue.AssetID == "" {
			t.Fatalf("cue %d: random asset_id not resolved", i)
		}
	}
	if req.Audio.SoundEffects[0].DurationMS != DefaultSoundEffectMS || req.Audio.SoundEffects[1].DurationMS != DefaultSoundEffectMS {
		t.Errorf("default duration must be %d ms", DefaultSoundEffectMS)
	}
	if req.Audio.SoundEffects[2].DurationMS != 200 {
		t.Errorf("explicit duration must survive normalisation")
	}
	// Same source/index/params → same pick, even after a second Normalize.
	first := req.Audio.SoundEffects[0].AssetID
	req.Normalize()
	if req.Audio.SoundEffects[0].AssetID != first {
		t.Errorf("random pick must be deterministic")
	}
	if err := req.Validate(); err != nil {
		t.Errorf("normalized request with cues must validate: %v", err)
	}
}

func TestSoundEffectValidation(t *testing.T) {
	base := func() *RenderRequest {
		req := &RenderRequest{SourceAssetID: "clip:source"}
		req.Normalize()
		return req
	}

	tooLong := base()
	tooLong.Audio.SoundEffects = []SoundEffectSpec{{DurationMS: MaxSoundEffectMS + 1}}
	if err := tooLong.Validate(); err == nil {
		t.Error("duration above the 300ms cap must fail")
	}

	negativeAt := base()
	negativeAt.Audio.SoundEffects = []SoundEffectSpec{{AtMS: -1}}
	if err := negativeAt.Validate(); err == nil {
		t.Error("negative at_ms must fail")
	}

	badGain := base()
	badGain.Audio.SoundEffects = []SoundEffectSpec{{GainDB: 3}}
	if err := badGain.Validate(); err == nil {
		t.Error("positive gain must fail")
	}

	tooMany := base()
	for i := 0; i <= MaxClipSoundEffects; i++ {
		tooMany.Audio.SoundEffects = append(tooMany.Audio.SoundEffects, SoundEffectSpec{})
	}
	if err := tooMany.Validate(); err == nil {
		t.Error("more than the max cue count must fail")
	}
}

func TestSoundEffectFingerprintChanges(t *testing.T) {
	plain := &RenderRequest{SourceAssetID: "clip:source"}
	plain.Normalize()
	withSFX := &RenderRequest{SourceAssetID: "clip:source"}
	withSFX.Normalize()
	withSFX.Audio.SoundEffects = []SoundEffectSpec{{AssetID: indexedSoundEffectPool[0], AtMS: 200, DurationMS: 300}}

	a, err := plain.Fingerprint()
	if err != nil {
		t.Fatal(err)
	}
	b, err := withSFX.Fingerprint()
	if err != nil {
		t.Fatal(err)
	}
	if a == b {
		t.Error("a request with SFX must not share the plain render fingerprint")
	}
}

func TestCompileSealsSoundEffects(t *testing.T) {
	in := baseCompileInput()
	in.DurationMS = 4000
	cue := ResolvedSoundEffect{
		Asset:      &MaterializedAsset{AssetID: "sfx-1", LocalPath: "/tmp/sfx.m4a", SHA256: strings.Repeat("c", 64)},
		StartMS:    1000,
		DurationMS: 300,
		GainDB:     -6,
	}
	in.SoundEffects = []ResolvedSoundEffect{cue}

	plan, err := Compile(in)
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	if len(plan.Audio.SoundEffects) != 1 {
		t.Fatalf("sealed cues: got %d", len(plan.Audio.SoundEffects))
	}
	got := plan.Audio.SoundEffects[0]
	if got.AssetID != "sfx-1" || got.StartMS != 1000 || got.DurationMS != 300 || got.GainDB != -6 {
		t.Errorf("sealed cue: %+v", got)
	}
	if err := plan.Validate(); err != nil {
		t.Errorf("sealed plan must validate: %v", err)
	}

	// A cue window outside the clip is refused at compile time.
	in.SoundEffects[0].StartMS = 3800
	if _, err := Compile(in); err == nil {
		t.Error("cue window beyond the clip must fail")
	}
}

func TestMixSoundEffectsProducesAudio(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg not available")
	}
	dir := t.TempDir()
	source := filepath.Join(dir, "source.mp4")
	sfx := filepath.Join(dir, "sfx.m4a")
	out := filepath.Join(dir, "mixed.m4a")

	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command(ffmpeg, args...)
		if b, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("ffmpeg %v: %v: %s", args, err, b)
		}
	}
	run("-y", "-f", "lavfi", "-i", "color=c=black:s=320x180:r=24:d=1",
		"-f", "lavfi", "-i", "sine=frequency=440:sample_rate=48000:duration=1",
		"-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac", "-shortest", source)
	run("-y", "-f", "lavfi", "-i", "sine=frequency=880:sample_rate=48000:duration=0.3",
		"-c:a", "aac", sfx)

	sha, size, err := digest.SHA256File(sfx)
	if err != nil || size == 0 {
		t.Fatalf("hash sfx: %v", err)
	}
	cue := ResolvedSoundEffect{
		Asset:      &MaterializedAsset{AssetID: "sfx", LocalPath: sfx, SHA256: sha, SizeBytes: size},
		StartMS:    500,
		DurationMS: 300,
		GainDB:     -3,
	}
	if err := mixSoundEffectsAudioOnly(context.Background(), source, 1000, []ResolvedSoundEffect{cue}, out); err != nil {
		t.Fatalf("mix: %v", err)
	}
	probe, err := exec.Command("ffprobe", "-v", "error",
		"-show_entries", "stream=codec_type,codec_name,sample_rate,channels", "-of", "csv=p=0", out).Output()
	if err != nil {
		t.Fatalf("ffprobe mixed: %v", err)
	}
	if strings.Contains(string(probe), "video") {
		t.Errorf("audio-only master must not carry a video stream: %q", probe)
	}
	if !strings.Contains(string(probe), "aac") || !strings.Contains(string(probe), "48000") {
		t.Errorf("mixed audio stream: %q", probe)
	}
	if _, statErr := os.Stat(out); statErr != nil {
		t.Errorf("mixed output missing: %v", statErr)
	}
}

func TestCompileSealsExternalAudioKeepsSource(t *testing.T) {
	in := baseCompileInput()
	in.DurationMS = 4000
	in.ExternalAudio = &MaterializedAsset{
		AssetID:    "audio-ext",
		LocalPath:  "/tmp/audio.m4a",
		SHA256:     strings.Repeat("d", 64),
		SizeBytes:  2048,
		DurationMS: 4000,
	}

	plan, err := Compile(in)
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	if plan.Source.SHA256 != in.Source.SHA256 {
		t.Fatalf("external audio must not replace the video source: got %s want %s", plan.Source.SHA256, in.Source.SHA256)
	}
	if plan.Audio.ExternalAudio == nil {
		t.Fatal("external audio block was not sealed")
	}
	if plan.Audio.ExternalAudio.SHA256 != in.ExternalAudio.SHA256 || plan.Audio.ExternalAudio.DurationMS != 4000 {
		t.Errorf("sealed external audio: %+v", plan.Audio.ExternalAudio)
	}
	firstSHA := plan.PlanSHA256

	in.ExternalAudio.SHA256 = strings.Repeat("e", 64)
	second, err := Compile(in)
	if err != nil {
		t.Fatalf("Compile with different audio: %v", err)
	}
	if second.PlanSHA256 == firstSHA {
		t.Fatal("a different external audio track must change the sealed plan SHA")
	}

	in.ExternalAudio.DurationMS = 1000
	if _, err := Compile(in); err == nil {
		t.Fatal("external audio shorter than the clip must fail closed")
	}
}

// TestBatchItemsKeepIndependentSoundEffects pins that an SFX block belongs to one RenderRequest and never leaks between batch items.
func TestBatchItemsKeepIndependentSoundEffects(t *testing.T) {
	items := []RenderRequest{
		{SourceAssetID: "clip:shared", Audio: &AudioSpec{SoundEffects: []SoundEffectSpec{{AtMS: 0}}}},
		{SourceAssetID: "clip:shared", Audio: &AudioSpec{SoundEffects: []SoundEffectSpec{
			{AtMS: 0},
			{AtMS: 1500, DurationMS: 200, GainDB: -6},
		}}},
		{SourceAssetID: "clip:shared"},
	}
	fingerprints := make([]string, len(items))
	for i := range items {
		items[i].Normalize()
		if err := items[i].Validate(); err != nil {
			t.Fatalf("item %d: %v", i, err)
		}
		fingerprint, err := items[i].Fingerprint()
		if err != nil {
			t.Fatalf("item %d fingerprint: %v", i, err)
		}
		fingerprints[i] = fingerprint
	}
	if got := len(items[0].Audio.SoundEffects); got != 1 {
		t.Fatalf("item 0 cues = %d, want its own single cue", got)
	}
	if got := len(items[1].Audio.SoundEffects); got != 2 {
		t.Fatalf("item 1 cues = %d, want its own two cues", got)
	}
	if got := len(items[2].Audio.SoundEffects); got != 0 {
		t.Fatalf("item 2 cues = %d, want no inherited cue", got)
	}
	for i := range items {
		for j := range items {
			if i != j && fingerprints[i] == fingerprints[j] {
				t.Fatalf("items %d and %d share a fingerprint; the cue set must be part of the identity", i, j)
			}
		}
	}
	for i := range items[0].Audio.SoundEffects {
		if strings.TrimSpace(items[0].Audio.SoundEffects[i].AssetID) == "" {
			t.Fatalf("item 0 cue %d was not resolved", i)
		}
	}
	for i := range items[1].Audio.SoundEffects {
		if strings.TrimSpace(items[1].Audio.SoundEffects[i].AssetID) == "" {
			t.Fatalf("item 1 cue %d was not resolved", i)
		}
	}
}
