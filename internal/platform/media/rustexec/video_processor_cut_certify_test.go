package rustexec

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	stockpipeline "github.com/Marcuss-ops/PipelineGen/internal/capabilities/assets/providers/stock/stockpipeline"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/mediaexec"
	kernelmedia "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/media/assemblyready"
)

type certifiedCutRunner struct {
	output string
}

func (r *certifiedCutRunner) Run(_ context.Context, _ string, input []byte) ([]byte, []byte, error) {
	var req request
	if err := json.Unmarshal(input, &req); err != nil {
		return nil, nil, err
	}
	out := req.Jobs[0].OutputPath
	if err := os.WriteFile(out, []byte("rust-cut-bytes"), 0o600); err != nil {
		return nil, nil, err
	}
	body, err := json.Marshal(response{
		OK:        true,
		Operation: string(OperationCutBatch),
		Items: []cutItem{{
			JobID: out, OutputPath: out, Status: "succeeded", SizeBytes: int64(len("rust-cut-bytes")),
			SHA256:               "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
			VideoExtradataSHA256: kernelmedia.CanonicalVideoExtradataSHA256,
		}},
	})
	return body, nil, err
}

type fakeCertifier struct {
	repair bool
	err    error
}

func (f fakeCertifier) Certify(_ context.Context, path string) (assemblyready.VideoFacts, error) {
	if f.err != nil {
		return assemblyready.VideoFacts{}, f.err
	}
	if f.repair {
		if err := os.WriteFile(path, []byte("repaired-bytes"), 0o600); err != nil {
			return assemblyready.VideoFacts{}, err
		}
	}
	return assemblyready.VideoFacts{FirstPacketPTSKnown: true}, nil
}

func TestCutPublishesTheIdentityOfTheCertifiedBytes(t *testing.T) {
	output := filepath.Join(t.TempDir(), "clip.mp4")
	client := NewClientWithExecutor(nil, nil)
	client.runner = &certifiedCutRunner{output: output}
	processor := &VideoProcessor{
		client:    client,
		certifier: fakeCertifier{repair: true},
		policy:    mediaexec.EncoderPolicy{Codec: "libx264", Preset: "veryfast", CRF: 23},
		profile: mediaexec.VideoProfile{
			Width: 1920, Height: 1080, FPSNum: 24, FPSDen: 1, KeyframeInterval: 48,
			AudioCodec: "aac", AudioBitrate: "128k", SampleRate: 48000, Channels: 2,
		},
	}
	result, err := processor.Cut(context.Background(), stockpipeline.CutRequest{
		SourcePath: "/source.mp4",
		Jobs:       []stockpipeline.CutJob{{StartSec: 0, EndSec: 5, OutputPath: output}},
	})
	if err != nil {
		t.Fatalf("Cut: %v", err)
	}
	item := result.Items[0]
	if item.Status != stockpipeline.CutItemStatusValidated {
		t.Fatalf("status = %s, want validated (err=%v)", item.Status, item.Err)
	}
	// A repair rewrote the bytes: the Rust SHA is stale and must not be the
	// identity the publisher records.
	sum := sha256.Sum256([]byte("repaired-bytes"))
	if want := hex.EncodeToString(sum[:]); item.SHA256Hex != want {
		t.Fatalf("SHA = %q, want the repaired bytes %q", item.SHA256Hex, want)
	}
	if item.SizeBytes != int64(len("repaired-bytes")) {
		t.Fatalf("size = %d, want %d", item.SizeBytes, len("repaired-bytes"))
	}
}

func TestCutFailsClosedWhenCertificationCannotProveTheOrigin(t *testing.T) {
	output := filepath.Join(t.TempDir(), "clip.mp4")
	client := NewClientWithExecutor(nil, nil)
	client.runner = &certifiedCutRunner{output: output}
	processor := &VideoProcessor{
		client:    client,
		certifier: fakeCertifier{err: fmt.Errorf("timestamp iniziale video non misurato")},
		policy:    mediaexec.EncoderPolicy{Codec: "libx264", Preset: "veryfast", CRF: 23},
		profile: mediaexec.VideoProfile{
			Width: 1920, Height: 1080, FPSNum: 24, FPSDen: 1, KeyframeInterval: 48,
			AudioCodec: "aac", AudioBitrate: "128k", SampleRate: 48000, Channels: 2,
		},
	}
	result, err := processor.Cut(context.Background(), stockpipeline.CutRequest{
		SourcePath: "/source.mp4",
		Jobs:       []stockpipeline.CutJob{{StartSec: 0, EndSec: 5, OutputPath: output}},
	})
	if err != nil {
		t.Fatalf("Cut: %v", err)
	}
	item := result.Items[0]
	if item.Status != stockpipeline.CutItemStatusFailed {
		t.Fatalf("status = %s, want failed", item.Status)
	}
	if item.SHA256Hex != "" {
		t.Fatalf("uncertified clip published SHA %q", item.SHA256Hex)
	}
	if item.Err == nil {
		t.Fatal("failed certification produced no error")
	}
}
