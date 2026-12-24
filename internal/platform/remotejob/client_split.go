package remotejob

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

)

func (c *Client) requestWithHeaders(ctx context.Context, method, path string, body any, out any, wantStatus int, headers map[string]string) error {
	var encoded []byte
	if body != nil {
		var err error
		encoded, err = json.Marshal(body)
		if err != nil {
			return fmt.Errorf("encode request: %w", err)
		}
	}
	replaySafe := strings.TrimSpace(headers["Idempotency-Key"]) != ""
	delays := [...]time.Duration{2 * time.Second, 5 * time.Second, 10 * time.Second}
	for attempt := 0; ; attempt++ {
		err := c.requestOnce(ctx, method, path, encoded, out, wantStatus, headers)
		if err == nil || attempt == len(delays) || !retryableRemoteRequest(method, path, err, replaySafe) {
			return err
		}
		timer := time.NewTimer(delays[attempt])
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
}

// requestOnce performs one wire attempt. PREPARE is a non-idempotent POST, so
// callers may replay it only when the connection failed during DNS/dial before
// the request could reach the Master. FINALIZE is keyed by an existing job id
// and is safe to retry, as are reads and DELETE.
func (c *Client) requestOnce(ctx context.Context, method, path string, encoded []byte, out any, wantStatus int, headers map[string]string) error {
	var reader io.Reader
	if encoded != nil {
		reader = bytes.NewReader(encoded)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, reader)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	if encoded != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for name, value := range headers {
		if strings.TrimSpace(value) != "" {
			req.Header.Set(name, value)
		}
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return fmt.Errorf("%w: read remote response: %v", ErrRemoteTransient, err)
	}
	if resp.StatusCode != wantStatus {
		body := strings.TrimSpace(string(data))
		if planErr := parsePlanValidationError(resp.StatusCode, body); planErr != nil {
			return planErr
		}
		if capabilityErr := parseCapabilityUnavailableError(resp.StatusCode, body); capabilityErr != nil {
			return capabilityErr
		}
		if resp.StatusCode >= http.StatusInternalServerError {
			return fmt.Errorf("%w: HTTP %d: %s", ErrRemoteTransient, resp.StatusCode, body)
		}
		return &HTTPStatusError{StatusCode: resp.StatusCode, Body: body, RetryAfter: parseRetryAfter(resp.Header.Get("Retry-After"))}
	}
	if out != nil && len(data) > 0 {
		if err := json.Unmarshal(data, out); err != nil {
			return fmt.Errorf("decode response: %w", err)
		}
	}
	return nil
}

// parseRetryAfter accepts both wire forms of Retry-After: delta-seconds and an
// HTTP date. A malformed or negative value is "no hint" (zero), never an
// instruction to wait forever.
func parseRetryAfter(raw string) time.Duration {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0
	}
	if seconds, err := strconv.Atoi(raw); err == nil {
		if seconds <= 0 {
			return 0
		}
		return time.Duration(seconds) * time.Second
	}
	if when, err := http.ParseTime(raw); err == nil {
		if delay := time.Until(when); delay > 0 {
			return delay
		}
	}
	return 0
}

func retryableRemoteRequest(method, path string, err error, replaySafe bool) bool {
	method = strings.ToUpper(strings.TrimSpace(method))
	safeReplay := replaySafe || method == http.MethodGet || method == http.MethodDelete ||
		(method == http.MethodPost && strings.HasSuffix(strings.TrimRight(path, "/"), "/finalize"))
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	var urlErr *url.Error
	var opErr *net.OpError
	if errors.As(err, &urlErr) {
		if errors.As(urlErr, &opErr) && opErr.Op == "dial" {
			return true
		}
		if safeReplay {
			return true
		}
	}
	if !errors.Is(err, ErrRemoteTransient) {
		return false
	}
	return safeReplay
}
