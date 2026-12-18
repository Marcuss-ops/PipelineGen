package remotejob

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// Cancel asks the Master to stop a job that is still active. 200/202/204 mean
// the cancellation was accepted; 409 means the job already finished, which is
// the race the local-cancel reconciler resolves by polling again.
//
// The canonical wire is POST /api/v1/jobs/:id/cancel — the Master's M2M
// surface mounts exactly that route (scope jobs.cancel, ownership-checked).
// The historical DELETE on the job resource has NO route there, so every
// cancel bounced off 404 while the Master marked nothing: the propagation gap
// VeloxEditiingg #46 records. DELETE remains only as a bounded cross-release
// fallback for a Master older than the route, removed once every Master
// serves POST cancel (owner: VeloxEditiingg #46).
func (c *Client) Cancel(ctx context.Context, jobID string) error {
	if err := c.ready(); err != nil {
		return err
	}
	id := strings.TrimSpace(jobID)
	if id == "" {
		return fmt.Errorf("remote cancel requires a job id")
	}
	if err := c.cancelOnce(ctx, id, http.MethodPost, "/api/v1/jobs/"+url.PathEscape(id)+"/cancel"); err != nil {
		var statusErr *HTTPStatusError
		if !errors.As(err, &statusErr) {
			return err
		}
		if statusErr.StatusCode == http.StatusNotFound || statusErr.StatusCode == http.StatusMethodNotAllowed {
			// The Master predates the M2M cancel route: fall back to the
			// historical DELETE, whose 404 still means "job not found".
			fbErr := c.cancelOnce(ctx, id, http.MethodDelete, "/api/v1/jobs/"+url.PathEscape(id))
			var fb *HTTPStatusError
			if errors.As(fbErr, &fb) && fb.StatusCode == http.StatusNotFound {
				return fmt.Errorf("cancel remote job %s: job not found: %s", id, fb.Body)
			}
			return fbErr
		}
		if statusErr.StatusCode == http.StatusConflict {
			return fmt.Errorf("cancel remote job %s: %w: %s", id, ErrJobNotCancellable, statusErr.Body)
		}
		return fmt.Errorf("cancel remote job %s: HTTP %d: %s", id, statusErr.StatusCode, statusErr.Body)
	}
	return nil
}

// cancelOnce performs one cancel request and classifies the answer.
func (c *Client) cancelOnce(ctx context.Context, id, method, path string) error {
	req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("cancel remote job %s: %w", id, err)
	}
	defer func() { _ = resp.Body.Close() }()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	detail := strings.TrimSpace(string(data))
	switch resp.StatusCode {
	case http.StatusOK, http.StatusAccepted, http.StatusNoContent:
		return nil
	default:
		// Typed so Cancel can map the conflict to ErrJobNotCancellable, decide
		// the legacy-DELETE fallback from machine data, and keep every other
		// status inspectable instead of buried in prose.
		return &HTTPStatusError{StatusCode: resp.StatusCode, Body: detail, RetryAfter: parseRetryAfter(resp.Header.Get("Retry-After"))}
	}
}
