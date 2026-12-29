// Package contract owns the stable error codes emitted by the script
// capability. Handlers, gates and tests must name these constants instead of
// rebuilding string literals, and every emitted code must have an HTTP spec.
package contract

import (
	"net/http"
	"strings"
)

// Code constants shared by the HTTP boundary, the preflight gate and the
// submission path.
const (
	CodeStockValidation            = "STOCK_VALIDATION_FAILED"
	CodeSourceRange                = "SOURCE_RANGE_INVALID"
	CodeDurationBudget             = "DURATION_BUDGET_FAILED"
	CodeFinalJobCapability         = "FINAL_JOB_CAPABILITY_FAILED"
	CodeFinalJobHandoffNotWired    = "FINAL_JOB_HANDOFF_NOT_WIRED"
	CodeDuplicateRetry             = "DUPLICATE_RETRY_LIMIT"
	CodeDuplicatePayloadActive     = "DUPLICATE_PAYLOAD_ACTIVE"
	CodeDuplicatePayloadSucceeded  = "DUPLICATE_PAYLOAD_SUCCEEDED"
	CodeDuplicatePayloadUnverified = "DUPLICATE_PAYLOAD_UNVERIFIED"
	CodeDuplicateRetryUnverified   = "DUPLICATE_RETRY_UNVERIFIED"
	CodeIdempotencyConflict        = "IDEMPOTENCY_KEY_CONFLICT"
	CodeIdempotencyRequired        = "IDEMPOTENCY_KEY_REQUIRED"
	CodeInvalidIdempotencyKey      = "INVALID_IDEMPOTENCY_KEY"
	CodeInvalidPayload             = "INVALID_PAYLOAD"
	CodeJobEnqueueTimeout          = "JOB_ENQUEUE_TIMEOUT"
	CodeRequestCanceled            = "REQUEST_CANCELED"
	CodeSemanticValidationFailed   = "SEMANTIC_VALIDATION_FAILED"
	CodeMultipleGateFailures       = "MULTIPLE_GATE_FAILURES"
	CodeSubmissionFailed           = "SCRIPT_GENERATION_SUBMISSION_FAILED"
)

// ErrorSpec is the wire contract of one error code.
type ErrorSpec struct {
	Code      string
	Status    int
	Retryable bool
}

// GateError is the typed error produced by a submission/preflight gate.
type GateError struct {
	Code    string   `json:"code"`
	Stage   string   `json:"stage"`
	Message string   `json:"message"`
	Details []string `json:"details,omitempty"`
}

func (e GateError) Error() string { return e.Message }

// gateCodePrefixes maps the message prefixes emitted by the collectors to
// their canonical contract code. Order matters: longer prefixes first.
var gateCodePrefixes = []struct {
	prefix string
	code   string
}{
	{"STOCK_SOURCE_RANGE_", CodeSourceRange},
	{"SOURCE_RANGE_", CodeSourceRange},
	{"DURATION_BUDGET_", CodeDurationBudget},
	{"FINAL_JOB_CAPABILITY_", CodeFinalJobCapability},
	{"FINAL_JOB_HANDOFF_", CodeFinalJobHandoffNotWired},
	{"DUPLICATE_RETRY_", CodeDuplicateRetry},
	{"DUPLICATE_PAYLOAD_ACTIVE", CodeDuplicatePayloadActive},
	{"DUPLICATE_PAYLOAD_SUCCEEDED", CodeDuplicatePayloadSucceeded},
	{"DUPLICATE_PAYLOAD_UNVERIFIED", CodeDuplicatePayloadUnverified},
	{"STOCK_", CodeStockValidation},
	{"FOLDER_ONBOARDING_REQUIRED", CodeStockValidation},
	{"stock", CodeStockValidation},
}

// GateCodeForMessage derives the canonical gate code from a collector message.
func GateCodeForMessage(message string) string {
	trimmed := strings.TrimSpace(message)
	for _, entry := range gateCodePrefixes {
		if strings.HasPrefix(trimmed, entry.prefix) || strings.Contains(trimmed, ": "+entry.prefix) {
			return entry.code
		}
	}
	return CodeStockValidation
}

var specs = map[string]ErrorSpec{
	CodeStockValidation:            {Code: CodeStockValidation, Status: http.StatusUnprocessableEntity},
	CodeSourceRange:                {Code: CodeSourceRange, Status: http.StatusUnprocessableEntity},
	CodeDurationBudget:             {Code: CodeDurationBudget, Status: http.StatusUnprocessableEntity},
	CodeFinalJobCapability:         {Code: CodeFinalJobCapability, Status: http.StatusUnprocessableEntity},
	CodeFinalJobHandoffNotWired:    {Code: CodeFinalJobHandoffNotWired, Status: http.StatusUnprocessableEntity},
	CodeDuplicateRetry:             {Code: CodeDuplicateRetry, Status: http.StatusUnprocessableEntity},
	CodeDuplicatePayloadActive:     {Code: CodeDuplicatePayloadActive, Status: http.StatusUnprocessableEntity},
	CodeDuplicatePayloadSucceeded:  {Code: CodeDuplicatePayloadSucceeded, Status: http.StatusUnprocessableEntity},
	CodeDuplicatePayloadUnverified: {Code: CodeDuplicatePayloadUnverified, Status: http.StatusUnprocessableEntity},
	CodeDuplicateRetryUnverified:   {Code: CodeDuplicateRetryUnverified, Status: http.StatusUnprocessableEntity},
	CodeIdempotencyConflict:        {Code: CodeIdempotencyConflict, Status: http.StatusConflict},
	CodeIdempotencyRequired:        {Code: CodeIdempotencyRequired, Status: http.StatusBadRequest},
	CodeInvalidIdempotencyKey:      {Code: CodeInvalidIdempotencyKey, Status: http.StatusBadRequest},
	CodeInvalidPayload:             {Code: CodeInvalidPayload, Status: http.StatusBadRequest},
	CodeJobEnqueueTimeout:          {Code: CodeJobEnqueueTimeout, Status: http.StatusGatewayTimeout, Retryable: true},
	CodeRequestCanceled:            {Code: CodeRequestCanceled, Status: 499},
	CodeSemanticValidationFailed:   {Code: CodeSemanticValidationFailed, Status: http.StatusUnprocessableEntity},
	CodeMultipleGateFailures:       {Code: CodeMultipleGateFailures, Status: http.StatusUnprocessableEntity},
	CodeSubmissionFailed:           {Code: CodeSubmissionFailed, Status: http.StatusInternalServerError},
}

// Status returns the HTTP status for a code. Unknown codes fall back to 422
// because every gate code is a client payload refusal.
func Status(code string) int {
	if spec, ok := specs[strings.TrimSpace(code)]; ok {
		return spec.Status
	}
	return http.StatusUnprocessableEntity
}

// Spec reports the spec of a code and whether it is registered.
func Spec(code string) (ErrorSpec, bool) {
	spec, ok := specs[strings.TrimSpace(code)]
	return spec, ok
}

// Specs returns a copy of the registered spec table for contract tests.
func Specs() map[string]ErrorSpec {
	out := make(map[string]ErrorSpec, len(specs))
	for key, value := range specs {
		out[key] = value
	}
	return out
}
