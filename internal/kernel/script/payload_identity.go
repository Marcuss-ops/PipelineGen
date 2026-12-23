package script

import (
	"encoding/json"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
)

// CanonicalPayloadSHA256 is the stable identity of one generate payload. Key
// order and insignificant whitespace are removed before hashing, so a retry
// with the same editorial content cannot evade the duplicate-submit guard by
// re-serializing the same JSON differently.
func CanonicalPayloadSHA256(value any) string {
	encoded, err := json.Marshal(value)
	if err != nil {
		return ""
	}
	var normalized any
	if err := json.Unmarshal(encoded, &normalized); err != nil {
		return ""
	}
	canonical, err := json.Marshal(normalized)
	if err != nil {
		return ""
	}
	return digest.SHA256Bytes(canonical)
}
