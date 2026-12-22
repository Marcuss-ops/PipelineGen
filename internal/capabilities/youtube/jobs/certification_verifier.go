package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	youtubetypes "github.com/Marcuss-ops/PipelineGen/internal/capabilities/youtube/dto"
	kernelmedia "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
)

var ErrCertificationFailed = errors.New("youtube certification: terminal verification failure")

// CertificationReader is the narrow catalog read surface required before a
// clips job can claim terminal success. Production implementation lives in
// the usecase package and reads the PostgreSQL media SSOT.
type CertificationReader interface {
	Load(ctx context.Context, assetIDs []string) (map[string]AssetCertification, error)
}

// AssetCertification is the projection the verifier needs from the catalog.
type AssetCertification struct {
	AssetID    string
	SHA256     string
	FolderID   string
	FolderPath string
	IndexState string
	// DriveFileID is a producer-local location used only by the verifier's
	// in-memory check; the asset ID remains the sole durable identity.
	DriveFileID string `json:"-"`
	Metadata    map[string]any
}

type VerificationInput struct {
	Response          *youtubetypes.ExtractResponse
	Checkpoint        *ExtractionCheckpoint
	ExpectedKeys      []string
	Certifications    map[string]AssetCertification
	CopyrightRequired bool
	DriveRequired     bool
	IndexRequired     bool
	Scope             string
}

type VerificationIssue struct {
	Code    string
	AssetID string
	Message string
	Pending bool
}

type VerificationReport struct {
	Scope    string
	Checked  int
	Issues   []VerificationIssue
	Verified bool
}

func (r VerificationReport) HasTerminalIssues() bool {
	for _, issue := range r.Issues {
		if !issue.Pending {
			return true
		}
	}
	return false
}

func (r VerificationReport) HasPendingDelivery() bool {
	for _, issue := range r.Issues {
		if issue.Pending {
			return true
		}
	}
	return false
}

func (r VerificationReport) Error() string {
	parts := make([]string, 0, len(r.Issues))
	for _, issue := range r.Issues {
		parts = append(parts, fmt.Sprintf("%s:%s:%s", issue.Code, issue.AssetID, issue.Message))
	}
	return "certification_failed: " + strings.Join(parts, "; ")
}

// VerifyCertification implements the ten terminal checks from CP-04. Delivery
// issues are pending (deferral); every certification issue is terminal.
func VerifyCertification(in VerificationInput) VerificationReport {
	report := VerificationReport{Scope: in.Scope, Verified: true}
	if in.Response == nil {
		report.Issues = append(report.Issues, VerificationIssue{Code: "TERMINAL_EMPTY_RESPONSE"})
		report.Verified = false
		return report
	}
	items, err := dedupeExtractItems(in.Response)
	if err != nil {
		report.Issues = append(report.Issues, VerificationIssue{Code: "TERMINAL_DUPLICATE", Message: err.Error()})
		report.Verified = false
		return report
	}
	seen := map[string]bool{}
	for _, item := range items {
		key := canonicalResultKey(in.Response.VideoID, item)
		if seen[key] {
			report.Issues = append(report.Issues, VerificationIssue{Code: "TERMINAL_DUPLICATE", AssetID: key})
			continue
		}
		seen[key] = true
		report.Checked++

		cert, hasCert := in.Certifications[item.ID]
		if !hasCert {
			report.Issues = append(report.Issues, VerificationIssue{Code: "TERMINAL_MISSING_ASSET", AssetID: key})
			continue
		}
		if item.ContentSHA256 == "" || (cert.SHA256 != "" && !strings.EqualFold(cert.SHA256, item.ContentSHA256)) {
			report.Issues = append(report.Issues, VerificationIssue{Code: "TERMINAL_SHA_MISMATCH", AssetID: key,
				Message: fmt.Sprintf("result=%s catalog=%s", item.ContentSHA256, cert.SHA256)})
		}
		if in.CopyrightRequired {
			verifyReceipt(&report, key, cert.Metadata, item.ContentSHA256)
		}
		if in.DriveRequired && cert.DriveFileID == "" {
			report.Issues = append(report.Issues, VerificationIssue{Code: "DEFER_DRIVE_PENDING", AssetID: key, Pending: true})
		}
		if in.IndexRequired && !strings.EqualFold(cert.IndexState, "INDEXED") {
			report.Issues = append(report.Issues, VerificationIssue{Code: "DEFER_INDEX_PENDING", AssetID: key, Pending: true})
		}
		if in.Response.DriveFolderID != "" && cert.FolderID != "" && cert.FolderID != in.Response.DriveFolderID {
			report.Issues = append(report.Issues, VerificationIssue{Code: "TERMINAL_FOLDER_MISMATCH", AssetID: key,
				Message: fmt.Sprintf("want=%s got=%s", in.Response.DriveFolderID, cert.FolderID)})
		}
		if previous, ok := cert.Metadata["indexed_content_hash"].(string); ok && previous != "" &&
			item.ContentSHA256 != "" && !strings.EqualFold(previous, item.ContentSHA256) {
			report.Issues = append(report.Issues, VerificationIssue{Code: "TERMINAL_STALE_CERT", AssetID: key,
				Message: fmt.Sprintf("indexed=%s current=%s", previous, item.ContentSHA256)})
		}
	}
	for _, expected := range in.ExpectedKeys {
		if !seen[expected] {
			report.Issues = append(report.Issues, VerificationIssue{Code: "TERMINAL_INCOMPLETE", AssetID: expected})
		}
	}
	report.Verified = len(report.Issues) == 0
	return report
}

func verifyReceipt(report *VerificationReport, key string, metadata map[string]any, outputSHA string) {
	raw, exists := metadata["copyright_receipt"]
	if !exists || raw == nil {
		report.Issues = append(report.Issues, VerificationIssue{Code: "TERMINAL_RECEIPT_MISSING", AssetID: key})
		return
	}
	receiptMap, ok := raw.(map[string]any)
	if !ok {
		report.Issues = append(report.Issues, VerificationIssue{Code: "TERMINAL_RECEIPT_SHAPE", AssetID: key})
		return
	}
	encoded, err := json.Marshal(receiptMap)
	if err != nil {
		report.Issues = append(report.Issues, VerificationIssue{Code: "TERMINAL_RECEIPT_SHAPE", AssetID: key, Message: err.Error()})
		return
	}
	var receipt kernelmedia.TransformReceipt
	if err := json.Unmarshal(encoded, &receipt); err != nil {
		report.Issues = append(report.Issues, VerificationIssue{Code: "TERMINAL_RECEIPT_SHAPE", AssetID: key, Message: err.Error()})
		return
	}
	if receipt.ProfileRevision != kernelmedia.CopyrightProfileRevision {
		report.Issues = append(report.Issues, VerificationIssue{Code: "TERMINAL_RECEIPT_POLICY", AssetID: key,
			Message: fmt.Sprintf("profile=%q", receipt.ProfileRevision)})
	}
	if !strings.EqualFold(receipt.OutputSHA256, outputSHA) {
		report.Issues = append(report.Issues, VerificationIssue{Code: "TERMINAL_RECEIPT_POLICY", AssetID: key,
			Message: fmt.Sprintf("receipt_sha=%s result_sha=%s", receipt.OutputSHA256, outputSHA)})
	}
	if !receipt.VideoFilterApplied {
		report.Issues = append(report.Issues, VerificationIssue{Code: "TERMINAL_RECEIPT_UNAPPLIED", AssetID: key})
	}
}
