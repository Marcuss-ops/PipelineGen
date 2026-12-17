package rustexec

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/mediaexec"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
	kernelmedia "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
)

type receiptRunner struct {
	captured request
	missing  bool
	badSHA   bool
	audioOff bool
}

func (r *receiptRunner) Run(_ context.Context, _ string, input []byte) ([]byte, []byte, error) {
	var req request
	if err := json.Unmarshal(input, &req); err != nil {
		return nil, nil, err
	}
	if req.Operation != OperationProbe {
		r.captured = req
	}
	if req.Operation == OperationProbe {
		return []byte(`{"ok":true,"operation":"probe","metadata":{"video_extradata_sha256":"` + kernelmedia.CanonicalVideoExtradataSHA256 + `"}}`), nil, nil
	}
	if err := os.WriteFile(req.OutputPath, []byte("treated-bytes"), 0o600); err != nil {
		return nil, nil, err
	}
	sha, _, err := digest.SHA256File(req.OutputPath)
	if err != nil {
		return nil, nil, err
	}
	if r.badSHA {
		sha = strings.Repeat("b", 64)
	}
	var resp response
	if r.missing {
		resp = response{OK: true, Operation: string(req.Operation)}
	} else {
		resp = response{OK: true, Operation: string(req.Operation), TransformReceipt: &kernelmedia.TransformReceipt{
			ProfileRevision: kernelmedia.CopyrightProfileRevision,
			ZoomPercent:     5, Mirror: true, OldTVAudio: true,
			VideoFilterApplied: true, AudioFilterApplied: !r.audioOff,
			AudioStatus: func() string {
				if r.audioOff {
					return "unavailable_no_audio"
				}
				return "applied"
			}(),
			OutputSHA256: sha,
		}}
	}
	out, _ := json.Marshal(resp)
	return out, nil, nil
}

func receiptProcessor(r *receiptRunner) *VideoProcessor {
	client := NewClient("muscles", "ffmpeg", nil)
	client.runner = r
	return &VideoProcessor{client: client, profile: mediaexec.VideoProfile{}.WithDefaults()}
}

func TestCutAndNormalizeWithReceiptAcceptedAndVerified(t *testing.T) {
	r := &receiptRunner{}
	p := receiptProcessor(r)
	out := filepath.Join(t.TempDir(), "out.mp4")
	opts := mediaexec.CutAndNormalizeOptions{
		Policy:    mediaexec.EncoderPolicy{Codec: "libx264", Preset: "veryfast", CRF: 23},
		Copyright: &mediaexec.CopyrightTransform{ZoomPercent: 5, Mirror: true, OldTVAudio: true},
	}
	receipt, err := p.CutAndNormalizeWithReceipt(context.Background(), "in.mp4", out, "0", "2", opts)
	if err != nil {
		t.Fatalf("CutAndNormalizeWithReceipt: %v", err)
	}
	if receipt.OutputSHA256 == "" || !receipt.AudioFilterApplied || receipt.AudioStatus != "applied" {
		t.Fatalf("receipt = %+v", receipt)
	}
	if r.captured.Copyright == nil || r.captured.Copyright.ZoomPercent != 5 {
		t.Fatalf("copyright not forwarded: %+v", r.captured.Copyright)
	}
}

func TestCutAndNormalizeWithReceiptFailsClosed(t *testing.T) {
	opts := mediaexec.CutAndNormalizeOptions{
		Policy:    mediaexec.EncoderPolicy{Codec: "libx264", Preset: "veryfast", CRF: 23},
		Copyright: &mediaexec.CopyrightTransform{ZoomPercent: 5, Mirror: true, OldTVAudio: true},
	}
	for _, tc := range []struct {
		name string
		r    *receiptRunner
		want string
	}{
		{"missing", &receiptRunner{missing: true}, "COPYRIGHT_RECEIPT_MISSING"},
		{"sha", &receiptRunner{badSHA: true}, "COPYRIGHT_RECEIPT_SHA"},
		{"audio", &receiptRunner{audioOff: true}, "COPYRIGHT_RECEIPT_AUDIO"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := receiptProcessor(tc.r)
			out := filepath.Join(t.TempDir(), "out.mp4")
			_, err := p.CutAndNormalizeWithReceipt(context.Background(), "in.mp4", out, "0", "2", opts)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err=%v, want %s", err, tc.want)
			}
			if _, statErr := os.Stat(out); !os.IsNotExist(statErr) {
				t.Fatalf("failed cut left output on disk: %v", statErr)
			}
		})
	}
}

func TestCutAndNormalizeWithReceiptIgnoresAbsentReceiptWhenUntreated(t *testing.T) {
	r := &receiptRunner{missing: true}
	p := receiptProcessor(r)
	out := filepath.Join(t.TempDir(), "out.mp4")
	opts := mediaexec.CutAndNormalizeOptions{Policy: mediaexec.EncoderPolicy{Codec: "libx264", Preset: "veryfast", CRF: 23}}
	if _, err := p.CutAndNormalizeWithReceipt(context.Background(), "in.mp4", out, "0", "2", opts); err != nil {
		t.Fatalf("untreated cut: %v", err)
	}
}
