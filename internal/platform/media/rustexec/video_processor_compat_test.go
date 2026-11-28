package rustexec

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/mediaexec"
)

func TestNormalizeRejectsNonCanonicalLegacyOverrides(t *testing.T) {
	runner := &fakeRunner{stdout: []byte(`{"ok":true,"operation":"normalize"}`)}
	client := NewClient("muscles", "ffmpeg", nil)
	client.runner = runner
	processor := &VideoProcessor{
		client:  client,
		policy:  mediaexec.EncoderPolicy{Codec: "h264_nvenc", Preset: "p1", CRF: 23},
		profile: mediaexec.VideoProfile{}.WithDefaults(),
	}

	opts := mediaexec.NormalizeOptions{
		Width: 1280, Height: 720, FPSNum: 30, FPSDen: 1, KeyframeInterval: 60,
		Codec: "libx264", Preset: "slow", CRF: 20,
		KeepAudio: true,
	}
	if err := processor.Normalize(context.Background(), "in.mp4", "out.mp4", opts); err == nil {
		t.Fatal("Normalize() accepted non-canonical encoder/profile overrides")
	}
	if runner.input != nil {
		t.Fatalf("Rust runner was called before rejecting non-canonical overrides: %s", runner.input)
	}
}

func TestCutAndNormalizeUsesCanonicalPolicyWhenScalarsAreEmpty(t *testing.T) {
	runner := &fakeRunner{stdout: []byte(`{"ok":true,"operation":"cut_and_normalize"}`)}
	client := NewClient("muscles", "ffmpeg", nil)
	client.runner = runner
	processor := &VideoProcessor{client: client, profile: mediaexec.VideoProfile{}.WithDefaults()}

	opts := mediaexec.CutAndNormalizeOptions{
		Policy: mediaexec.EncoderPolicy{Codec: "libx264", Preset: "veryfast", CRF: 23},
	}
	if err := processor.CutAndNormalize(context.Background(), "in.mp4", "out.mp4", "0", "2", opts); err != nil {
		t.Fatalf("CutAndNormalize() error = %v", err)
	}

	var sent request
	if err := json.Unmarshal(runner.input, &sent); err != nil {
		t.Fatalf("decode request: %v", err)
	}
	if sent.Codec != "libx264" || sent.Preset != "veryfast" || sent.CRF != 23 {
		t.Fatalf("canonical policy was not applied: %+v", sent)
	}
}

func TestCutAndNormalizeRejectsNonCanonicalLegacyOverrides(t *testing.T) {
	runner := &fakeRunner{stdout: []byte(`{"ok":true,"operation":"cut_and_normalize"}`)}
	client := NewClient("muscles", "ffmpeg", nil)
	client.runner = runner
	processor := &VideoProcessor{
		client:  client,
		policy:  mediaexec.EncoderPolicy{Codec: "h264_nvenc", Preset: "p1", CRF: 23},
		profile: mediaexec.VideoProfile{}.WithDefaults(),
	}

	opts := mediaexec.CutAndNormalizeOptions{
		Width: 1024, Height: 576, FPSNum: 25, FPSDen: 1,
		Codec: "libx265", Preset: "medium", CRF: 22,
	}
	if err := processor.CutAndNormalize(context.Background(), "in.mp4", "out.mp4", "0", "2", opts); err == nil {
		t.Fatal("CutAndNormalize() accepted non-canonical legacy overrides")
	}
	if runner.input != nil {
		t.Fatalf("Rust runner was called before rejecting non-canonical overrides: %s", runner.input)
	}
}
