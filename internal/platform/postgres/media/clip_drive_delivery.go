package media

import (
	"fmt"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
)

// BuildClipDriveDeliveryEventKey returns the canonical idempotency key for a
// deferred clip Drive delivery:
//
//	youtube-drive:<clipID>:<contentHash>:<deliveryHash>:v1
//
// The delivery hash covers the full intent (destination folder, filename,
// sidecar), not just the clip bytes. A retry of the same work still collapses
// through the outbox conflict arbiter, while a re-extract of identical bytes
// into a DIFFERENT folder is a fresh obligation: the earlier completed event
// must not suppress the upload and leave the asset without a drive_file_id.
func BuildClipDriveDeliveryEventKey(clipID, contentHash, deliveryPayload string) string {
	if contentHash == "" {
		contentHash = "nocontent"
	}
	deliveryHash := "nopayload"
	if deliveryPayload != "" {
		// Kernel digest SSOT (godlike/06): the first 8 bytes as lowercase hex.
		deliveryHash = digest.SHA256Bytes([]byte(deliveryPayload))[:16]
	}
	return fmt.Sprintf("youtube-drive:%s:%s:%s:v1", clipID, contentHash, deliveryHash)
}
