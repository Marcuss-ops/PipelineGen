package rustexec

import (
	"encoding/json"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/mediaexec"
)

func TestRequestValidateMediaexecV2Operations(t *testing.T) {
	tests := []struct {
		name string
		req  request
		want string
	}{
		{
			name: "probe requires source",
			req:  request{Version: ProtocolVersion, Operation: OperationProbe},
			want: "probe: source_path is required",
		},
		{
			name: "cut batch requires jobs",
			req:  request{Version: ProtocolVersion, Operation: OperationCutBatch, SourcePath: "/input.mp4"},
			want: "cut_batch: jobs are required",
		},
		{
			name: "render audio plan requires plan",
			req:  request{Version: ProtocolVersion, Operation: OperationRenderAudioPlan, OutputPath: "/out.m4a"},
			want: "render_audio_plan: audio_plan is required",
		},
		{
			name: "normalize requires source",
			req:  request{Version: ProtocolVersion, Operation: OperationNormalize, OutputPath: "/out.mp4"},
			want: "normalize: source_path is required",
		},
		{
			name: "preflight requires its payload",
			req:  request{Version: ProtocolVersion, Operation: OperationPreflight},
			want: "preflight: preflight is required",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.req.Validate(); err == nil || err.Error() != tt.want {
				t.Fatalf("Validate() error = %v, want %q", err, tt.want)
			}
		})
	}
}

func TestRequestValidateRejectsUnsupportedVersionAndOperation(t *testing.T) {
	if err := (request{Version: "mediaexec.v1", Operation: OperationHealth}).Validate(); err == nil {
		t.Fatal("Validate() accepted unsupported protocol version")
	}
	if err := (request{Version: ProtocolVersion, Operation: Operation("run_command")}).Validate(); err == nil {
		t.Fatal("Validate() accepted unsupported operation")
	}
}

func TestRequestValidateAcceptsHealthEnvelope(t *testing.T) {
	req := request{Version: ProtocolVersion, Operation: OperationHealth}
	if err := req.Validate(); err != nil {
		t.Fatalf("Validate() error = %v", err)
	}
}

// TestResponseDecodesAudioPreMixTimings pins the wire names of the pre-mix
// stage timings. They are optional (omitted when unmeasured), so a renamed or
// misspelled tag would silently surface as a zero-length operation instead of
// failing: the decode is asserted explicitly.
func TestResponseDecodesAudioPreMixTimings(t *testing.T) {
	raw := []byte(`{"ok":true,"operation":"render_audio_plan","metadata":{"prepare_ms":640,"loudness_ms":420,"mix_ms":3120}}`)
	var resp response
	if err := json.Unmarshal(raw, &resp); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if resp.Metadata == nil {
		t.Fatal("metadata not decoded")
	}
	if resp.Metadata.PrepareMS != 640 || resp.Metadata.LoudnessMS != 420 || resp.Metadata.MixMS != 3120 {
		t.Fatalf("pre-mix timings = prepare %d, loudness %d, mix %d; want 640/420/3120",
			resp.Metadata.PrepareMS, resp.Metadata.LoudnessMS, resp.Metadata.MixMS)
	}
}

// TestRequestCarriesDecodeAndThreadCapacityPolicy pins the two optional
// capacity knobs: an explicit value must reach the executor under its wire
// name, and an unset value must be omitted entirely so the Rust side keeps
// its historical behaviour (auto decode, FFmpeg-chosen thread count).
func TestRequestCarriesDecodeAndThreadCapacityPolicy(t *testing.T) {
	explicit, err := json.Marshal(request{
		Version: ProtocolVersion, Operation: OperationCutBatch,
		SourcePath: "/in.mp4", DecodeAccelerator: "cuda", EncoderThreads: 4,
		Jobs: []cutRequestJob{{JobID: "a", StartSec: 0, EndSec: 1, OutputPath: "/a.mp4"}},
	})
	if err != nil {
		t.Fatalf("marshal explicit capacity policy: %v", err)
	}
	var withPolicy map[string]any
	if err := json.Unmarshal(explicit, &withPolicy); err != nil {
		t.Fatalf("decode explicit capacity policy: %v", err)
	}
	if got := withPolicy["decode_accelerator"]; got != "cuda" {
		t.Fatalf("decode_accelerator = %v, want \"cuda\"", got)
	}
	if got := withPolicy["encoder_threads"]; got != float64(4) {
		t.Fatalf("encoder_threads = %v, want 4", got)
	}

	omitted, err := json.Marshal(request{
		Version: ProtocolVersion, Operation: OperationCutBatch, SourcePath: "/in.mp4",
	})
	if err != nil {
		t.Fatalf("marshal default capacity policy: %v", err)
	}
	// A fresh map: unmarshalling into a non-nil map would merge into the
	// previous payload and hide a field that was actually omitted.
	var withoutPolicy map[string]any
	if err := json.Unmarshal(omitted, &withoutPolicy); err != nil {
		t.Fatalf("decode default capacity policy: %v", err)
	}
	for _, key := range []string{"decode_accelerator", "encoder_threads"} {
		if value, present := withoutPolicy[key]; present {
			t.Fatalf("%s must be omitted when unset, got %v", key, value)
		}
	}
}

// TestCutAndNormalizeCarriesEncoderThreadBudget pins the second half of the
// thread-budget fix: Cut already forwarded EncoderThreads, but
// CutAndNormalize silently dropped it, so concurrent clip encodes all used
// FFmpeg's own (~1.5x cores) heuristic. A configured budget must reach the
// wire under its canonical name; 0 must stay absent so an unconfigured host
// keeps byte-for-byte the historical encode.
func TestCutAndNormalizeCarriesEncoderThreadBudget(t *testing.T) {
	profile := mediaexec.VideoProfile{
		Width: 1920, Height: 1080, FPSNum: 24, FPSDen: 1, KeyframeInterval: 48,
		AudioCodec: "aac", AudioBitrate: "192k", SampleRate: 48000, Channels: 2,
	}
	build := func(threads int) map[string]any {
		processor := &VideoProcessor{encoderThreads: threads}
		wire := processor.cutAndNormalizeWire(
			"/in.mp4", "/out.mp4", 1, 6,
			mediaexec.CutAndNormalizeOptions{NoAudio: false}, profile,
			"libx264", "veryfast", 23,
		)
		raw, err := json.Marshal(wire)
		if err != nil {
			t.Fatalf("marshal cut_and_normalize request: %v", err)
		}
		var fields map[string]any
		if err := json.Unmarshal(raw, &fields); err != nil {
			t.Fatalf("decode cut_and_normalize request: %v", err)
		}
		return fields
	}

	if got := build(4)["encoder_threads"]; got != float64(4) {
		t.Fatalf("encoder_threads = %v, want 4", got)
	}
	if value, present := build(0)["encoder_threads"]; present {
		t.Fatalf("encoder_threads must be omitted when unset, got %v", value)
	}
}

// TestCutAndNormalizeCarriesCopyright pins the last hop of the treatment:
// the mediaexec.v2 request must carry the canonical `copyright` object with
// the Rust contract's three keys, and an untreated render must omit the key
// entirely so its bytes stay identical to the historical cut.
func TestCutAndNormalizeCarriesCopyright(t *testing.T) {
	profile := mediaexec.VideoProfile{
		Width: 1920, Height: 1080, FPSNum: 24, FPSDen: 1, KeyframeInterval: 48,
		AudioCodec: "aac", AudioBitrate: "192k", SampleRate: 48000, Channels: 2,
	}
	build := func(copyright *mediaexec.CopyrightTransform) map[string]any {
		processor := &VideoProcessor{}
		wire := processor.cutAndNormalizeWire(
			"/in.mp4", "/out.mp4", 1, 6,
			mediaexec.CutAndNormalizeOptions{NoAudio: false, Copyright: copyright}, profile,
			"libx264", "veryfast", 23,
		)
		// The transport stamps the version when it sends; validate the same
		// envelope the executor will receive.
		wire.Version = ProtocolVersion
		if err := wire.Validate(); err != nil {
			t.Fatalf("cut_and_normalize request failed validation: %v", err)
		}
		raw, err := json.Marshal(wire)
		if err != nil {
			t.Fatalf("marshal cut_and_normalize request: %v", err)
		}
		var fields map[string]any
		if err := json.Unmarshal(raw, &fields); err != nil {
			t.Fatalf("decode cut_and_normalize request: %v", err)
		}
		return fields
	}

	treated := build(&mediaexec.CopyrightTransform{ZoomPercent: 5, Mirror: true, OldTVAudio: true})
	block, ok := treated["copyright"].(map[string]any)
	if !ok {
		t.Fatalf("copyright block missing from cut_and_normalize wire: %v", treated["copyright"])
	}
	if block["zoom_percent"] != float64(5) || block["mirror"] != true || block["old_tv_audio"] != true {
		t.Fatalf("copyright block drift: %+v", block)
	}

	if value, present := build(nil)["copyright"]; present {
		t.Fatalf("copyright must be omitted when unset, got %v", value)
	}
}

// TestRequestValidateRejectsOutOfRangeCopyright keeps the treatment fail-closed
// before the executor spawn: the Rust side rejects the same bounds, so a bad
// value must be a Go error, not a failed render after a download.
func TestRequestValidateRejectsOutOfRangeCopyright(t *testing.T) {
	for _, zoom := range []float64{-1, 25.5, 1e9} {
		req := request{
			Version: ProtocolVersion, Operation: OperationCutAndNormalize,
			SourcePath: "/in.mp4", OutputPath: "/out.mp4",
			Copyright: &cutRequestCopyright{ZoomPercent: zoom},
		}
		if err := req.Validate(); err == nil {
			t.Fatalf("Validate() accepted zoom_percent %v", zoom)
		}
	}
	ok := request{
		Version: ProtocolVersion, Operation: OperationCutAndNormalize,
		SourcePath: "/in.mp4", OutputPath: "/out.mp4",
		Copyright: &cutRequestCopyright{ZoomPercent: 25, Mirror: true},
	}
	if err := ok.Validate(); err != nil {
		t.Fatalf("Validate() rejected the boundary value 25: %v", err)
	}
}

func TestRequestValidateAcceptsRenderAudioPlanEnvelope(t *testing.T) {
	req := request{Version: ProtocolVersion, Operation: OperationRenderAudioPlan, OutputPath: "/tmp/final_audio.m4a", AudioPlan: json.RawMessage(`{"version":"compiled-audio-plan.v1"}`), AudioAssets: []audioAsset{{AssetID: "vo-1", Path: "/tmp/vo.mp3"}}}
	if err := req.Validate(); err != nil {
		t.Fatalf("Validate() error = %v", err)
	}
}
