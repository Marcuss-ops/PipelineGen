package fontface

import (
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
)

// sha256Hex delegates to the canonical digest owner (digest SSOT rule).
func sha256Hex(data []byte) string {
	return digest.SHA256Bytes(data)
}
