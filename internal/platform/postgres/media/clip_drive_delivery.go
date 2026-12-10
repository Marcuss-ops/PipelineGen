package media

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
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
		sum := sha256.Sum256([]byte(deliveryPayload))
		deliveryHash = hex.EncodeToString(sum[:8])
	}
	return fmt.Sprintf("youtube-drive:%s:%s:%s:v1", clipID, contentHash, deliveryHash)
}
