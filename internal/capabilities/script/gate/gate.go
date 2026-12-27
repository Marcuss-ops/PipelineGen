// Package gate defines the immutable verdict shared by /preflight and
// /generate. One SubmissionGate evaluates the blocking rules once per payload
// identity so the two routes cannot drift.
package gate

import (
	"context"
	"time"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/script/contract"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// Report is the immutable outcome of a gate evaluation.
type Report struct {
	PayloadSHA256 string               `json:"payload_sha256,omitempty"`
	Errors        []contract.GateError `json:"errors,omitempty"`
	Warnings      []string             `json:"warnings,omitempty"`
	Verified      bool                 `json:"verified"`
	ExpiresAt     time.Time            `json:"expires_at,omitempty"`
}

// Gate evaluates a generation envelope.
type Gate interface {
	Evaluate(ctx context.Context, env *scriptpkg.GenerationEnvelopeV2) (Report, error)
}
