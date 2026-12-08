package drive

// objectstore_source.go adds the content-addressed object store as a second
// byte source for the CanonicalAssetMaterializer.
//
// Rendered artifacts (clip.render outputs, assembled sequences) are committed
// to the store with no local copy and no Drive original: their ONLY identity is
// the SHA-256 content address. The materializer used to know just "local file"
// and "Drive file id", so a sequence joining sibling renders failed with
// "has neither a local copy nor a Drive source" until an operator copied the
// bytes back and registered a local_path. This port closes that gap: the digest
// is enough to fetch and verify the bytes.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// ObjectSource reads immutable bytes by their SHA-256 content address.
// Implementations must return ErrObjectNotFound (wrapped) when the address
// holds no object, so a genuine miss is distinguishable from a transport or
// authorization failure.
type ObjectSource interface {
	DownloadObject(ctx context.Context, sha256 string) (io.ReadCloser, int64, error)
}

// HTTPObjectStoreSource fetches content-addressed objects from the private
// RenderingGen object store (GET /objects/<sha256>).
type HTTPObjectStoreSource struct {
	baseURL string
	token   string
	client  *http.Client
}

// NewHTTPObjectStoreSource validates the store base URL and builds the source.
// baseURL must be an absolute http(s) URL; token is the shared object-store
// bearer credential and may be empty on a store that requires none. The URL is
// required — an empty value is a wiring error, never a silent no-op source.
func NewHTTPObjectStoreSource(baseURL, token string) (*HTTPObjectStoreSource, error) {
	raw := strings.TrimSpace(baseURL)
	parsed, err := url.Parse(raw)
	if err != nil || parsed == nil || parsed.Host == "" {
		return nil, fmt.Errorf("object store source: %q is not an absolute URL", baseURL)
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return nil, fmt.Errorf("object store source: %q must use http or https", baseURL)
	}
	return &HTTPObjectStoreSource{
		baseURL: strings.TrimRight(parsed.String(), "/"),
		token:   strings.TrimSpace(token),
		client:  objectStoreHTTPClient,
	}, nil
}

// DownloadObject opens the object addressed by sha256. The returned reader is
// the response body: the caller owns it and must close it.
func (s *HTTPObjectStoreSource) DownloadObject(ctx context.Context, sha256 string) (io.ReadCloser, int64, error) {
	if s == nil || s.baseURL == "" {
		return nil, 0, errors.New("object store source is not configured")
	}
	sha := cleanExpectedSHA256(strings.TrimSpace(sha256))
	if sha == "" {
		return nil, 0, fmt.Errorf("object store download: %q is not a canonical sha256 content address", sha256)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.baseURL+"/objects/"+sha, nil)
	if err != nil {
		return nil, 0, fmt.Errorf("object store request: %w", err)
	}
	if s.token != "" {
		req.Header.Set("Authorization", "Bearer "+s.token)
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("object store GET %s: %w", sha, err)
	}
	switch resp.StatusCode {
	case http.StatusOK:
		return resp.Body, resp.ContentLength, nil
	case http.StatusNotFound:
		_ = resp.Body.Close()
		return nil, 0, fmt.Errorf("object %s: %w", sha, ErrObjectNotFound)
	default:
		_ = resp.Body.Close()
		return nil, 0, fmt.Errorf("object store GET %s: HTTP %d", sha, resp.StatusCode)
	}
}

var _ ObjectSource = (*HTTPObjectStoreSource)(nil)
