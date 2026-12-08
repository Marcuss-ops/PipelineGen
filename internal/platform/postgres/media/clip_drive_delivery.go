package media

import "fmt"

// BuildClipDriveDeliveryEventKey returns the canonical idempotency key for a
// deferred clip Drive delivery:
//
//	youtube-drive:<clipID>:<contentHash>:v1
//
// Content-scoped on purpose. A retry of the same clip+bytes collapses through
// the outbox conflict arbiter (one delivery obligation, never two competing
// uploads), while a re-extract that produces DIFFERENT bytes is a fresh
// delivery: the old artifact on Drive must be replaced, not silently kept
// because an earlier event already carried this clip id.
func BuildClipDriveDeliveryEventKey(clipID, contentHash string) string {
	if contentHash == "" {
		contentHash = "nocontent"
	}
	return fmt.Sprintf("youtube-drive:%s:%s:v1", clipID, contentHash)
}
