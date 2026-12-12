package vidrush

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

const (
	vidRushDriveLinkPollInterval = 250 * time.Millisecond
	vidRushDriveLinkDefaultWait  = 30 * time.Second
)

// AwaitDriveLink observes the media outbox projection for an entity image.
// Finalize commits the archive intent and returns before the upload happens,
// so callers with an explicit upload_to_drive contract need a bounded way to
// see the resulting drive_link. It never uploads and never invents a link: it
// only reads the canonical media_assets row the outbox worker updates.
func (f *vidRushArtifactFinalizer) AwaitDriveLink(ctx context.Context, assetID string, timeout time.Duration) (string, error) {
	if f == nil || f.mediaDB == nil {
		return "", errors.New("vidrush finalizer: media database unavailable")
	}
	assetID = strings.TrimSpace(assetID)
	if assetID == "" {
		return "", errors.New("vidrush finalizer: asset id is required")
	}
	if timeout <= 0 {
		timeout = vidRushDriveLinkDefaultWait
	}
	waitCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	ticker := time.NewTicker(vidRushDriveLinkPollInterval)
	defer ticker.Stop()

	var lastErr error
	for {
		var link string
		err := f.mediaDB.QueryRowContext(
			waitCtx,
			`SELECT COALESCE(drive_link, '') FROM media_assets WHERE id = $1`,
			assetID,
		).Scan(&link)
		switch {
		case err == nil && strings.TrimSpace(link) != "":
			return strings.TrimSpace(link), nil
		case err != nil && !errors.Is(err, sql.ErrNoRows):
			lastErr = err
		}

		select {
		case <-waitCtx.Done():
			if lastErr != nil {
				return "", fmt.Errorf("await Drive link for %s: %w", assetID, lastErr)
			}
			return "", fmt.Errorf("await Drive link for %s: %w", assetID, waitCtx.Err())
		case <-ticker.C:
		}
	}
}
