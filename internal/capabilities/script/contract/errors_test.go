package contract

import (
	"net/http"
	"testing"
)

func TestEveryContractCodeHasSpec(t *testing.T) {
	codes := []string{
		CodeStockValidation, CodeDurationBudget, CodeFinalJobCapability,
		CodeFinalJobHandoffNotWired, CodeDuplicateRetry,
		CodeDuplicatePayloadActive, CodeDuplicatePayloadSucceeded,
		CodeDuplicatePayloadUnverified, CodeDuplicateRetryUnverified,
		CodeIdempotencyConflict, CodeIdempotencyRequired,
		CodeInvalidIdempotencyKey, CodeInvalidPayload, CodeJobEnqueueTimeout,
		CodeRequestCanceled, CodeSemanticValidationFailed,
		CodeMultipleGateFailures, CodeSubmissionFailed,
	}
	for _, code := range codes {
		spec, ok := Spec(code)
		if !ok {
			t.Fatalf("code %q has no spec", code)
		}
		if spec.Status == 0 {
			t.Fatalf("code %q has zero status", code)
		}
		if Status(code) != spec.Status {
			t.Fatalf("Status(%q) = %d, want %d", code, Status(code), spec.Status)
		}
	}
}

func TestGateCodeForMessageMapsCollectors(t *testing.T) {
	cases := map[string]string{
		"DURATION_BUDGET_SHORTFALL: short":     CodeDurationBudget,
		"FINAL_JOB_CAPABILITY_UNAVAILABLE: no": CodeFinalJobCapability,
		"FINAL_JOB_HANDOFF_NOT_WIRED: not":     CodeFinalJobHandoffNotWired,
		"stock source: missing":                CodeStockValidation,
		"FOLDER_ONBOARDING_REQUIRED: empty":    CodeStockValidation,
	}
	for message, want := range cases {
		if got := GateCodeForMessage(message); got != want {
			t.Fatalf("GateCodeForMessage(%q) = %q, want %q", message, got, want)
		}
	}
	if Status(CodeJobEnqueueTimeout) != http.StatusGatewayTimeout {
		t.Fatalf("timeout status mismatch")
	}
	if Status(CodeIdempotencyConflict) != http.StatusConflict {
		t.Fatalf("conflict status mismatch")
	}
}
