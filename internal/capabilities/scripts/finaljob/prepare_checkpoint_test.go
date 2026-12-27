package finaljob

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
)

func TestValidateDurablePrepareReceipt(t *testing.T) {
	now := time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)
	valid := &contract.RemoteFinalJobResult{
		JobID:          "job-1",
		Status:         "PREPARED",
		PreparedJobID:  "job-1",
		PreparedDigest: strings.Repeat("a", 64),
		PreparedAt:     now.Add(-2 * time.Minute).UTC().Format(time.RFC3339Nano),
	}
	if err := ValidateDurablePrepareReceipt(valid, now); err != nil {
		t.Fatalf("valid receipt rejected: %v", err)
	}
	cases := map[string]*contract.RemoteFinalJobResult{
		"nil":       nil,
		"no job":    {Status: "PREPARED"},
		"mismatch":  {JobID: "job-1", PreparedJobID: "job-2"},
		"bad stamp": {JobID: "job-1", PreparedAt: "not-a-time"},
		"stale":     {JobID: "job-1", PreparedAt: now.Add(-11 * time.Minute).UTC().Format(time.RFC3339Nano)},
	}
	for name, receipt := range cases {
		t.Run(name, func(t *testing.T) {
			err := ValidateDurablePrepareReceipt(receipt, now)
			if receipt == nil {
				if err != nil {
					t.Fatalf("nil receipt must be accepted: %v", err)
				}
				return
			}
			if err == nil || !errors.Is(err, ErrFinalJobStaleReceipt) {
				t.Fatalf("expected stale-receipt error, got %v", err)
			}
		})
	}
	legacy := &contract.RemoteFinalJobResult{JobID: "job-1", Status: "PREPARED"}
	if err := ValidateDurablePrepareReceipt(legacy, now); err != nil {
		t.Fatalf("legacy PREPARED receipt must remain resumable: %v", err)
	}
}
