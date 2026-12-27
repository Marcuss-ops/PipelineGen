package script

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/script/contract"
)

// gateErrorsFromMessages converts legacy collector strings into typed gate
// errors without changing the preflight JSON "errors" array.
func gateErrorsFromMessages(messages []string) []contract.GateError {
	if len(messages) == 0 {
		return nil
	}
	out := make([]contract.GateError, 0, len(messages))
	for _, message := range messages {
		out = append(out, contract.GateError{
			Code:    contract.GateCodeForMessage(message),
			Stage:   "request.validation",
			Message: message,
		})
	}
	return out
}

// writeGateErrors returns the canonical 422 for one or more failed gates.
// The first error's code is surfaced as the primary code; when several gates
// fail the response carries MULTIPLE_GATE_FAILURES with the full detail list.
func writeGateErrors(c *gin.Context, errs []contract.GateError) {
	if c == nil || len(errs) == 0 {
		return
	}
	code := errs[0].Code
	if code == "" {
		code = contract.GateCodeForMessage(errs[0].Message)
	}
	messages := make([]string, 0, len(errs))
	for _, err := range errs {
		messages = append(messages, err.Message)
	}
	if len(errs) > 1 {
		code = contract.CodeMultipleGateFailures
	}
	c.JSON(contract.Status(code), gin.H{
		"ok": false,
		"error": gin.H{
			"code":      code,
			"message":   joinGateMessages(messages),
			"stage":     "request.validation",
			"retryable": false,
			"extra":     gin.H{"errors": messages, "gate_errors": errs},
		},
	})
}

func joinGateMessages(messages []string) string {
	out := ""
	for i, message := range messages {
		if i > 0 {
			out += "; "
		}
		out += message
	}
	return out
}

// writeGateError is a convenience wrapper for a single gate failure.
func writeGateError(c *gin.Context, err contract.GateError) {
	writeGateErrors(c, []contract.GateError{err})
}

var _ = http.StatusUnprocessableEntity

// GateError is the canonical typed gate error (alias for callers).
type GateError = contract.GateError
