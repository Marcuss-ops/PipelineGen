package extract

import (
	"context"
	"fmt"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/assets/providers/stock/stockpipeline/core"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/media/assemblyready"
)

// step_extract_clips_certify.go — the extraction-time bitstream certification
// (ticket belen-stefano-postmortem/01, passo 2).
//
// Publishing a clip without probing it is what let a non-zero first-packet PTS
// reach the remote assembler: the metadata layer could only report what the
// indexer measured, and stock.extract_clips never measured. The certification
// runs on the produced bytes, before the hash/upload/commit phases, so a clip
// that cannot be packet-copied is never published.
//
// The capability is optional on the runner: fixtures and legacy callers that do
// not implement clipCertifierProvider keep the historical publish path.

// clipCertifierProvider is the optional StepRunner capability. It is
// deliberately not part of core.StepRunner so that no fixture has to stub a
// certifier it does not use.
type clipCertifierProvider interface {
	ClipCertifier() core.ClipCertifier
}

// certifyCut runs the wired certifier over one produced clip. certified=false
// with a nil error means "no certifier wired" and callers must not record probe
// facts for that clip.
func certifyCut(ctx context.Context, runner any, clipPath string) (bool, assemblyready.VideoFacts, error) {
	provider, ok := runner.(clipCertifierProvider)
	if !ok {
		return false, assemblyready.VideoFacts{}, nil
	}
	certifier := provider.ClipCertifier()
	if certifier == nil {
		return false, assemblyready.VideoFacts{}, nil
	}
	facts, err := certifier.CertifyClip(ctx, clipPath)
	if err != nil {
		return false, assemblyready.VideoFacts{}, err
	}
	if deficiencies := facts.Deficiencies(); len(deficiencies) != 0 {
		return false, facts, fmt.Errorf("stock clip is not assembly-ready: %s", strings.Join(deficiencies, "; "))
	}
	return true, facts, nil
}
