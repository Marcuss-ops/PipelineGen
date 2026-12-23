// Package veloxclient is a minimal HTTP client for submitting jobs to a
// pipelinegen server from any worker. Uses pkg/retry for backoff instead
// of an inline retry loop.
package veloxclient

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Marcuss-ops/PipelineGen/pkg/defaults"
	"github.com/Marcuss-ops/PipelineGen/pkg/retry"
)

// Client is an HTTP client for the PipelineGen server.
type Client struct {
	baseURL     string
	token       string
	httpClient  *http.Client
	retryOpts   retry.Options
	insecureTLS bool
	m2m         bool
}

// Option configures the Client at construction time.
type Option func(*Client)

// WithInsecureTLS disables TLS certificate verification.

// WithTimeout sets the per-request HTTP timeout. Defaults to 30s.

// WithRetryOptions overrides the retry policy. Default is 3 attempts with
// 200ms→800ms exponential backoff.

// WithM2M selects the scoped machine-to-machine job surface
// (/api/v1/jobs and /api/v1/jobs/{id}) instead of the admin surface.
func WithM2M(c *Client) { c.m2m = true }

// New builds a Client.
func New(baseURL, token string, opts ...Option) *Client {
	baseURL = strings.TrimSpace(baseURL)
	if baseURL == "" {
		// Canonical default aligns with internal/platform/config/types.go
		// `Server.Port` default (8000, established by the Operational
		// Readiness PR — June 2026 — to free up port 8080 for unrelated
		// services and align with the cross-worker-compose patterns).
		// Operators override via the baseURL argument, env (New caller
		// wires it), or VELOX_MASTER_URL / VELOX_PORT in the shell.
		baseURL = defaults.DefaultBaseURL
	}
	if !strings.HasPrefix(baseURL, "http://") && !strings.HasPrefix(baseURL, "https://") {
		baseURL = "http://" + baseURL
	}
	baseURL = strings.TrimRight(baseURL, "/")
	c := &Client{
		baseURL:    baseURL,
		token:      strings.TrimSpace(token),
		httpClient: &http.Client{Timeout: 30 * time.Second},
		retryOpts: retry.Options{
			MaxAttempts:    DefaultMaxAttempts,
			InitialBackoff: DefaultRetryBase,
			MaxBackoff:     5 * time.Second,
			BackoffFactor:  2.0,
			IsRetryable:    isRetryableError,
		},
	}
	for _, opt := range opts {
		opt(c)
	}
	if c.insecureTLS {
		tr := http.DefaultTransport.(*http.Transport).Clone()
		tr.TLSClientConfig = &tls.Config{InsecureSkipVerify: true} //nolint:gosec
		c.httpClient.Transport = tr
	}
	return c
}

// isRetryableError returns true for errors that should be retried (server
// errors, network failures). Authorization errors (401/403) and validation
// errors (400/404) are not retryable.
func isRetryableError(err error) bool {
	return errors.Is(err, ErrServer)
}

// SubmitAsync POSTs payload to path and returns the enqueue response.
func (c *Client) SubmitAsync(ctx context.Context, path string, payload any, reqID string) (*AsyncResponse, error) {
	if strings.TrimSpace(reqID) == "" {
		var err error
		reqID, err = generateRequestID()
		if err != nil {
			return nil, fmt.Errorf("veloxclient: generate request id: %w", err)
		}
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("veloxclient: marshal payload: %w", err)
	}
	url := c.baseURL + "/" + strings.TrimLeft(path, "/")

	result, err := retry.DoWithValue(ctx, func() (*AsyncResponse, error) {
		raw, retryable, reqErr := c.doRequest(ctx, http.MethodPost, url, body, reqID)
		if reqErr == nil && !retryable {
			var ar AsyncResponse
			if uerr := json.Unmarshal(raw.body, &ar); uerr != nil {
				return nil, fmt.Errorf("veloxclient: decode response: %w (body=%s)", uerr, truncate(raw.body, 256))
			}
			return &ar, nil
		}
		if !retryable {
			return nil, reqErr
		}
		return nil, reqErr
	}, c.retryOpts)
	return result, err
}

// ListM2MJobTypes returns only job types with a live handler on the Master.
func (c *Client) ListM2MJobTypes(ctx context.Context) (*M2MJobTypesResponse, error) {
	resp, retryable, err := c.doRequest(ctx, http.MethodGet, c.baseURL+RouteM2MJobTypes, nil, "")
	if err != nil {
		return nil, err
	}
	if retryable {
		return nil, ErrServer
	}
	var out M2MJobTypesResponse
	if err := json.Unmarshal(resp.body, &out); err != nil {
		return nil, fmt.Errorf("veloxclient: decode M2M job types: %w", err)
	}
	return &out, nil
}

// GetJobFull GETs the canonical admin job document. Callers that need the
// terminal final-job receipt (remote_final_job.artifact_url + sha256) cannot
// use GetJobStatus, which deliberately projects only status/progress/error.
// The full document is admin-only: the M2M surface exposes job state, not the
// producer's artifact locator.
func (c *Client) GetJobFull(ctx context.Context, jobID string) ([]byte, error) {
	jobID = strings.TrimSpace(jobID)
	if jobID == "" {
		return nil, fmt.Errorf("veloxclient: empty jobID")
	}
	if c.m2m {
		return nil, fmt.Errorf("veloxclient: full job document is admin-only")
	}
	resp, retryable, err := c.doRequest(ctx, http.MethodGet, c.baseURL+RouteJobsFull(jobID), nil, "")
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if retryable {
		return nil, ErrServer
	}
	return resp.body, nil
}

// GetJobStatus GETs /api/jobs/{jobID}/full or the scoped M2M equivalent.
func (c *Client) GetJobStatus(ctx context.Context, jobID string) (*JobStatusResponse, error) {
	jobID = strings.TrimSpace(jobID)
	if jobID == "" {
		return nil, fmt.Errorf("veloxclient: empty jobID")
	}
	path := RouteJobsFull(jobID)
	if c.m2m {
		path = RouteM2MJob(jobID)
	}
	url := c.baseURL + path
	resp, retryable, err := c.doRequest(ctx, http.MethodGet, url, nil, "")
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if retryable {
		return nil, ErrServer
	}
	var out JobStatusResponse
	if err := json.Unmarshal(resp.body, &out); err != nil {
		return nil, fmt.Errorf("veloxclient: decode job status: %w", err)
	}
	return &out, nil
}

// GetJobStatusLongPoll waits on the lightweight /api/jobs/{id}/status endpoint
// with ?wait=25s&since_revision=N. The server holds the request until the job
// revision advances or the wait expires, so one call per transition replaces
// the historical poll loop (TP-08: 385 GET / 32 per job). The M2M surface has
// no status projection; it keeps the canonical full read.
func (c *Client) GetJobStatusLongPoll(ctx context.Context, jobID string, wait time.Duration, sinceRevision int) (*JobStatusResponse, error) {
	jobID = strings.TrimSpace(jobID)
	if jobID == "" {
		return nil, fmt.Errorf("veloxclient: empty jobID")
	}
	if c.m2m || wait <= 0 {
		return c.GetJobStatus(ctx, jobID)
	}
	path := RouteJobStatus(jobID)
	sep := "?"
	if wait > 0 {
		path += sep + "wait=" + url.QueryEscape(wait.Round(time.Second).String())
		sep = "&"
	}
	if sinceRevision > 0 {
		path += sep + "since_revision=" + strconv.Itoa(sinceRevision)
	}
	resp, retryable, err := c.doRequest(ctx, http.MethodGet, c.baseURL+path, nil, "")
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			// A server that does not mount the lightweight /status projection
			// (older build or minimal fake) falls back to the canonical full
			// read, which still returns ErrNotFound for a really missing job.
			return c.GetJobStatus(ctx, jobID)
		}
		return nil, err
	}
	if retryable {
		return nil, ErrServer
	}
	var out JobStatusResponse
	if err := json.Unmarshal(resp.body, &out); err != nil {
		return nil, fmt.Errorf("veloxclient: decode job status: %w", err)
	}
	if out.ID == "" {
		out.ID = jobID
	}
	return &out, nil
}

type rawResponse struct {
	body []byte
}

var redactPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)bearer\s+[A-Za-z0-9._\-+/=]{8,}`),
	regexp.MustCompile(`(?i)token[=:]\s*[A-Za-z0-9._\-+/=]{16,}`),
	regexp.MustCompile(`(?i)(authorization|x-velox-admin-token|x-velox-worker-token)["':= ]+[A-Za-z0-9._\-+/=]{8,}`),
}

func redactCredentials(b []byte) []byte {
	out := b
	for _, p := range redactPatterns {
		out = p.ReplaceAll(out, []byte("[REDACTED]"))
	}
	return out
}

func (c *Client) doRequest(ctx context.Context, method, url string, body []byte, reqID string) (*rawResponse, bool, error) {
	var reqBody io.Reader
	if body != nil {
		reqBody = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, url, reqBody)
	if err != nil {
		return nil, false, fmt.Errorf("veloxclient: build request: %w", err)
	}
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	if reqID != "" {
		req.Header.Set("X-Request-ID", reqID)
		// POST /api/script/generate (P0.B gate): the server rejects
		// submissions whose Idempotency-Key header is missing with
		// 400 IDEMPOTENCY_KEY_REQUIRED. Send the same reqID as the
		// idempotency key so retries replay instead of duplicating.
		if method == http.MethodPost || method == http.MethodPut || method == http.MethodPatch {
			req.Header.Set("Idempotency-Key", reqID)
		}
	}
	if method == http.MethodPost || method == http.MethodPut || method == http.MethodPatch {
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json")
	} else {
		req.Header.Set("Accept", "application/json")
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, true, fmt.Errorf("%w: %v", ErrServer, err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, true, fmt.Errorf("%w: read body: %v", ErrServer, err)
	}
	switch {
	case resp.StatusCode >= 200 && resp.StatusCode < 300:
		return &rawResponse{body: raw}, false, nil
	case resp.StatusCode == 401 || resp.StatusCode == 403:
		return nil, false, fmt.Errorf("%w: status=%d body=%s", ErrUnauthorized, resp.StatusCode, truncate(raw, 256))
	case resp.StatusCode == 404:
		return nil, false, fmt.Errorf("%w: status=%d", ErrNotFound, resp.StatusCode)
	case resp.StatusCode == http.StatusTooManyRequests:
		// 429 is congestion, not a request fault: surface a dedicated
		// sentinel (wrapping ErrBadRequest, so existing ErrBadRequest
		// callers keep their "do not retry blindly" semantics) that
		// retry-aware callers (pkg/ytagent's transcript fetcher) use for
		// honest jittered backoff. The raw body carries the server's
		// canonical {kind, retry_after_seconds} envelope for callers that
		// want the exact hint.
		return nil, false, fmt.Errorf("%w: status=%d body=%s", ErrRateLimited, resp.StatusCode, truncate(raw, 256))
	case resp.StatusCode >= 400 && resp.StatusCode < 500:
		return nil, false, fmt.Errorf("%w: status=%d body=%s", ErrBadRequest, resp.StatusCode, truncate(raw, 256))
	default:
		return nil, true, fmt.Errorf("%w: status=%d body=%s", ErrServer, resp.StatusCode, truncate(raw, 256))
	}
}

const idLen = 16

func generateRequestID() (string, error) {
	b := make([]byte, idLen)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func truncate(b []byte, n int) string {
	r := redactCredentials(b)
	if len(r) <= n {
		return string(r)
	}
	return string(r[:n]) + "...(truncated)"
}
