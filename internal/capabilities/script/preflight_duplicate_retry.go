package script

import (
	"context"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/observability"
)

// DuplicateRetryWindow bounds how far back the submit guard looks. A day is
// long enough to catch a same-day retry wave and short enough that an operator
// can deliberately revisit an episode tomorrow without changing a byte.
const DuplicateRetryWindow = 24 * time.Hour

// DuplicateRetryMaxAttempts is the budget for ONE canonical payload identity
// per project. The third submission with the same bytes is refused until the
// operator changes the payload or waits out the window.
const DuplicateRetryMaxAttempts = 2

// RecentFailedSubmit is the capability-owned projection of a terminal attempt
// that produced no deliverable. The repository adapter maps its own row onto
// this DTO so the HTTP layer never imports SQLite.
type RecentFailedSubmit struct {
	JobID         string
	CorrelationID string
	PayloadSHA256 string
	CreatedAt     time.Time
}

// RecentFailedSubmitReader answers how many terminal failed/cancelled runs a
// project already spent on one canonical payload. A nil reader leaves the
// check explicitly unverified; it never silently approves a third attempt.
type RecentFailedSubmitReader interface {
	RecentFailedSubmits(ctx context.Context, project string, since time.Time, limit int) ([]RecentFailedSubmit, error)
}

// DuplicatePayloadHit is one active or successful job matching the submitted
// canonical payload hash.
type DuplicatePayloadHit struct {
	JobID         string
	Status        string
	PayloadSHA256 string
	CreatedAt     time.Time
}

// DuplicatePayloadReader is the optional probe that detects a duplicate payload
// already queued/running/succeeded. Kept separate from RecentFailedSubmitReader
// so existing adapters keep compiling.
type DuplicatePayloadReader interface {
	RecentPayloadSubmits(ctx context.Context, project string, since time.Time, limit int) ([]DuplicatePayloadHit, error)
}

// duplicateRetryProblems returns one actionable problem per project that
// exhausted its budget. A reader error is returned as a problem: a submit that
// cannot prove the budget is available must fail closed at this boundary,
// not queue a third longform run.
func (h *HandlerGenerate) duplicateRetryProblems(ctx context.Context, env *scriptpkg.GenerationEnvelopeV2) []string {
	if h == nil || env == nil || h.preflightRecentFailures == nil {
		return nil
	}
	sha := scriptpkg.CanonicalPayloadSHA256(env)
	if sha == "" {
		return nil
	}
	projects := make(map[string]struct{})
	for index := range env.Items {
		if project := strings.TrimSpace(env.Items[index].Project); project != "" {
			projects[project] = struct{}{}
		}
	}
	names := make([]string, 0, len(projects))
	for project := range projects {
		names = append(names, project)
	}
	sort.Strings(names)

	var problems []string
	since := time.Now().UTC().Add(-DuplicateRetryWindow)
	for _, project := range names {
		attempts, err := h.preflightRecentFailures.RecentFailedSubmits(ctx, project, since, 16)
		if err != nil {
			problems = append(problems, fmt.Sprintf(
				"DUPLICATE_RETRY_UNVERIFIED: %s: non è possibile leggere i tentativi falliti recenti: %v", project, err))
			continue
		}
		count := 0
		for _, attempt := range attempts {
			if strings.EqualFold(strings.TrimSpace(attempt.PayloadSHA256), sha) {
				count++
			}
		}
		if count >= DuplicateRetryMaxAttempts {
			problems = append(problems, fmt.Sprintf(
				"DUPLICATE_RETRY_LIMIT: %s ha già %d tentativi terminali falliti con lo stesso payload_sha256=%s nelle ultime %s; correggi il payload o attendi prima di rilanciare",
				project, count, sha[:16], DuplicateRetryWindow))
		}
	}
	return problems
}

// collectDuplicateRetryGuard is the preflight half of the guard.
func (h *HandlerGenerate) collectDuplicateRetryGuard(ctx context.Context, env *scriptpkg.GenerationEnvelopeV2, report *preflightReport) {
	if h == nil || report == nil {
		return
	}
	if h.preflightRecentFailures == nil {
		report.DuplicateRetry = "unverified"
		return
	}
	report.DuplicateRetry = "verified"
	problems := h.duplicateRetryProblems(ctx, env)
	for _, problem := range problems {
		if strings.HasPrefix(problem, "DUPLICATE_RETRY_LIMIT:") {
			observability.ScriptSubmitBlockedDuplicateTotal.Inc()
		}
	}
	report.Errors = append(report.Errors, problems...)
	report.Errors = append(report.Errors, h.activeDuplicatePayloadProblems(ctx, env)...)
}

// activeDuplicatePayloadProblems blocks a submit whose canonical payload is
// already active or recently succeeded for the same project (LF-09).
func (h *HandlerGenerate) activeDuplicatePayloadProblems(ctx context.Context, env *scriptpkg.GenerationEnvelopeV2) []string {
	reader, ok := h.preflightRecentFailures.(DuplicatePayloadReader)
	if !ok || env == nil {
		return nil
	}
	sha := scriptpkg.CanonicalPayloadSHA256(env)
	if sha == "" {
		return nil
	}
	projects := make(map[string]struct{})
	for index := range env.Items {
		if project := strings.TrimSpace(env.Items[index].Project); project != "" {
			projects[project] = struct{}{}
		}
	}
	names := make([]string, 0, len(projects))
	for project := range projects {
		names = append(names, project)
	}
	sort.Strings(names)
	var problems []string
	since := time.Now().UTC().Add(-DuplicateRetryWindow)
	for _, project := range names {
		hits, err := reader.RecentPayloadSubmits(ctx, project, since, 8)
		if err != nil {
			problems = append(problems, fmt.Sprintf("DUPLICATE_PAYLOAD_UNVERIFIED: %s: %v", project, err))
			continue
		}
		for _, hit := range hits {
			if !strings.EqualFold(strings.TrimSpace(hit.PayloadSHA256), sha) {
				continue
			}
			status := strings.ToUpper(strings.TrimSpace(hit.Status))
			switch status {
			case "QUEUED", "RUNNING", "SCHEDULED", "LEASED", "FINALIZING":
				problems = append(problems, fmt.Sprintf("DUPLICATE_PAYLOAD_ACTIVE: %s ha già il job %s in stato %s con payload_sha256=%s", project, hit.JobID, status, sha[:16]))
			case "SUCCEEDED":
				problems = append(problems, fmt.Sprintf("DUPLICATE_PAYLOAD_SUCCEEDED: %s ha già il job %s SUCCEEDED con payload_sha256=%s", project, hit.JobID, sha[:16]))
			}
			return problems
		}
	}
	return problems
}

// writeDuplicateRetrySubmissionError is the canonical 422 for a third submit
// of unchanged bytes. It is deliberately a distinct code from the stock gate
// so an operator can tell "fix the payload" from "fix the source registry".
func writeDuplicateRetrySubmissionError(c *gin.Context, problems []string) {
	code := "DUPLICATE_RETRY_LIMIT"
	if len(problems) > 0 {
		switch {
		case strings.HasPrefix(problems[0], "DUPLICATE_PAYLOAD_ACTIVE:"):
			code = "DUPLICATE_PAYLOAD_ACTIVE"
		case strings.HasPrefix(problems[0], "DUPLICATE_PAYLOAD_SUCCEEDED:"):
			code = "DUPLICATE_PAYLOAD_SUCCEEDED"
		case strings.HasPrefix(problems[0], "DUPLICATE_PAYLOAD_UNVERIFIED:"):
			code = "DUPLICATE_PAYLOAD_UNVERIFIED"
		}
	}
	if c != nil {
		for _, problem := range problems {
			if strings.HasPrefix(problem, "DUPLICATE_RETRY_LIMIT:") ||
				strings.HasPrefix(problem, "DUPLICATE_PAYLOAD_ACTIVE:") ||
				strings.HasPrefix(problem, "DUPLICATE_PAYLOAD_SUCCEEDED:") {
				observability.ScriptSubmitBlockedDuplicateTotal.Inc()
			}
		}
	}
	c.JSON(http.StatusUnprocessableEntity, gin.H{
		"ok": false,
		"error": gin.H{
			"code":      code,
			"message":   strings.Join(problems, "; "),
			"stage":     "request.validation",
			"retryable": false,
			"extra":     gin.H{"errors": problems},
		},
	})
}
