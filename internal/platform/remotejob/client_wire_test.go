package remotejob

import (
	"encoding/json"
	"testing"
)

// A Master may wrap status in job/result while keeping the PREPARE receipt at
// the envelope top level. The receipt must survive unwrap and reach Result.
func TestUnwrapPreservesPrepareReceipt(t *testing.T) {
	inner, err := json.Marshal(map[string]any{"status": "PREPARED"})
	if err != nil {
		t.Fatal(err)
	}
	outer := jobEnvelope{
		Job:            inner,
		PrepareID:      "lease-outer",
		PreparedAt:     "2026-12-29T09:00:00Z",
		ExpiresAt:      "2026-12-29T09:45:00Z",
		EnvelopeSHA256: "sha-outer",
	}
	state := unwrap(outer)
	if state.PrepareID != "lease-outer" || state.ExpiresAt == "" || state.EnvelopeSHA256 != "sha-outer" {
		t.Fatalf("unwrap lost the receipt: %+v", state)
	}
	result := resultFrom("job-outer", state)
	if result.PrepareID != "lease-outer" || result.EnvelopeSHA256 != "sha-outer" || result.ExpiresAt.IsZero() {
		t.Fatalf("resultFrom lost the receipt: %+v", result)
	}
}
