package script

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
)

// boundedPrewarmRequestID keeps every historical short request id byte-for-byte
// and replaces only an overlong id with a stable ASCII digest. A byte slice of
// a long run id can cut UTF-8 and collide after a shared prefix (TR-07), so the
// replacement hashes an unambiguous, length-prefixed tuple of the inputs.
func boundedPrewarmRequestID(legacy string, parts ...string) string {
	if trimmed := strings.TrimSpace(legacy); trimmed != "" && len(trimmed) <= 128 {
		return trimmed
	}
	encoded := legacy
	for _, part := range parts {
		encoded += fmt.Sprintf("|%d:%s", len(part), part)
	}
	digest := sha256.Sum256([]byte(encoded))
	prefix := "prewarm-" + hex.EncodeToString(digest[:])
	if len(prefix) > 128 {
		return prefix[:128]
	}
	return prefix
}

// prewarmBatchRequestID is the request key of the shared asset-prewarm batcher.
func prewarmBatchRequestID(runID, workerID string, seq int) string {
	legacy := fmt.Sprintf("%s-prewarm-%d", runID, seq)
	return boundedPrewarmRequestID(legacy, runID, workerID, fmt.Sprint(seq), "batch")
}

// prewarmRefreshRequestID is the distinct key of a 409 refresh resend.
func prewarmRefreshRequestID(runID, workerID string, seq int) string {
	legacy := fmt.Sprintf("%s-prewarm-%d-refresh", runID, seq)
	return boundedPrewarmRequestID(legacy, runID, workerID, fmt.Sprint(seq), "refresh")
}

// prewarmFinalJobRequestID is the request key of the final-job prewarm batches.
func prewarmFinalJobRequestID(batch int, runID string) string {
	legacy := fmt.Sprintf("%d-%s", batch, runID)
	return boundedPrewarmRequestID(legacy, runID, fmt.Sprint(batch), "final_job")
}
