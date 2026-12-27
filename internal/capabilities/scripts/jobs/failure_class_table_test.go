package jobs

import (
	"strings"
	"testing"

	job "github.com/Marcuss-ops/PipelineGen/internal/kernel/job"
)

// TestFailureRuleNamesUnique pins the table invariant documented in
// failure_class_rules.go: every rule has a unique Name so logs and table
// tests can identify the fired rule.
func TestFailureRuleNamesUnique(t *testing.T) {
	seen := map[string]string{}
	for i, r := range failureRules {
		if r.Name == "" {
			t.Fatalf("failureRules[%d] has no Name", i)
		}
		if prev, dup := seen[r.Name]; dup {
			t.Fatalf("duplicate rule name %q (index %d and %s)", r.Name, i, prev)
		}
		seen[r.Name] = "index " + string(rune('0'+i%10))
	}
}

// TestFailureRulesTable is the table-driven gate on the decision table: each
// case names the rule that must fire, so a reordering that shadows a rule is
// caught here.
func TestFailureRulesTable(t *testing.T) {
	cases := []struct {
		name             string
		stage, code, msg string
		want             job.FailureClass
		wantRule         string
	}{
		{"probe host verdict by code", "", "OUTPUT_PROBE_TIMEOUT", "", job.FailureInfrastructure, "probe_host_verdict"},
		{"probe killed by anchor", "", "ANY", "ffprobe exec: signal: killed", job.FailureInfrastructure, "probe_host_verdict"},
		{"asset integrity conflict", "", "", "final_job asset integrity conflict: x", job.FailureDeterministic, "asset_integrity_conflict"},
		{"contract assertion", "", "", "does not match certified plan", job.FailureDeterministic, "contract_assertion_rejected"},
		{"subtitles unusable", "", "", "has no usable timed cues", job.FailureDeterministic, "source_subtitles_unusable"},
		{"duration shortfall", "", "", "duration_shortfall_at_runtime", job.FailureDeterministic, "duration_shortfall_at_runtime"},
		{"word budget code", "", "WORD_BUDGET_FAILED", "", job.FailureDeterministic, "word_budget_or_editorial_code"},
		{"editorial prefix", "", "EDITORIAL_BUDGET", "", job.FailureDeterministic, "word_budget_or_editorial_code"},
		{"visual source unverified code", "", "VISUAL_SOURCE_DURATION_UNVERIFIED", "", job.FailureDeterministic, "visual_source_duration_unverified"},
		{"visual source unverified anchor", "", "VOICEOVER_FAILED", "visual_source_duration_unverified: x", job.FailureDeterministic, "visual_source_duration_unverified"},
		{"frozen plan by anchor", "", "ENQUEUE_FAILED", "frozen plan changed: x", job.FailureDeterministic, "frozen_plan_changed"},
		{"frame grid mismatch", "", "SOURCE_FRAME_GRID_MISMATCH", "", job.FailureDeterministic, "source_frame_grid_mismatch"},
		{"remote cancelled", "", "", "cancelled by job owner", job.FailureRemoteCancelled, "remote_job_cancelled"},
		{"asset not registered", "", "ASSET_NOT_REGISTERED", "", job.FailureDeterministic, "asset_not_registered"},
		{"publishing remote not found", "", "PUBLISHING_DOCUMENTS_FAILED", "job_not_found", job.FailureRemoteNotFound, "publishing_documents_remote_not_found"},
		{"publishing capability drift", "", "PUBLISHING_DOCUMENTS_FAILED", "capability is unavailable", job.FailureConfiguration, "publishing_documents_capability_drift"},
		{"enqueue context cancelled", "", "ENQUEUE_FAILED", "context canceled", job.FailureDeadline, "enqueue_context_cancelled"},
		{"enqueue plan compile", "", "ENQUEUE_FAILED", "plan compilation failed", job.FailureDeterministic, "enqueue_plan_compilation"},
		{"text generation circuit breaker", "", "TEXT_GENERATION_FAILED", "circuit breaker", job.FailureProvider, "text_generation_circuit_breaker"},
		{"localized render repeated stall", "", "LOCALIZED_RENDER_REPEATED_STALL", "", job.FailureDeterministic, "localized_render_repeated_stall"},
		{"text generation no model", "", "TEXT_GENERATION_FAILED", "no model available", job.FailureConfiguration, "text_generation_no_model"},
		{"remote capability probe", "", "REMOTE_CAPABILITY_PROBE_UNAVAILABLE", "", job.FailureInfrastructure, "remote_capability_probe_unavailable"},
		{"remote capability missing", "", "REMOTE_CAPABILITY_MISSING", "", job.FailureConfiguration, "remote_capability_missing"},
		{"provider timeout", "", "PROVIDER_TIMEOUT", "", job.FailureProvider, "provider_unavailable_or_timeout"},
		{"audio compile cancelled", "", "AUDIO_COMPILE_CANCELLED", "", job.FailureDeadline, "audio_compile_cancelled"},
		{"orphaned worker", "FAILED", "NO_ERROR_CODE", "", job.FailureInfrastructure, "no_error_code_orphaned_worker"},
		{"generic context deadline", "", "WHATEVER", "context deadline exceeded", job.FailureDeadline, "generic_context_deadline"},
		{"unknown", "", "WHATEVER", "nothing matched", job.FailureUnknown, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := classifyRunFailure(c.stage, c.code, c.msg)
			if got != c.want {
				t.Fatalf("class = %s, want %s", got, c.want)
			}
			if c.wantRule != "" {
				if fired := firedRule(c.stage, c.code, c.msg); fired != c.wantRule {
					t.Fatalf("fired rule = %q, want %q", fired, c.wantRule)
				}
			}
		})
	}
}

func firedRule(stage, code, message string) string {
	stage = upperTrim(stage)
	code = upperTrim(code)
	msg := lowerTrim(message)
	for _, r := range failureRules {
		if ruleMatches(r, stage, code, msg, message) {
			return r.Name
		}
	}
	return ""
}

func upperTrim(s string) string { return strings.ToUpper(strings.TrimSpace(s)) }
func lowerTrim(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

func TestTR14CancelledRendersAreNotProviderRetries(t *testing.T) {
	cases := []struct {
		code, message string
	}{
		{"RENDER_CANCELLED_REASON_MISSING", "overlay render for en failed: render job cancelled: unknown reason"},
		{"", "cancelled: operator requested stop"},
		{"", "cancelled: watchdog stall"},
	}
	for _, tc := range cases {
		if got := classifyRunFailure("COMPILING_AUDIO", tc.code, tc.message); got != job.FailureRemoteCancelled {
			t.Fatalf("%s/%q = %s, want remote_cancelled", tc.code, tc.message, got)
		}
	}
}

func TestTR12EmptyMotionPoolIsConfiguration(t *testing.T) {
	msg := "overlay plan: compile v2: invalid canvas.phrase_motion_family: no motion in the supplied pool matches requested family \"documentary_highlighting_v1\""
	if got := classifyRunFailure("COMPILING_AUDIO", "DOCUMENT_FAILED", msg); got != job.FailureConfiguration {
		t.Fatalf("class = %s, want configuration", got)
	}
}

func TestTR13ClipOnlyWithoutCertifiedRenderIsDeterministic(t *testing.T) {
	msg := `final_job clip-only scene "c01" has no certified rendered clip for language "en": phrase-only fallback did not apply for scene "c01"`
	if got := classifyRunFailure("PUBLISHING_DOCUMENTS", "ENQUEUE_FAILED", msg); got != job.FailureDeterministic {
		t.Fatalf("class = %s, want deterministic_contract", got)
	}
}
