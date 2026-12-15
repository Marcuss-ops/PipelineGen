package payloadcheck

import (
	"strings"
	"testing"

	mediadomain "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// Ticket 13: payloadcheck is one of the two preflight surfaces. The boolean
// alone must fail in both SemanticErrors and SubmissionErrors.
func overlapEnvelope(allow bool, auth *scriptpkg.ScriptOverlapAuthorization) *scriptpkg.GenerationEnvelopeV2 {
	return &scriptpkg.GenerationEnvelopeV2{
		Version:                    3,
		AllowScriptOverlap:         allow,
		ScriptOverlapAuthorization: auth,
		Items: []scriptpkg.GenerationItemV2{{
			ID:       "ep01",
			Project:  "garlasco",
			Title:    "Garlasco ep01",
			Language: "it",
			Source:   scriptpkg.SourceSpec{Type: scriptpkg.SourceText, Topic: "metodo garofano"},
			ScriptParams: scriptpkg.ScriptSpec{Segments: []scriptpkg.ScriptSegment{
				{ID: "s1", Topic: "apertura", SourceText: "Testo di apertura.", TargetWords: 40},
			}},
			MediaPlan: mediadomain.MediaPlanSpec{},
		}},
	}
}

func TestPayloadcheckRejectsUnauthorizedOverlapOverride(t *testing.T) {
	env := overlapEnvelope(true, nil)
	for name, errs := range map[string][]string{
		"SemanticErrors":   SemanticErrors(env),
		"SubmissionErrors": SubmissionErrors(env),
	} {
		joined := strings.Join(errs, "\n")
		if !strings.Contains(joined, "SCRIPT_OVERLAP_AUTHORIZATION_REQUIRED") {
			t.Fatalf("%s must reject a bare allow_script_overlap: %v", name, errs)
		}
	}
}

func TestPayloadcheckAcceptsAuditedOverlapOverride(t *testing.T) {
	auth := &scriptpkg.ScriptOverlapAuthorization{Operator: "ops", Reference: "job-1", Reason: "remake"}
	env := overlapEnvelope(true, auth)
	for name, errs := range map[string][]string{
		"SemanticErrors":   SemanticErrors(env),
		"SubmissionErrors": SubmissionErrors(env),
	} {
		if joined := strings.Join(errs, "\n"); strings.Contains(joined, "SCRIPT_OVERLAP_AUTHORIZATION_REQUIRED") {
			t.Fatalf("%s must accept a complete authorization: %v", name, errs)
		}
	}
}

func TestPayloadcheckRejectsAuthorizationWithoutAllow(t *testing.T) {
	auth := &scriptpkg.ScriptOverlapAuthorization{Operator: "ops", Reference: "job-1", Reason: "remake"}
	env := overlapEnvelope(false, auth)
	if joined := strings.Join(SemanticErrors(env), "\n"); !strings.Contains(joined, "requires allow_script_overlap=true") {
		t.Fatalf("an orphan authorization must fail: %v", SemanticErrors(env))
	}
}
