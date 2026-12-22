package remotejob

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// ErrRemotePending is the sentinel for a Master job that EXISTS and is still
// running. It is a sentinel rather than a message so a caller can hand the wait
// to another owner (a later attempt, another worker, a deferral) without
// matching on status strings, and it always travels with the Result that
// carries the job id — the handle a caller must keep in order to come back.
var ErrRemotePending = errors.New("remote job is not terminal yet")

// ErrRemoteTransient identifies a temporary Master transport response (5xx).
// Polling such an error must not be mistaken for a terminal render failure:
// the Master job may still be running and can be resumed by its durable id.
var ErrRemoteTransient = errors.New("remote Master is temporarily unavailable")

// ErrRemoteStaleJob reports a Master job identity that must never take another
// FINALIZE: its preparation was canceled, it already ended terminal, or its
// lease is held elsewhere (`job_already_leased`). The identity lives on the
// Master, so clearing a local receipt does not make it reusable — the caller
// must archive the id it names (see StaleJobError) and prepare a fresh one.
var ErrRemoteStaleJob = errors.New("remote job identity is stale and cannot be finalized")

// StaleJobError is ErrRemoteStaleJob carrying the exact job identity that must
// never be finalized again plus the transport cause, so the caller can archive
// the handle and still see why the Master refused it.
type StaleJobError struct {
	JobID  string
	Status string
	Cause  error
}

func (e *StaleJobError) Error() string {
	if e.Cause != nil {
		return fmt.Sprintf("remote job %s is stale (status=%s): %v: %v", e.JobID, e.Status, ErrRemoteStaleJob, e.Cause)
	}
	return fmt.Sprintf("remote job %s is stale (status=%s): %v", e.JobID, e.Status, ErrRemoteStaleJob)
}

// Unwrap exposes both the sentinel and the transport cause.
func (e *StaleJobError) Unwrap() []error {
	if e.Cause == nil {
		return []error{ErrRemoteStaleJob}
	}
	return []error{ErrRemoteStaleJob, e.Cause}
}

// ErrRemoteInvalidPlan reports a Master rejection of the PLAN the producer
// submitted. It is deliberately NOT ErrRemoteStaleJob: rotating the remote
// identity cannot fix a deterministic defect in the plan, so the caller must
// fail the run and regenerate the plan instead of presenting the failure as a
// stale receipt (which would rotate the attempt and resubmit the same plan).
var ErrRemoteInvalidPlan = errors.New("remote job rejected the submitted plan")

// ErrRemoteCapabilityUnavailable reports a deterministic 422 from the Master:
// the submitted plan is valid, but this remote service version does not expose
// a runtime capability the plan requires. Replaying the same payload cannot
// repair a missing capability; the caller must surface a configuration gap.
var ErrRemoteCapabilityUnavailable = errors.New("remote job capability is unavailable")

// ErrRemoteCapabilityProbeUnavailable reports that the capability inventory
// could not be read because the Master was unreachable (timeout, DNS, TLS,
// HTTP 5xx). This is a TRANSIENT transport fault, not a missing capability:
// the same request can succeed on the next attempt.
var ErrRemoteCapabilityProbeUnavailable = errors.New("remote capability probe unavailable")

// CapabilityProbeUnavailableError wraps a transient capability-probe failure.
// IsRetryable() is true so the retry classifier keeps the job alive, and the
// stable Code() lets the failure taxonomy report a transient probe outage
// instead of REMOTE_CAPABILITY_MISSING (configuration, non-retryable).
type CapabilityProbeUnavailableError struct {
	Cause error
}

func (e *CapabilityProbeUnavailableError) Error() string {
	if e == nil || e.Cause == nil {
		return ErrRemoteCapabilityProbeUnavailable.Error()
	}
	return fmt.Sprintf("%s: %v", ErrRemoteCapabilityProbeUnavailable, e.Cause)
}

func (e *CapabilityProbeUnavailableError) Unwrap() []error {
	if e == nil || e.Cause == nil {
		return []error{ErrRemoteCapabilityProbeUnavailable}
	}
	return []error{ErrRemoteCapabilityProbeUnavailable, e.Cause}
}

func (e *CapabilityProbeUnavailableError) IsRetryable() bool { return true }

func (e *CapabilityProbeUnavailableError) Code() string {
	return "REMOTE_CAPABILITY_PROBE_UNAVAILABLE"
}

// CapabilityUnavailableError carries the Master's structured capability code
// and message. It is not retryable: a changed service version, not another
// attempt, is the only fix.
type CapabilityUnavailableError struct {
	StatusCode int
	Code       string
	Message    string
}

func (e *CapabilityUnavailableError) Error() string {
	if e == nil {
		return ErrRemoteCapabilityUnavailable.Error()
	}
	detail := strings.TrimSpace(e.Message)
	if detail == "" {
		detail = "no detail"
	}
	return fmt.Sprintf("remote job capability unavailable (HTTP %d, %s): %s", e.StatusCode, e.Code, detail)
}

func (e *CapabilityUnavailableError) Unwrap() error { return ErrRemoteCapabilityUnavailable }

// IsRetryable makes the canonical retry classifier keep the run terminal.
func (e *CapabilityUnavailableError) IsRetryable() bool { return false }

// ErrRemoteJobGone classifies a poll/status answer of 404: the polled identity
// no longer exists on the Master (drained, reaped or never durable). It is
// deterministic for that identity — retrying the same id can only reproduce
// the 404 — and distinct from a stale lease, where the job still exists and a
// reconciliation may recover it (VeloxEditiingg #47, step 4).
var ErrRemoteJobGone = errors.New("remote job is gone (404)")

// JobGoneError carries the missing identity to the consumer. Retry classifiers
// must treat it as terminal for the polled id, never as a transient fault.
type JobGoneError struct {
	JobID string
	Cause error
}

func (e *JobGoneError) Error() string {
	return fmt.Sprintf("remote job %s: %v", e.JobID, ErrRemoteJobGone)
}

func (e *JobGoneError) Unwrap() []error {
	if e.Cause == nil {
		return []error{ErrRemoteJobGone}
	}
	return []error{ErrRemoteJobGone, e.Cause}
}

// ErrRemoteJobCancelled is the sentinel behind a terminal Master
// cancellation. It is neither a transport fault nor a stale identity: the job
// exists, has ended, and a replay of the same FINALIZE can never revive it.
var ErrRemoteJobCancelled = errors.New("remote job cancelled")

// CanceledJobError is the structured terminal cancellation outcome. The Master
// may expose the reason/source/actor/at fields; older Masters only put them in
// the free-text error, so Reason falls back to that text rather than inventing
// a cause. OwnerMachine reports whether the reason names an owner, which is
// what decides that no automatic preparation may follow.
type CanceledJobError struct {
	JobID        string
	Status       string
	Reason       string
	Source       string
	Actor        string
	CancelledAt  string
	OwnerMachine bool
}

func (e *CanceledJobError) Error() string {
	if e == nil {
		return ErrRemoteJobCancelled.Error()
	}
	reason := strings.TrimSpace(e.Reason)
	if reason == "" {
		reason = "no reason reported"
	}
	return fmt.Sprintf("remote job %s ended %s: %s", e.JobID, e.Status, reason)
}

func (e *CanceledJobError) Unwrap() error { return ErrRemoteJobCancelled }

// StableFailureCode makes the Producer's durable error code independent of
// the Master's prose and of the wrapping layers above this adapter.
func (e *CanceledJobError) StableFailureCode() string { return "REMOTE_JOB_CANCELLED" }

func remoteFirstNonEmpty(values ...string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

// InvalidPlanError carries the Master code that proved the rejection.
type InvalidPlanError struct {
	JobID  string
	Status string
	Code   string
	Cause  error
}

func (e *InvalidPlanError) Error() string {
	return fmt.Sprintf("remote job %s plan rejected (%s): %v: %v", e.JobID, e.Code, ErrRemoteInvalidPlan, e.Cause)
}

// Unwrap exposes the sentinel and the transport cause, never the stale sentinel.
func (e *InvalidPlanError) Unwrap() []error {
	if e.Cause == nil {
		return []error{ErrRemoteInvalidPlan}
	}
	return []error{ErrRemoteInvalidPlan, e.Cause}
}

// terminalJobStatus reports a Master status that can no longer be finalized.
func terminalJobStatus(status string) bool {
	switch strings.ToUpper(strings.TrimSpace(status)) {
	case "FAILED", "CANCELED", "CANCELLED", "REJECTED":
		return true
	default:
		return false
	}
}

// ErrInvalidCompiledRenderPlan is the producer-owned classification for a
// Master/prepare rejection that is NOT a quota problem: the compiled plan asked
// for more source than the asset certifies. The Master historically returned
// `m2m_quota_failure` for it; the Producer must still name the real cause so an
// operator sees a plan bug, not a billing/quota incident.
var ErrInvalidCompiledRenderPlan = errors.New("invalid compiled render plan")

// PlanValidationError carries the Master's segment coordinates. It is terminal:
// retrying the same plan can only reproduce the same rejection, so it must not
// be wrapped as transient infrastructure noise.
type PlanValidationError struct {
	StatusCode int
	Code       string
	Message    string
	Segments   []string
}

func (e *PlanValidationError) Error() string {
	if e == nil {
		return ErrInvalidCompiledRenderPlan.Error()
	}
	detail := strings.TrimSpace(e.Message)
	if len(e.Segments) > 0 {
		detail += " (segments: " + strings.Join(e.Segments, ", ") + ")"
	}
	if detail == "" {
		detail = "no detail"
	}
	return fmt.Sprintf("invalid compiled render plan (HTTP %d, %s): %s", e.StatusCode, e.Code, detail)
}

func (e *PlanValidationError) Unwrap() error { return ErrInvalidCompiledRenderPlan }

// IsRetryable makes the canonical typed retry classifier return false. A plan
// defect is deterministic; only a changed plan (or a new attempt key) may help.
func (e *PlanValidationError) IsRetryable() bool { return false }

var (
	planSegmentIndexPattern = regexp.MustCompile(`segments\[(\d+)\]`)
	planSegmentNamePattern  = regexp.MustCompile(`segment\s+"([^"]+)"`)
)

// parsePlanValidationError turns the Master's misleading quota envelope into
// the real, typed cause. It deliberately requires BOTH the quota/invalid-plan
// code and a compiled-plan/source-range token: a genuine quota failure must
// keep its own identity and must never be re-labelled as a plan bug.
func parsePlanValidationError(status int, body string) *PlanValidationError {
	var envelope struct {
		Error   string `json:"error"`
		Message string `json:"message"`
	}
	_ = json.Unmarshal([]byte(body), &envelope)
	code := strings.ToLower(strings.TrimSpace(envelope.Error))
	message := strings.TrimSpace(envelope.Message)
	if message == "" {
		message = strings.TrimSpace(body)
	}
	if code != "m2m_quota_failure" && code != "invalid_compiled_render_plan" {
		return nil
	}
	if !strings.Contains(message, "CompiledRenderPlan") && !strings.Contains(message, "source_range_out_of_bounds") {
		return nil
	}
	seen := make(map[string]struct{})
	segments := make([]string, 0)
	for _, match := range planSegmentIndexPattern.FindAllStringSubmatch(message, -1) {
		key := "segments[" + match[1] + "]"
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		segments = append(segments, key)
	}
	for _, match := range planSegmentNamePattern.FindAllStringSubmatch(message, -1) {
		key := `segment "` + match[1] + `"`
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		segments = append(segments, key)
	}
	sort.Strings(segments)
	return &PlanValidationError{StatusCode: status, Code: code, Message: message, Segments: segments}
}

// parseCapabilityUnavailableError recognizes the Master's deterministic 422
// capability contract. It requires HTTP 422 and either the canonical code or
// the capability phrase, so a generic 500 "unavailable" stays transient.
func parseCapabilityUnavailableError(status int, body string) *CapabilityUnavailableError {
	if status != 422 {
		return nil
	}
	var envelope struct {
		Error   string `json:"error"`
		Message string `json:"message"`
	}
	_ = json.Unmarshal([]byte(body), &envelope)
	code := strings.TrimSpace(envelope.Error)
	message := strings.TrimSpace(envelope.Message)
	if message == "" {
		message = strings.TrimSpace(body)
	}
	lowerMessage := strings.ToLower(message)
	if !strings.EqualFold(code, "invalid_runtime_assets") && !strings.Contains(lowerMessage, "capability is unavailable") {
		return nil
	}
	return &CapabilityUnavailableError{StatusCode: status, Code: code, Message: message}
}

// remoteTransientErrorHints mark a failure the Master may still recover from:
// polling must keep observing it as RUNNING instead of rotating the identity.
var remoteTransientErrorHints = []string{
	"timeout", "timed out", "deadline", "rate_limit", "rate limit", "throttl",
	"temporar", "unavailable", "connection reset", "connection refused",
	"econnreset", "econnrefused", "try again", "retry", "busy", "429", "502", "503", "504",
}

// remotePermanentPreparationErrorCodes is the EXPLICIT allowlist of structured
// codes that name a deterministic preparation/plan defect. Only these end a
// wait. The list is an allowlist and not a denylist on purpose: a code this
// build has never seen is UNKNOWN, and an unknown failure may be recoverable,
// so classifying it as permanent would abandon a render the Master can still
// finish.
//
// Every entry names a defect in the submitted plan or in its preparation, not
// an infrastructure fault: replaying the same plan can only reproduce it.
var remotePermanentPreparationErrorCodes = map[string]struct{}{
	"window_extradata_identity_mismatch": {},
	"extradata_identity_mismatch":        {},
	"plan_validation_failed":             {},
	"invalid_compiled_plan":              {},
	"invalid_overlay_plan":               {},
	"unsupported_media_contract":         {},
	"media_contract_unsupported":         {},
	"asset_content_mismatch":             {},
	"schema_unsupported":                 {},
}

// remoteDiagnosticTokenPattern matches the Master's structured error tokens
// embedded in prose (`WINDOW_EXTRADATA_IDENTITY_MISMATCH`). Only a token of this
// shape can classify a failure; ordinary words cannot.
var remoteDiagnosticTokenPattern = regexp.MustCompile(`\b[A-Z][A-Z0-9]*(?:_[A-Z0-9]+){2,}\b`)

// remoteTransientPreparationError reports whether the reported error text
// carries a known recoverable hint. It is the shared filter used by every
// classification that would otherwise end a wait or rotate the identity: an
// error that names a timeout, a rate limit or a temporary outage must stay
// observable as RUNNING, never become terminal or stale.
func remoteTransientPreparationError(state jobEnvelope) bool {
	lower := strings.ToLower(strings.TrimSpace(state.Error))
	if lower == "" {
		return false
	}
	for _, hint := range remoteTransientErrorHints {
		if strings.Contains(lower, hint) {
			return true
		}
	}
	return false
}

// remotePreparationPosture reports a job that has NOT reached rendering, i.e.
// one whose failure is a preparation defect rather than a render fault. A job
// the Master already STARTED is never classified from this path: its error may
// be a recoverable worker fault, and killing the wait would strand a render that
// is still producing frames.
func remotePreparationPosture(state jobEnvelope) bool {
	if strings.TrimSpace(state.StartedAt) == "" {
		return true
	}
	if state.RuntimeAssetsPending {
		return true
	}
	if strings.EqualFold(strings.TrimSpace(state.DispatchStatus), "waiting_runtime_assets") {
		return true
	}
	return strings.EqualFold(strings.TrimSpace(state.FinalizationStatus), "WAITING_PREPARATION")
}

// remotePermanentPreparationFailure classifies a reported error on a job that
// cannot progress. It is deliberately strict in three ways:
//
//  1. no error text  -> not a failure at all (a healthy RUNNING job);
//  2. no structured code and no diagnostic token -> unknown, therefore
//     TRANSIENT: an unrecognised error must stay observable, never terminal;
//  3. the job must be in a preparation posture -> a started render is never
//     rotated by this rule.
//
// The returned token is what the operator sees in the classified cause.
func remotePermanentPreparationFailure(state jobEnvelope) (string, bool) {
	message := strings.TrimSpace(state.Error)
	if message == "" {
		return "", false
	}
	if !remotePreparationPosture(state) {
		return "", false
	}
	code := strings.TrimSpace(state.ErrorCode)
	if code != "" {
		if _, permanent := remotePermanentPreparationErrorCodes[strings.ToLower(code)]; permanent {
			return code, true
		}
		// Allowlist, not denylist: an unrecognised structured code stays
		// observable instead of ending the wait on a recoverable failure.
		return "", false
	}
	lower := strings.ToLower(message)
	for _, hint := range remoteTransientErrorHints {
		if strings.Contains(lower, hint) {
			return "", false
		}
	}
	token := remoteDiagnosticTokenPattern.FindString(message)
	if token == "" {
		return "", false
	}
	if _, permanent := remotePermanentPreparationErrorCodes[strings.ToLower(token)]; !permanent {
		return "", false
	}
	return token, true
}

// staleJobResponse reports whether a Master error names a stale job identity:
// a lease held elsewhere or a job already canceled. The tokens are matched as
// whole phrases so a message about a released resource never classifies as a
// lease conflict.
func staleJobResponse(message string) bool {
	msg := strings.ToLower(message)
	for _, token := range []string{
		"job_already_leased", "job_already_canceled", "job_already_cancelled",
		"already leased", "already canceled", "already cancelled",
		"lease conflict", "lease_conflict",
	} {
		if strings.Contains(msg, token) {
			return true
		}
	}
	return false
}
