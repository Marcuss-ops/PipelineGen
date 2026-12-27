package script

import (
	"context"
	"errors"

	opsapp "github.com/Marcuss-ops/PipelineGen/internal/capabilities/operations"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// SubmissionService owns the submit-side validation and commit boundary
// (SG-09). HandlerGenerate delegates to it instead of inlining gate
// orchestration in the HTTP surface.
type SubmissionService struct {
	h *HandlerGenerate
}

func newSubmissionService(h *HandlerGenerate) *SubmissionService {
	return &SubmissionService{h: h}
}

// Validate runs the unified cached SubmissionGate for a validated envelope.
func (s *SubmissionService) Validate(ctx context.Context, env *scriptpkg.GenerationEnvelopeV2) []GateError {
	report := s.h.evaluateSubmissionGate(ctx, env)
	return report.Errors
}

// Submit performs the application-layer submission.
func (s *SubmissionService) Submit(ctx context.Context, req opsapp.SubmitRequest) (*opsapp.SubmitResult, error) {
	if s.h == nil || s.h.submitter == nil {
		return nil, errors.New("operations service not initialized")
	}
	return s.h.submitter.Submit(ctx, req)
}
