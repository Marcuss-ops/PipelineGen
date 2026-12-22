package finalization

import (
	"errors"
	"fmt"
	"strings"
)

// DeliveryReceipt is the persisted proof of ONE delivered output (VS-19).
// It is the only thing allowed to move a local-finalization job to SUCCEEDED.
type DeliveryReceipt struct {
	RunID              string `json:"run_id"`
	Revision           int    `json:"revision"`
	PlanSHA256         string `json:"plan_sha256"`
	OutputSHA256       string `json:"output_sha256"`
	OutputSize         int64  `json:"output_size"`
	DriveFileID        string `json:"drive_file_id"`
	DriveLink          string `json:"drive_link"`
	DriveFolderID      string `json:"drive_folder_id"`
	VerificationMethod string `json:"verification_method"`
	VerifiedRemote     bool   `json:"verified_remote"`
	DeliveryStatus     string `json:"delivery_status"` // DELIVERED | DELIVERY_FAILED
}

// IdempotencyKey makes two publishers of the same bytes under the same
// destination collide on ONE Drive file. Neither run ID nor plan SHA belongs
// here: a later episode reusing certified bytes must reuse the published copy.
func (r DeliveryReceipt) IdempotencyKey() string {
	return strings.Join([]string{r.OutputSHA256, r.DriveFolderID}, ":")
}

// Validate enforces "SUCCEEDED only after verified delivery".
func (r DeliveryReceipt) Validate() error {
	if r.RunID == "" || r.PlanSHA256 == "" || r.OutputSHA256 == "" {
		return errors.New("delivery receipt needs run, plan and output identity")
	}
	if r.DriveFileID == "" {
		return errors.New("delivery receipt has no Drive file identity")
	}
	if r.DeliveryStatus == "DELIVERED" && !r.VerifiedRemote {
		return errors.New("DELIVERED requires verified_remote=true")
	}
	if r.VerificationMethod == "" {
		return errors.New("a receipt must state how the remote copy was verified")
	}
	return nil
}

// ReusePublished returns the existing file id when both receipts describe the
// same certified bytes and destination. The caller then avoids a second upload.
func ReusePublished(existing []DeliveryReceipt, candidate DeliveryReceipt) (string, bool) {
	for _, r := range existing {
		if r.IdempotencyKey() == candidate.IdempotencyKey() && r.VerifiedRemote {
			return r.DriveFileID, true
		}
	}
	return "", false
}

// Describe is used in operator reports and error messages.
func (r DeliveryReceipt) Describe() string {
	return fmt.Sprintf("%s sha=%s drive=%s verified=%v", r.DeliveryStatus, r.OutputSHA256[:min(12, len(r.OutputSHA256))], r.DriveFileID, r.VerifiedRemote)
}
