package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	jobtools "github.com/Marcuss-ops/PipelineGen/internal/capabilities/jobs"
	youtubetypes "github.com/Marcuss-ops/PipelineGen/internal/capabilities/youtube/dto"
	job "github.com/Marcuss-ops/PipelineGen/internal/kernel/job"
	kernelmedia "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

const certAsset = "yt_VID_10_24_v1"
const certSHA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

func certificationFixture() VerificationInput {
	receipt := map[string]any{
		"profile_revision":     kernelmedia.CopyrightProfileRevision,
		"zoom_percent":         float64(5),
		"mirror":               true,
		"old_tv_audio":         true,
		"video_filter_applied": true,
		"audio_filter_applied": true,
		"audio_status":         "applied",
		"output_sha256":        certSHA,
	}
	return VerificationInput{
		Response: &youtubetypes.ExtractResponse{
			OK: true, VideoID: "VID", DriveFolderID: "folder-1",
			Items: []youtubetypes.ExtractItem{{
				ID: certAsset, Status: "processed", ContentSHA256: certSHA,
				StartSeconds: 10, EndSeconds: 24,
			}},
		},
		ExpectedKeys: []string{certAsset},
		Certifications: map[string]AssetCertification{
			certAsset: {
				AssetID: certAsset, SHA256: certSHA, FolderID: "folder-1",
				IndexState: "INDEXED", DriveFileID: "drive-1",
				Metadata: map[string]any{"copyright_receipt": receipt},
			},
		},
		CopyrightRequired: true,
		DriveRequired:     true,
		IndexRequired:     true,
		Scope:             "batch_subset",
	}
}

func TestVerifyCertificationAcceptsCompleteBatch(t *testing.T) {
	report := VerifyCertification(certificationFixture())
	require.True(t, report.Verified, "issues: %+v", report.Issues)
	require.Equal(t, 1, report.Checked)
}

func TestVerifyCertificationRejectsMissingReceipt(t *testing.T) {
	input := certificationFixture()
	input.Certifications[certAsset] = AssetCertification{
		AssetID: certAsset, SHA256: certSHA, FolderID: "folder-1",
		IndexState: "INDEXED", DriveFileID: "drive-1", Metadata: map[string]any{},
	}
	report := VerifyCertification(input)
	require.False(t, report.Verified)
	require.True(t, report.HasTerminalIssues())
	require.Contains(t, report.Error(), "TERMINAL_RECEIPT_MISSING")
}

func TestVerifyCertificationRejectsStringReceipt(t *testing.T) {
	input := certificationFixture()
	raw, _ := json.Marshal(map[string]any{"profile_revision": kernelmedia.CopyrightProfileRevision})
	cert := input.Certifications[certAsset]
	cert.Metadata = map[string]any{"copyright_receipt": string(raw)}
	input.Certifications[certAsset] = cert

	report := VerifyCertification(input)
	require.False(t, report.Verified)
	require.Contains(t, report.Error(), "TERMINAL_RECEIPT_SHAPE")
}

func TestVerifyCertificationSeparatesPendingDelivery(t *testing.T) {
	input := certificationFixture()
	cert := input.Certifications[certAsset]
	cert.DriveFileID = ""
	input.Certifications[certAsset] = cert

	report := VerifyCertification(input)
	require.False(t, report.Verified)
	require.False(t, report.HasTerminalIssues())
	require.True(t, report.HasPendingDelivery())
	require.Contains(t, report.Error(), "DEFER_DRIVE_PENDING")
}

func TestVerifyCertificationDetectsStaleIndexedContent(t *testing.T) {
	input := certificationFixture()
	cert := input.Certifications[certAsset]
	cert.Metadata["indexed_content_hash"] = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	input.Certifications[certAsset] = cert

	report := VerifyCertification(input)
	require.False(t, report.Verified)
	require.Contains(t, report.Error(), "TERMINAL_STALE_CERT")
}

type fakeCertificationReader struct {
	certs map[string]AssetCertification
}

func (f *fakeCertificationReader) Load(context.Context, []string) (map[string]AssetCertification, error) {
	return f.certs, nil
}

func TestHandleJobFailsTerminalOnMissingCertification(t *testing.T) {
	t.Setenv("VELOX_CLIPS_DELIVERY_TIMEOUT", "900")
	payload, _ := json.Marshal(map[string]any{
		"url":       "https://www.youtube.com/watch?v=certify1234",
		"copyright": map[string]any{"zoom_percent": 5, "mirror": true, "old_tv_audio": true},
	})
	svc := &barrierExtractor{summary: terminalSummary()}
	h := NewJobHandler(svc, zap.NewNop())
	h.SetCertificationReader(&fakeCertificationReader{certs: map[string]AssetCertification{
		"asset-1": {AssetID: "asset-1", SHA256: certSHA, IndexState: "INDEXED", DriveFileID: "drive", Metadata: map[string]any{}},
	}})

	res, err := h.HandleJob(context.Background(), &job.Job{ID: "job-cert-gate", Payload: payload}, &jobtools.JobTools{})
	require.Error(t, err)
	require.True(t, errors.Is(err, ErrCertificationFailed))
	verification, ok := res["verification"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, false, verification["ok"])
}

func TestHandleJobSkipsCertificationForProbe(t *testing.T) {
	t.Setenv("VELOX_CLIPS_DELIVERY_TIMEOUT", "900")
	payload, _ := json.Marshal(map[string]any{
		"url":   "https://www.youtube.com/watch?v=probe123456",
		"probe": true, "register": false,
		"copyright": map[string]any{"zoom_percent": 5},
	})
	svc := &countingExtractor{summary: &youtubetypes.DeliverySummary{Terminal: true}}
	h := NewJobHandler(svc, zap.NewNop())
	h.SetCertificationReader(&fakeCertificationReader{})

	_, err := h.HandleJob(context.Background(), &job.Job{ID: "job-cert-probe", Payload: payload}, &jobtools.JobTools{})
	require.NoError(t, err)
	require.Equal(t, 1, svc.extractCalls())
	_ = time.Now()
}
