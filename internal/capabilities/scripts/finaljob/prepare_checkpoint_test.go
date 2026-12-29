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

func TestDurableReceiptUsesMasterExpiry(t *testing.T) {
	now := time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC)
	receipt := &contract.RemoteFinalJobResult{
		JobID:             "job-master",
		PreparedJobID:     "job-master",
		PreparedID:        "lease-master",
		PreparedAt:        now.Add(-12 * time.Minute).Format(time.RFC3339Nano),
		PreparedExpiresAt: now.Add(20 * time.Minute).Format(time.RFC3339Nano),
	}
	if err := ValidateDurablePrepareReceipt(receipt, now); err != nil {
		t.Fatalf("Master expiry must outrank the local 10m fallback: %v", err)
	}
	receipt.PreparedExpiresAt = now.Add(-time.Minute).Format(time.RFC3339Nano)
	if err := ValidateDurablePrepareReceipt(receipt, now); !errors.Is(err, ErrPrepareReceiptAged) {
		t.Fatalf("expired Master receipt err = %v, want ErrPrepareReceiptAged", err)
	}
}

func TestValidateDurablePrepareReceiptSeparatesMalformedAndAged(t *testing.T) {
	now := time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)
	malformed := &contract.RemoteFinalJobResult{JobID: "job 1", PreparedAt: now.Format(time.RFC3339Nano)}
	if err := ValidateDurablePrepareReceipt(malformed, now); !errors.Is(err, ErrPrepareReceiptMalformed) || errors.Is(err, ErrPrepareReceiptAged) {
		t.Fatalf("malformed receipt error = %v, want ErrPrepareReceiptMalformed only", err)
	}
	aged := &contract.RemoteFinalJobResult{JobID: "job-1", PreparedAt: now.Add(-11 * time.Minute).Format(time.RFC3339Nano)}
	if err := ValidateDurablePrepareReceipt(aged, now); !errors.Is(err, ErrPrepareReceiptAged) || errors.Is(err, ErrPrepareReceiptMalformed) {
		t.Fatalf("aged receipt error = %v, want ErrPrepareReceiptAged only", err)
	}
	// The reconciliation TTL boundary: 10m passes, 10m+1ns is aged.
	at := &contract.RemoteFinalJobResult{JobID: "job-1", PreparedAt: now.Add(-10 * time.Minute).Format(time.RFC3339Nano)}
	if err := ValidateDurablePrepareReceipt(at, now); err != nil {
		t.Fatalf("10m boundary rejected: %v", err)
	}
	over := &contract.RemoteFinalJobResult{JobID: "job-1", PreparedAt: now.Add(-10*time.Minute - time.Nanosecond).Format(time.RFC3339Nano)}
	if err := ValidateDurablePrepareReceipt(over, now); !errors.Is(err, ErrPrepareReceiptAged) {
		t.Fatalf("10m+1ns error = %v, want aged", err)
	}
}
