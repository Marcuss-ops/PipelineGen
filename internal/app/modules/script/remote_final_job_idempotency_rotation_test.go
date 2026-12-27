package script

import (
	"strings"
	"testing"
)

func TestRotateTerminalPrepareKeysMintsFreshIdentity(t *testing.T) {
	pre := map[string]any{"idempotency_key": "creator-77-request-abc-attempt-1-ca55c9c3ace2"}
	finalize := map[string]any{"idempotency_key": "creator-77-request-abc-attempt-1-ca55c9c3ace2-finalize"}

	if !rotateTerminalPrepareKeys(pre, finalize) {
		t.Fatal("rotation refused a valid idempotency key")
	}
	gotPre, _ := pre["idempotency_key"].(string)
	gotFinalize, _ := finalize["idempotency_key"].(string)
	if gotPre == "creator-77-request-abc-attempt-1-ca55c9c3ace2" {
		t.Fatalf("PREPARE key did not rotate: %q", gotPre)
	}
	if !strings.HasPrefix(gotPre, "creator-77-request-abc-attempt-1-ca55c9c3ace2-r") {
		t.Fatalf("PREPARE key = %q, want the original key plus a retry nonce", gotPre)
	}
	if gotFinalize != gotPre+"-finalize" {
		t.Fatalf("FINALIZE key = %q, want %q", gotFinalize, gotPre+"-finalize")
	}
}

func TestRotateTerminalPrepareKeysRefusesMissingKey(t *testing.T) {
	if rotateTerminalPrepareKeys(map[string]any{}, nil) {
		t.Fatal("rotation must refuse payloads without an idempotency key")
	}
}
