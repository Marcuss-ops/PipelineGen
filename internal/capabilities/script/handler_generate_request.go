// Package script — handler_generate_request.go is the request-side
// helper file for HandlerGenerate.Generate (handler_generate_handler.go).
//
// godlike/06 SSOT split (July 2026): the monolithic handler wrote
// JSON-binding, validator-running, idempotency-validating,
// payload-marshalling, identity-fingerprinting, hash-digesting,
// SubmitRequest-assembling, and timeout-wrapping LOGIC INLINE inside
// `Generate`. After the split every step lives in one canonical place:
//
//   - bindGenerateEnvelope       — JSON-binds + runs the application
//     validator + writes the canonical
//     structured error envelope
//   - validateIdempotencyKey     — header read + printable-ASCII check
//   - buildGenerateCommand       — assembles the submission command
//     from the bound envelope + idempotency key
//
// PR-SUBMISSION-FACTORY (July 2026): buildRequestHash and
// buildGenerateSubmitRequest were moved to
// internal/capabilities/scripts/submission. The transport layer now
// only extracts the command; the application factory builds the
// SubmitRequest (scope, job type, policy, hash).
//
// All helpers are transport-side per AGENTS.md rule:
//
//   - bindGenerateEnvelope CALLS the application validator
//     (gencore.PayloadValidator) but does NOT own SQL/FFmpeg/Drive.
//   - validateIdempotencyKey + the canonical printable-ASCII rule live
//     in handler_generate_helpers.go (enqueueTimeout + isValid*).
//
// P0.A gate (handler_validation_contract_test.go): every validation
// failure path MUST (1) return HTTP 400, (2) emit the structured
// envelope {"ok":false,"error":{"code","message","stage","retryable"}},
// (3) NOT reach the submission service (submitCount == 0). All
// helpers preserve that contract byte-for-byte.
package script

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/script/contract"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/payloadcheck"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/submission"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/usecase/gencore"
)

// bindGenerateEnvelope JSON-binds the request body into a
// GenerationEnvelopeV2, then runs the application-side
// PayloadValidator. On either failure it writes the canonical
// structured error envelope and returns ok = false (the caller MUST
// early-return).
//
// Wire contract (godlike/07 fail-closed):
//   - malformed JSON / wrong top-level shape → HTTP 400 with
//     {"ok":false,"error":"invalid payload: <gin error>"}
//   - unknown fields (removed contract keys such as assemble_final) →
//     HTTP 400 with {"ok":false,"error":"invalid payload: json: unknown field ..."}
//     — the decoder runs with DisallowUnknownFields so removed contract
//     surface fails closed instead of being silently ignored.
//   - typed *PayloadValidationError → HTTP 400 with the typed
//     {code, message, stage, retryable, extra} envelope
//   - non-typed validator error       → HTTP 400 (via mapErrorToHTTP)
//     with {"ok":false,"error":{"code":"INVALID_PAYLOAD","message":..,"stage":"request.validation","retryable":false}}
//
// Validator runs BEFORE the submitter is invoked — P0.A invariant 3.
// maxGenerateEnvelopeBytes bounds the generate request body. A generation
// envelope is text + config; 8 MiB leaves ample room for long scripts while
// refusing an unbounded read.
const maxGenerateEnvelopeBytes = 8 << 20

func bindGenerateEnvelope(c *gin.Context, validator *gencore.PayloadValidator) (*scriptpkg.GenerationEnvelopeV2, bool) {
	var env scriptpkg.GenerationEnvelopeV2
	// Bound the inbound body: the envelope is untrusted input, and an
	// unbounded io.ReadAll lets a client allocate without limit.
	body, err := io.ReadAll(io.LimitReader(c.Request.Body, maxGenerateEnvelopeBytes+1))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"ok": false, "error": "invalid payload: " + err.Error()})
		return nil, false
	}
	if len(body) > maxGenerateEnvelopeBytes {
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"ok": false, "error": "payload exceeds 8 MiB limit"})
		return nil, false
	}
	// godlike/07 fail-closed: removed contract fields (e.g. assemble_final)
	// must be rejected at the request boundary, never silently ignored.
	// The kernel decoders are deliberately lenient (OutputSpec and the
	// audio intents carry custom UnmarshalJSON that swallow unknown keys),
	// so retired keys are detected against the RAW body, not the decoded
	// struct.
	if reason := removedFieldReason(body); reason != "" {
		c.JSON(http.StatusBadRequest, gin.H{"ok": false, "error": "invalid payload: " + reason})
		return nil, false
	}
	// The kernel owns the strict decode (unknown keys INCLUDING those inside
	// custom UnmarshalJSON blocks), so the API and cmd/payloadlint share one
	// gate. A key the handler rejects can never pass offline validation.
	decoded, err := scriptpkg.DecodeGenerationEnvelopeStrict(body)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"ok": false, "error": "invalid payload: " + friendlyGenerateJSONError(err)})
		return nil, false
	}
	env = *decoded

	// Version 3 is the only accepted wire. Its retired V2 spellings are rejected
	// with their JSON path; historical V2 payloads must first pass through the
	// offline `velox payload upgrade-v3` converter. The rule lives in the kernel
	// so payloadlint and velox preflight reach the same verdict.
	if reason := scriptpkg.RetiredContractFieldReason(body, env.Version); reason != "" {
		c.JSON(http.StatusBadRequest, gin.H{"ok": false, "error": "invalid payload: " + reason})
		return nil, false
	}

	if err := validator.ValidateEnvelope(&env); err != nil {
		var pve *scriptpkg.PayloadValidationError
		if errors.As(err, &pve) {
			c.JSON(http.StatusBadRequest, gin.H{
				"ok": false,
				"error": gin.H{
					"code":      pve.Code,
					"message":   pve.Message,
					"stage":     pve.Stage,
					"retryable": pve.Retryable,
					"extra":     pve.Extra,
				},
			})
			return nil, false
		}
		status := mapErrorToHTTP(err)
		c.JSON(status, gin.H{
			"ok": false,
			"error": gin.H{
				"code":      contract.CodeInvalidPayload,
				"message":   err.Error(),
				"stage":     "request.validation",
				"retryable": false,
			},
		})
		return nil, false
	}

	return &env, true
}

// friendlyGenerateJSONError keeps the strict decoder while turning the most
// common render-shape mistake into an actionable contract error. Render is
// owned by OutputSpec, so the valid wire path is items[].output.render.
func friendlyGenerateJSONError(err error) string {
	if err == nil {
		return ""
	}
	message := err.Error()
	if strings.Contains(message, `unknown field "render"`) {
		return message + `; use items[].output.render`
	}
	// drive_subfolder_name is an output.render key. Callers put it directly on
	// output (62 of the recorded job payloads did), which is now a 400, so name
	// the canonical path instead of leaving them to diff the schema doc.
	if strings.Contains(message, `unknown field "drive_subfolder_name"`) {
		return message + `; use items[].output.render.drive_subfolder_name`
	}
	return message
}

// removedGenerateFields maps retired script.generate contract keys to the
// reason they were removed. Any payload still carrying one fails closed at
// the request boundary instead of being silently ignored.
var removedGenerateFields = map[string]string{
	"assemble_final": "removed from the script.generate contract: localized clip rendering is the only render mode",
}

// removedFieldReason scans the raw request JSON token-by-token and returns a
// descriptive reason when the payload carries a retired contract key. It never
// allocates a full map[string]any tree (SG-10); malformed JSON is left to the
// strict decoder to report.
func removedFieldReason(body []byte) string {
	dec := json.NewDecoder(bytes.NewReader(body))
	reason, err := scanRemovedFieldValue(dec)
	if err != nil {
		return ""
	}
	return reason
}

func scanRemovedFieldValue(dec *json.Decoder) (string, error) {
	token, err := dec.Token()
	if err != nil {
		return "", err
	}
	delim, ok := token.(json.Delim)
	if !ok {
		return "", nil
	}
	switch delim {
	case '{':
		for dec.More() {
			keyToken, err := dec.Token()
			if err != nil {
				return "", err
			}
			key, _ := keyToken.(string)
			if reason, removed := removedGenerateFields[key]; removed {
				return fmt.Sprintf("%q: %s", key, reason), nil
			}
			if reason, err := scanRemovedFieldValue(dec); err != nil {
				return "", err
			} else if reason != "" {
				return reason, nil
			}
		}
		_, err = dec.Token()
		return "", err
	case '[':
		for dec.More() {
			if reason, err := scanRemovedFieldValue(dec); err != nil {
				return "", err
			} else if reason != "" {
				return reason, nil
			}
		}
		_, err = dec.Token()
		return "", err
	}
	return "", nil
}

func bindGeneratePreflightError(c *gin.Context, err error) {
	var pve *scriptpkg.PayloadValidationError
	if errors.As(err, &pve) {
		c.JSON(http.StatusBadRequest, gin.H{"ok": false, "error": gin.H{
			"code": pve.Code, "message": pve.Message, "stage": pve.Stage,
			"retryable": pve.Retryable, "extra": pve.Extra,
		}})
		return
	}
	c.JSON(http.StatusBadRequest, gin.H{"ok": false, "error": gin.H{
		"code": contract.CodeInvalidPayload, "message": err.Error(),
		"stage": "request.validation", "retryable": false,
	}})
}

// validateIdempotencyKey reads the Idempotency-Key header, normalises
// whitespace, and applies the printable-ASCII + max-255 rule
// (delegated to handler_generate_helpers.go::isValidIdempotencyKey).
//
// godlike/07 fail-closed invariant: a missing or invalid key returns
// HTTP 400 with structured "error" + "code" (the legacy flat-string
// fallback was removed in handler_validation_contract_test.go's
// wire-contract pin). The validator matches the canonical
// middleware-level Idempotency middleware so a key accepted at the
// middleware boundary cannot be rejected here.
func validateIdempotencyKey(c *gin.Context) (string, bool) {
	idempotencyKey := strings.TrimSpace(c.GetHeader("Idempotency-Key"))
	if idempotencyKey == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"ok":    false,
			"error": "Idempotency-Key header is required",
			"code":  contract.CodeIdempotencyRequired,
		})
		return "", false
	}
	if !isValidIdempotencyKey(idempotencyKey) {
		c.JSON(http.StatusBadRequest, gin.H{
			"ok":    false,
			"error": "Idempotency-Key must be printable ASCII and at most 255 characters",
			"code":  contract.CodeInvalidIdempotencyKey,
		})
		return "", false
	}
	return idempotencyKey, true
}

// bindGenerateEnvelopeForSubmit is the submit-path counterpart of the
// preflight semantic gate. The preflight collects payloadcheck findings in its
// 422 report; /generate used to accept the same envelope because it only ran
// the structural validator. Applying the same findings here closes that seam
// before any LLM/TTS/render spend.
//
// It is deliberately separate from bindGenerateEnvelope: preflight must build
// its full report (including the per-clip asset checks) instead of failing at
// the binding boundary.
func bindGenerateEnvelopeForSubmit(c *gin.Context, validator *gencore.PayloadValidator) (*scriptpkg.GenerationEnvelopeV2, bool) {
	env, ok := bindGenerateEnvelope(c, validator)
	if !ok {
		return nil, false
	}
	findings := payloadcheck.SubmissionErrors(env)
	if len(findings) == 0 {
		return env, true
	}
	c.JSON(http.StatusUnprocessableEntity, gin.H{
		"ok": false,
		"error": gin.H{
			"code":      contract.CodeSemanticValidationFailed,
			"message":   strings.Join(findings, "; "),
			"stage":     "request.validation",
			"retryable": false,
			"extra":     gin.H{"errors": findings},
		},
	})
	return nil, false
}

// buildGenerateCommand binds the envelope, runs the validator, and
// validates the idempotency header. It returns a submission command
// and an success flag. On failure it writes the canonical HTTP error
// response and the caller must early-return.
//
// PR-SUBMISSION-FACTORY (July 2026): the SubmitRequest assembly was
// moved to internal/capabilities/scripts/submission. The transport
// layer now only extracts the command and delegates assembly to the
// application layer.
func buildGenerateCommand(
	c *gin.Context,
	validator *gencore.PayloadValidator,
) (submission.GenerateCommand, bool) {
	// Step 1: validate the idempotency header before parsing the body. The
	// guard order is fixed: infrastructure -> header -> schema -> gates (SG-11).
	idempotencyKey, ok := validateIdempotencyKey(c)
	if !ok {
		return submission.GenerateCommand{}, false
	}

	// Step 2: bind envelope + run validator + apply the submission semantic
	// gate (writes its own errors).
	env, ok := bindGenerateEnvelopeForSubmit(c, validator)
	if !ok {
		return submission.GenerateCommand{}, false
	}

	return submission.GenerateCommand{
		Envelope:       env,
		IdempotencyKey: idempotencyKey,
	}, true
}
