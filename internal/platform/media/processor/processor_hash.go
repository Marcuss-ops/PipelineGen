package processor

import (
	"context"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
	"go.uber.org/zap"
)

// hashStep calculates the canonical SHA-256 content identity of the processed
// file. Drive's MD5 checksum is recorded separately from this value.
func (p *Processor) hashStep(ctx context.Context, path string) (string, error) {
	p.log.Info("calculating file hash", zap.String("path", path))
	hash, _, err := digest.SHA256File(path)
	return hash, err
}
