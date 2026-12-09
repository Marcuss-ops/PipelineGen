package scriptgeneration

import (
	"strings"
	"testing"
)

func TestDurationShortfallAtRuntime(t *testing.T) {
	if err := durationShortfallAtRuntime(0, 300_000); err != nil {
		t.Fatalf("no declared minimum must never block: %v", err)
	}
	if err := durationShortfallAtRuntime(1_620_000, 0); err != nil {
		t.Fatalf("an unmeasured master must not be declared short: %v", err)
	}
	if err := durationShortfallAtRuntime(1_620_000, 1_620_000); err != nil {
		t.Fatalf("a master exactly at the minimum is valid: %v", err)
	}
	err := durationShortfallAtRuntime(1_620_000, 330_000)
	if err == nil {
		t.Fatal("a 5:30 master for a 27:00 request must be refused")
	}
	if !strings.Contains(err.Error(), DurationShortfallAtRuntimeCode) {
		t.Fatalf("error = %v, want code %s", err, DurationShortfallAtRuntimeCode)
	}
	if !strings.Contains(err.Error(), "1290.0s short") {
		t.Fatalf("error must name the measured shortfall, got: %v", err)
	}
}
