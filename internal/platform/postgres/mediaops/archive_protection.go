// Package mediaops — archive_protection.go: the read that keeps the CAS GC
// from deleting a library image whose permanent Drive copy does not exist yet.
//
// It lives here, next to the retention sweep, because it is an OPERATIONAL
// safety read over the media schema, not media domain logic: `postgres/media`
// is the domain SSOT and carries a package line budget (see doc.go).
//
// Ticket 01 (2026-12-07) made the Drive upload of a reusable entity image
// ASYNCHRONOUS: the image is rendered from the local CAS and the archive runs
// in the media outbox worker afterwards. That window is unavoidable, and while
// it is open the CAS object is the ONLY copy of the bytes. A maintenance sweep
// that trusted only the file's age would delete exactly the images the archive
// worker is about to upload, turning a slow archive into permanent data loss.
//
// The authority for "must keep" is therefore the media SSOT itself, not a
// marker file:
//   - an image row with a content address and NO drive_file_id is not archived
//     yet, whether its archive event is pending, retrying, or dead-lettered;
//   - a pending/processing archive event protects the referenced content
//     address even if the row was already projected as delivered.
//
// Both are read here so the GC never re-derives the rule at a second site.
package mediaops

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/event"
)

// ProtectedImageContentAddresses returns the SHA-256 content addresses the
// local content-addressed store must keep: images whose permanent Drive copy
// is still missing, plus every content address with an outstanding archive
// intent.
//
// An empty database or a deployment without images returns an empty set; the
// caller treats an ERROR as "protection unavailable" and must fail closed
// rather than sweep unarchived bytes.
func ProtectedImageContentAddresses(ctx context.Context, db *sql.DB) (map[string]bool, error) {
	if db == nil {
		return nil, fmt.Errorf("media archive protection: media database is not wired")
	}
	rows, err := db.QueryContext(ctx, `
		SELECT COALESCE(content_sha256, '')
		FROM media_assets
		WHERE media_type = 'image'
		  AND COALESCE(drive_file_id, '') = ''
		  AND COALESCE(deleted_at, '') = ''
		  AND COALESCE(content_sha256, '') <> ''
		UNION
		SELECT COALESCE(payload_json::jsonb->>'content_hash', '')
		FROM outbox_events
		WHERE event_type = $1
		  AND status IN ('pending', 'processing')`, event.ImageDriveDeliveryRequested)
	if err != nil {
		return nil, fmt.Errorf("media archive protection: %w", err)
	}
	defer func() { _ = rows.Close() }()
	protected := make(map[string]bool)
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			return nil, fmt.Errorf("media archive protection: scan content address: %w", err)
		}
		addProtectedContentAddress(protected, raw)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("media archive protection: %w", err)
	}
	return protected, nil
}

// addProtectedContentAddress normalizes one digest onto the CAS key space:
// lower-case hex without the `sha256:` prefix. Anything that is not a hex
// digest is ignored — a garbage value must not silently protect (or fail to
// protect) a real object.
func addProtectedContentAddress(set map[string]bool, raw string) {
	normalized := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(raw), "sha256:"))
	if len(normalized) != 64 {
		return
	}
	for _, r := range normalized {
		if (r < '0' || r > '9') && (r < 'a' || r > 'f') {
			return
		}
	}
	set[normalized] = true
}
