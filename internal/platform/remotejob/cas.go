package remotejob

// cas.go is the Producer side of the Master's persistent content-addressed
// store (RemoteMasterWorker ticket 03): ask which blobs are missing, then push
// only those, atomically promoted by the Master after checksum verification.
//
// The Master may not expose the CAS endpoints yet: a 404/405/501 marks the
// feature unsupported for the life of the client and every other caller
// degrades to the pre-existing worker prewarm path. A CAS failure is never a
// job failure: it only costs the preparation fast path.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	kgdigest "github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// ErrCASUnsupported means the Master does not implement the CAS endpoints.
var ErrCASUnsupported = errors.New("master CAS endpoints unsupported")

// ErrCASChecksumMismatch means the bytes streamed for a blob did not hash to
// the identity the manifest declared. The blob is never sent in that case.
var ErrCASChecksumMismatch = errors.New("cas blob checksum mismatch")

// CASBlobRef is one content identity the plan requires.
type CASBlobRef struct {
	SHA256    string `json:"sha256"`
	SizeBytes int64  `json:"size_bytes"`
}

// MissingBlobs asks the Master which of these content identities it does not
// hold. The answer is the subset that must be pushed; a Master that already
// holds everything answers with an empty list.
func (c *Client) MissingBlobs(ctx context.Context, refs []CASBlobRef) ([]string, error) {
	if err := c.ready(); err != nil {
		return nil, err
	}
	if c.casUnsupported.Load() {
		return nil, ErrCASUnsupported
	}
	if len(refs) == 0 {
		return nil, nil
	}
	var response struct {
		Missing []string `json:"missing"`
	}
	err := c.request(ctx, http.MethodPost, "/api/v1/cas/missing", map[string]any{"items": refs}, &response, http.StatusOK)
	if err != nil {
		var statusErr *HTTPStatusError
		if errors.As(err, &statusErr) && casEndpointUnsupported(statusErr.StatusCode) {
			c.casUnsupported.Store(true)
			return nil, ErrCASUnsupported
		}
		return nil, fmt.Errorf("cas missing-check: %w", err)
	}
	missing := make([]string, 0, len(response.Missing))
	for _, sha := range response.Missing {
		if trimmed := strings.ToLower(strings.TrimSpace(sha)); trimmed != "" {
			missing = append(missing, trimmed)
		}
	}
	return missing, nil
}

// PutBlob streams one blob to the Master, hashing as it goes. A stream whose
// digest does not match the expected SHA-256 is aborted before the last byte is
// committed: the caller learns the mismatch instead of poisoning the store.
func (c *Client) PutBlob(ctx context.Context, sha string, sizeBytes int64, source io.Reader) error {
	if err := c.ready(); err != nil {
		return err
	}
	if c.casUnsupported.Load() {
		return ErrCASUnsupported
	}
	sha = strings.ToLower(strings.TrimSpace(sha))
	if len(sha) != 64 {
		return fmt.Errorf("cas put: invalid sha256 %q", sha)
	}
	if sizeBytes <= 0 {
		return fmt.Errorf("cas put: invalid size %d", sizeBytes)
	}
	// Buffer up to the declared size so the checksum is verified before the
	// request is committed. Prepared fragments are bounded files, not streams
	// of unbounded length.
	limited := io.LimitReader(source, sizeBytes+1)
	data, err := io.ReadAll(limited)
	if err != nil {
		return fmt.Errorf("cas put %s: read source: %w", sha, err)
	}
	if int64(len(data)) != sizeBytes {
		return fmt.Errorf("cas put %s: %w: read %d bytes, expected %d", sha, ErrCASChecksumMismatch, len(data), sizeBytes)
	}
	if kgdigest.SHA256Bytes(data) != sha {
		return fmt.Errorf("cas put %s: %w", sha, ErrCASChecksumMismatch)
	}
	path := "/api/v1/cas/blobs/" + url.PathEscape(sha)
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, c.BaseURL+path, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	req.Header.Set("Content-Type", "application/octet-stream")
	req.ContentLength = sizeBytes
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("cas put %s: %w", sha, err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	switch {
	case resp.StatusCode == http.StatusCreated || resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusNoContent:
		return nil
	case casEndpointUnsupported(resp.StatusCode):
		c.casUnsupported.Store(true)
		return ErrCASUnsupported
	case resp.StatusCode >= http.StatusInternalServerError:
		return fmt.Errorf("%w: cas put %s: HTTP %d: %s", ErrRemoteTransient, sha, resp.StatusCode, strings.TrimSpace(string(body)))
	default:
		return &HTTPStatusError{StatusCode: resp.StatusCode, Body: strings.TrimSpace(string(body))}
	}
}

// casEndpointUnsupported reports the statuses that mean the Master does not
// implement the CAS API. A 400/422 is a real contract error and stays one.
func casEndpointUnsupported(status int) bool {
	switch status {
	case http.StatusNotFound, http.StatusMethodNotAllowed, http.StatusNotImplemented:
		return true
	default:
		return false
	}
}
