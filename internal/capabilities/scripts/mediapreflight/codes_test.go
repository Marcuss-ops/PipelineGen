package mediapreflight

import (
	"strings"
	"testing"
)

func TestStableCodeInIsCaseInsensitiveAndShared(t *testing.T) {
	for _, code := range StableCodes {
		if got := StableCodeIn("wrapped: " + code); got != code {
			t.Errorf("StableCodeIn(%q) = %q, want %q", code, got, code)
		}
		if got := StableCodeIn("wrapped: " + strings.ToLower(code)); got != code {
			t.Errorf("lowercase variant of %q = %q", code, got)
		}
	}
	if got := StableCodeIn("provider timeout, retry may help"); got != "" {
		t.Fatalf("transient message must not get a deterministic code: %q", got)
	}
}
