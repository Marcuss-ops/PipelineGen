package remotejob

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"
)

const (
	capabilityCacheTTL      = 60 * time.Second
	capabilityProbeTimeout  = 4 * time.Second
	capabilityProbeAttempts = 3
)

var capabilityProbeBackoff = [...]time.Duration{500 * time.Millisecond, 1500 * time.Millisecond}

// CheckCapabilities verifies required runtime features before an expensive
// local pipeline starts. The Master worker inventory is the source of truth;
// unsupported features are never inferred from a successful HTTP response.
func (c *Client) CheckCapabilities(ctx context.Context, required ...string) error {
	if err := c.ready(); err != nil {
		return err
	}
	response, err := c.readCapabilityInventory(ctx)
	if err != nil {
		return err
	}
	available := make(map[string]struct{}, len(response.Capabilities))
	for _, capability := range response.Capabilities {
		name := strings.TrimSpace(capability)
		if name != "" {
			available[name] = struct{}{}
		}
	}
	missing := make([]string, 0, len(required))
	for _, capability := range required {
		name := strings.TrimSpace(capability)
		if name == "" {
			continue
		}
		if _, ok := available[name]; !ok {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		return &CapabilityUnavailableError{StatusCode: http.StatusOK, Code: "required_capability_missing", Message: strings.Join(missing, ", ")}
	}
	return nil
}

// CheckFinalJobRoutes proves that the Master process actually serves the
// PREPARE/FINALIZE routes. A capability inventory alone is not enough: the
// 2026-12-23 incident had overlay_projection_finalize advertised by one
// process while a different binary (without /api/v1/jobs/pre) answered the
// requests, so three jobs reached PUBLISHING_DOCUMENTS before the 404.
//
// OPTIONS is side-effect free and is answered by the router for a mounted
// route on both Gin and chi. A 405 means the route exists with a different
// method set; only 404 is a missing route. A transport failure is retryable
// and must not be reported as a capability verdict.
func (c *Client) CheckFinalJobRoutes(ctx context.Context) error {
	if err := c.ready(); err != nil {
		return err
	}
	paths := []string{"/api/v1/jobs/pre", "/api/v1/jobs/route-probe/finalize", "/api/v1/assets/prewarm"}
	for _, path := range paths {
		probeCtx, cancel := context.WithTimeout(ctx, capabilityProbeTimeout)
		req, err := http.NewRequestWithContext(probeCtx, http.MethodOptions, c.BaseURL+path, nil)
		if err != nil {
			cancel()
			return &CapabilityProbeUnavailableError{Cause: err}
		}
		req.Header.Set("Authorization", "Bearer "+c.Token)
		resp, err := c.HTTP.Do(req)
		if err != nil {
			cancel()
			if ctx.Err() != nil {
				return &CapabilityProbeUnavailableError{Cause: ctx.Err()}
			}
			return &CapabilityProbeUnavailableError{Cause: fmt.Errorf("probe final-job route %s: %w", path, err)}
		}
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 8<<10))
		_ = resp.Body.Close()
		cancel()
		if resp.StatusCode == http.StatusNotFound {
			return &CapabilityUnavailableError{
				StatusCode: resp.StatusCode,
				Code:       "final_job_route_missing",
				Message:    path,
			}
		}
	}
	return nil
}

// readCapabilityInventory returns a fresh cached capability inventory or
// refreshes it through singleflight. An expired inventory is never used to
// pass or fail the capability gate: probe failures remain retryable errors.
func (c *Client) readCapabilityInventory(ctx context.Context) (Capabilities, error) {
	c.capMu.Lock()
	if c.capCache != nil && time.Since(c.capCachedAt) < capabilityCacheTTL {
		cached := *c.capCache
		c.capMu.Unlock()
		return cached, nil
	}
	c.capMu.Unlock()

	result, err, _ := c.capGroup.Do("capabilities", func() (any, error) {
		c.capMu.Lock()
		if c.capCache != nil && time.Since(c.capCachedAt) < capabilityCacheTTL {
			cached := *c.capCache
			c.capMu.Unlock()
			return cached, nil
		}
		c.capMu.Unlock()

		response, fetchErr := c.fetchCapabilityInventory(ctx)
		if fetchErr != nil {
			return Capabilities{}, fetchErr
		}
		c.capMu.Lock()
		c.capCache = &response
		c.capCachedAt = time.Now()
		c.capMu.Unlock()
		return response, nil
	})
	if err != nil {
		return Capabilities{}, err
	}
	return result.(Capabilities), nil
}

// fetchCapabilityInventory performs up to 3 bounded GETs (4s timeout each,
// 500ms then 1.5s backoff). 4xx responses other than 429 are deterministic and
// are returned without retry; transport errors and 5xx/429 become a
// retryable CapabilityProbeUnavailableError.
func (c *Client) fetchCapabilityInventory(ctx context.Context) (Capabilities, error) {
	var lastErr error
	for attempt := 0; attempt < capabilityProbeAttempts; attempt++ {
		if attempt > 0 {
			delay := capabilityProbeBackoff[min(attempt-1, len(capabilityProbeBackoff)-1)]
			timer := time.NewTimer(delay)
			select {
			case <-ctx.Done():
				timer.Stop()
				return Capabilities{}, &CapabilityProbeUnavailableError{Cause: ctx.Err()}
			case <-timer.C:
			}
		}
		probeCtx, cancel := context.WithTimeout(ctx, capabilityProbeTimeout)
		req, reqErr := http.NewRequestWithContext(probeCtx, http.MethodGet, c.BaseURL+"/api/v1/jobs/capabilities", nil)
		if reqErr != nil {
			cancel()
			return Capabilities{}, &CapabilityProbeUnavailableError{Cause: reqErr}
		}
		req.Header.Set("Authorization", "Bearer "+c.Token)
		resp, doErr := c.HTTP.Do(req)
		if doErr != nil {
			cancel()
			lastErr = doErr
			if ctx.Err() != nil {
				return Capabilities{}, &CapabilityProbeUnavailableError{Cause: ctx.Err()}
			}
			continue
		}
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		_ = resp.Body.Close()
		cancel()
		if readErr != nil {
			lastErr = readErr
			continue
		}
		if resp.StatusCode == http.StatusOK {
			var response Capabilities
			if err := json.Unmarshal(body, &response); err != nil {
				lastErr = fmt.Errorf("decode capability inventory: %w", err)
				continue
			}
			return response, nil
		}
		detail := strings.TrimSpace(string(body))
		if resp.StatusCode < 500 && resp.StatusCode != http.StatusTooManyRequests {
			return Capabilities{}, fmt.Errorf("read remote worker capability inventory: HTTP %d: %s", resp.StatusCode, detail)
		}
		lastErr = fmt.Errorf("HTTP %d: %s", resp.StatusCode, detail)
	}
	return Capabilities{}, &CapabilityProbeUnavailableError{Cause: fmt.Errorf("read remote worker capability inventory: %w", lastErr)}
}

// PrepareJob performs the Master's PREPARE phase and returns the full result
// envelope. It refuses an identity the Master reports as already terminal: a
// canceled preparation must never take a FINALIZE, so the caller gets a typed
// StaleJobError and replaces that identity instead of leasing it again.
