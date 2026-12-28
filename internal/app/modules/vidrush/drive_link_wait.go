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

// DriveLinkWaitError keeps the asset, phase, remaining budget and last read
// error distinct so a timeout waiting for the asynchronous projection is not
// reported as a provider failure or as a context cancellation.
type DriveLinkWaitError struct {
	AssetID   string
	Phase     string
	Remaining time.Duration
	LastErr   error
	Cause     error
}

func (e *DriveLinkWaitError) Error() string {
	if e.LastErr != nil {
		return fmt.Sprintf("await Drive link for %s (phase=%s remaining=%s): %v", e.AssetID, e.Phase, e.Remaining.Round(time.Millisecond), e.LastErr)
	}
	if e.Cause != nil {
		return fmt.Sprintf("await Drive link for %s (phase=%s remaining=%s): %v", e.AssetID, e.Phase, e.Remaining.Round(time.Millisecond), e.Cause)
	}
	return fmt.Sprintf("await Drive link for %s (phase=%s remaining=%s)", e.AssetID, e.Phase, e.Remaining.Round(time.Millisecond))
}

func (e *DriveLinkWaitError) Unwrap() error {
	if e.LastErr != nil {
		return e.LastErr
	}
	return e.Cause
}

// ErrDriveLinkTimeout is the sentinel for a bounded wait that expired before
// the projection produced a link.
var ErrDriveLinkTimeout = errors.New("drive link projection timed out")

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
	if err := ctx.Err(); err != nil {
		return "", &DriveLinkWaitError{AssetID: assetID, Phase: "await_drive_link", Remaining: 0, Cause: err}
	}
	budget := timeout
	// Use the minimum of the remaining parent budget and the configured wait.
	if deadline, ok := ctx.Deadline(); ok {
		if remaining := time.Until(deadline); remaining < budget {
			budget = remaining
		}
	}
	if budget <= 0 {
		return "", &DriveLinkWaitError{AssetID: assetID, Phase: "await_drive_link", Remaining: 0, Cause: ErrDriveLinkTimeout}
	}
	if err := ctx.Err(); err != nil {
		return "", &DriveLinkWaitError{AssetID: assetID, Phase: "await_drive_link", Remaining: 0, Cause: errors.Join(ErrDriveLinkTimeout, err)}
	}
	waitCtx, cancel := context.WithTimeout(ctx, budget)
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
			remaining := time.Duration(0)
			if deadline, ok := waitCtx.Deadline(); ok {
				remaining = time.Until(deadline)
				if remaining < 0 {
					remaining = 0
				}
			}
			if lastErr != nil {
				return "", &DriveLinkWaitError{AssetID: assetID, Phase: "await_drive_link", Remaining: remaining, LastErr: errors.Join(ErrDriveLinkTimeout, lastErr)}
			}
			cause := waitCtx.Err()
			if ctx.Err() != nil {
				cause = ctx.Err()
			}
			return "", &DriveLinkWaitError{AssetID: assetID, Phase: "await_drive_link", Remaining: remaining, Cause: errors.Join(ErrDriveLinkTimeout, cause)}
		case <-ticker.C:
		}
	}
}

func deadlineOrZero(ctx context.Context) time.Time {
	if deadline, ok := ctx.Deadline(); ok {
		return deadline
	}
	return time.Now()
}
