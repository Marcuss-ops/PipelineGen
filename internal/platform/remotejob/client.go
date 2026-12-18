// Package remotejob submits explicit final_job requests to the Master.
package remotejob

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/sync/singleflight"
)

type Client struct {
	BaseURL, Token string
	HTTP           *http.Client
	PollInterval   time.Duration
	// PollLongWait is the server-side wait requested on each status read
	// (`GET /api/v1/jobs/{id}?wait=25s`). A Master that supports long polling
	// answers on the first state change or at expiry, so an episode costs a
	// handful of requests instead of one every PollInterval. Zero disables it;
	// a Master that ignores the parameter or refuses it degrades to the plain
	// poll automatically.
	PollLongWait time.Duration
	PollTimeout  time.Duration

	// Capability inventory cache: 60s fresh TTL, stale-while-revalidate up to
	// 5 minutes on a transient transport fault, singleflight to collapse
	// concurrent misses into one HTTPS request.
	capMu       sync.Mutex
	capCache    *Capabilities
	capCachedAt time.Time
	capGroup    singleflight.Group
	// QueueTimeout bounds the Master's prefetch/dispatch phase using the
	// Master's creation time, including across resumed attaches. It applies
	// only to a BOUNDED attach: a wait-to-completion resume (budget <= 0) has
	// already handed the wait back once and waits the job out, so its prefetch
	// phase is bounded by the attach budget instead. Zero disables the rule.
	QueueTimeout time.Duration
	// casUnsupported latches once the Master answers 404/405/501 on the CAS
	// endpoints, so a prewarm burst does not repeat a doomed probe per batch.
	casUnsupported atomic.Bool
}

type Result struct {
	JobID             string
	Status            string
	DispatchStatus    string
	WorkerID          string
	ArtifactURL       string
	SHA256            string
	DeliveryStatus    string
	DriveFileID       string `json:"-"`
	ArtifactSizeBytes int64
	// Deliveries is the per-destination outcome of the job's delivery plan.
	// A job published to several channels reports one entry each, which is
	// what lets a caller retry the channel that failed instead of re-rendering
	// and re-publishing the channels that already succeeded.
	Deliveries []Delivery
	// Timing decomposes the wait on the Master clock. Zero fields mean the
	// Master did not report that phase (or the job never reached it); they are
	// never inferred from local wall time, because the render outlives any one
	// attempt and a local clock cannot prove where the time went.
	Timing Timing
}

// Delivery is one destination's state inside a job's delivery plan.
// ErrorCode/ErrorMessage are the only place a blocked channel explains WHY it
// did not publish, and RemoteURL is the platform URL of a published post.
type Delivery struct {
	DeliveryID    string
	DestinationID string
	PublicationID string
	Status        string
	RemoteID      string
	RemoteURL     string
	AttemptCount  int
	MaxAttempts   int
	ErrorCode     string
	ErrorMessage  string
	UpdatedAt     string
	CompletedAt   string
}

// Capabilities is the live runtime inventory returned by the Master.
type Capabilities struct {
	Capabilities []string `json:"capabilities"`
}

// WorkerTiming is the worker-side split of one remote render, relayed by the
// Master as `worker_timing` on GET /api/v1/jobs/{id}.
type WorkerTiming struct {
	LeasedAt          time.Time
	StartedAt         time.Time
	FinishedAt        time.Time
	Download          time.Duration
	Decode            time.Duration
	Compose           time.Duration
	Encode            time.Duration
	Mux               time.Duration
	Upload            time.Duration
	Frames            int64
	EncodeFPS         float64
	DownloadReported  bool
	DecodeReported    bool
	ComposeReported   bool
	EncodeReported    bool
	MuxReported       bool
	UploadReported    bool
	FramesReported    bool
	EncodeFPSReported bool
}

// Timing is what a final-job wait is actually made of:
//
//	queue      created_at → started_at   (waiting for a worker/lease)
//	execution  started_at → completed_at (the remote render itself)
//	wait       the local attach wall    (polling, resumption, transport)
//	poll lag   terminal observation − completed_at (poll interval, not render)
//
// Queue+execution are the Master's numbers; wait+poll lag are what the pipeline
// adds on top. The worker-internal split (download/decode/compose/encode/mux/
// upload) is not exposed by GET /api/v1/jobs/{id} and therefore stays a
// documented gap rather than a guessed number.
type Timing struct {
	CreatedAt   time.Time
	StartedAt   time.Time
	CompletedAt time.Time
	QueueWait   time.Duration
	Execution   time.Duration
	Wait        time.Duration
	PollLag     time.Duration
	Polls       int
	// Worker is the remote worker's own phase report, when the Master relays
	// it. It is the only way to see inside `execution_ms`: download, decode,
	// composition, encode, mux and upload all happen after the lease, so a
	// local clock cannot attribute them. Zero means "not reported".
	Worker WorkerTiming
}

type jobEnvelope struct {
	Job      json.RawMessage `json:"job"`
	ID       string          `json:"id"`
	JobID    string          `json:"job_id"`
	Status   string          `json:"status"`
	WorkerID string          `json:"worker_id"`
	Artifact json.RawMessage `json:"artifact"`
	Result   json.RawMessage `json:"result"`
	// The Master status API currently exposes these fields at the top level;
	// older deployments wrapped the same values in artifact/result.
	ArtifactURL       string `json:"artifact_url"`
	ArtifactSHA256    string `json:"sha256"`
	DeliveryStatus    string `json:"delivery_status"`
	DriveFileID       string `json:"drive_file_id"`
	ArtifactSizeBytes int64  `json:"artifact_size_bytes"`
	Error             string `json:"error"`
	// ErrorCode is the Master's STRUCTURED failure identity. The free-text
	// Error alone cannot distinguish a transient worker fault from a rejected
	// preparation, and guessing from prose is how a job that can never succeed
	// kept being polled. Absent on older Masters: classification then falls
	// back to the diagnostic token in Error.
	ErrorCode            string `json:"error_code"`
	DispatchStatus       string `json:"dispatch_status"`
	FinalizationStatus   string `json:"finalization_status"`
	RuntimeAssetsPending bool   `json:"runtime_assets_pending"`
	// Master-clock phase boundaries. GET /api/v1/jobs/{id} exposes created_at,
	// started_at and completed_at; a pre-only job keeps started_at null, which
	// is exactly why an unstarted phase must stay zero here.
	CreatedAt   string `json:"created_at"`
	StartedAt   string `json:"started_at"`
	CompletedAt string `json:"completed_at"`
	// WorkerTiming is relayed verbatim: the worker owns its phase names, and a
	// Master that has not implemented the report simply omits the key.
	WorkerTiming json.RawMessage   `json:"worker_timing"`
	Deliveries   []jobDeliveryWire `json:"deliveries"`
}

// jobDeliveryWire is the Master's per-destination delivery projection. Fields
// are optional on the wire because a pending destination has neither a remote
// identity nor an error yet.
type jobDeliveryWire struct {
	DeliveryID    string `json:"delivery_id"`
	DestinationID string `json:"destination_id"`
	PublicationID string `json:"publication_id"`
	Status        string `json:"status"`
	RemoteID      string `json:"remote_id"`
	RemoteURL     string `json:"remote_url"`
	AttemptCount  int    `json:"attempt_count"`
	MaxAttempts   int    `json:"max_attempts"`
	ErrorCode     string `json:"error_code"`
	ErrorMessage  string `json:"error_message"`
	UpdatedAt     string `json:"updated_at"`
	CompletedAt   string `json:"completed_at"`
}

// workerTimingWire is the on-the-wire worker report. Durations are integer
// milliseconds and times are RFC3339Nano, matching the Master contract.
type workerTimingWire struct {
	LeasedAt   string   `json:"leased_at"`
	StartedAt  string   `json:"started_at"`
	FinishedAt string   `json:"finished_at"`
	DownloadMS *int64   `json:"download_ms"`
	DecodeMS   *int64   `json:"decode_ms"`
	ComposeMS  *int64   `json:"compose_ms"`
	EncodeMS   *int64   `json:"encode_ms"`
	MuxMS      *int64   `json:"mux_ms"`
	UploadMS   *int64   `json:"upload_ms"`
	Frames     *int64   `json:"frames"`
	EncodeFPS  *float64 `json:"encode_fps"`
}

func New(baseURL, token string) *Client {
	return &Client{BaseURL: strings.TrimRight(strings.TrimSpace(baseURL), "/"), Token: strings.TrimSpace(token), HTTP: &http.Client{Timeout: 5 * time.Minute}, PollInterval: 3 * time.Second, PollLongWait: 25 * time.Second, PollTimeout: 2 * time.Hour}
}

func ReadTokenFile(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("read remote master credentials: %w", err)
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "export "))
		key, value, ok := strings.Cut(line, "=")
		if !ok || strings.TrimSpace(key) != "VELOX_M2M_SECRET" {
			continue
		}
		value = strings.Trim(strings.TrimSpace(value), "\"'")
		if value != "" {
			return value, nil
		}
	}
	return "", fmt.Errorf("remote master credentials file has no VELOX_M2M_SECRET")
}

// ErrJobNotCancellable reports that the Master refused a cancel because the
// job already reached a terminal state. The caller must re-read the status
// instead of treating the refusal as a transport failure: the render may have
// SUCCEEDED while the cancel was in flight.
var ErrJobNotCancellable = errors.New("remote job is not cancellable")

// HTTPStatusError is one non-2xx response that no more specific classifier
// owns. It preserves the historical "HTTP <code>: <body>" text while letting a
// caller branch on the status without parsing prose.
type HTTPStatusError struct {
	StatusCode int
	Body       string
	// RetryAfter is the server's Retry-After hint, already parsed. It is zero
	// when the header is absent or malformed; callers must apply their own
	// bounded fallback rather than treating zero as "retry immediately".
	RetryAfter time.Duration
}

func (e *HTTPStatusError) Error() string {
	if e == nil {
		return "remote request failed"
	}
	return fmt.Sprintf("HTTP %d: %s", e.StatusCode, e.Body)
}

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

func (c *Client) ready() error {
	if c == nil || c.HTTP == nil || c.BaseURL == "" || c.Token == "" {
		return fmt.Errorf("remote job client is not configured")
	}
	return nil
}

const (
	capabilityCacheTTL      = 60 * time.Second
	capabilityStaleMaxAge   = 5 * time.Minute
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

// readCapabilityInventory returns the cached capability inventory, refreshing
// it through singleflight when the 60s TTL expired. A transient transport
// fault reuses the stale inventory (up to 5 minutes old); a persistent one
// returns CapabilityProbeUnavailableError (retryable), never a deterministic
// capability-missing verdict.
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
		stale := c.capCache
		staleAt := c.capCachedAt
		c.capMu.Unlock()

		response, fetchErr := c.fetchCapabilityInventory(ctx)
		if fetchErr != nil {
			if stale != nil && time.Since(staleAt) < capabilityStaleMaxAge {
				log.Printf("WARN remotejob: using stale capability inventory (%s old): %v", time.Since(staleAt).Round(time.Second), fetchErr)
				return *stale, nil
			}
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
		probeCtx, cancel := context.WithTimeout(context.Background(), capabilityProbeTimeout)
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
func (c *Client) PrepareJob(ctx context.Context, pre map[string]any) (Result, error) {
	if err := c.ready(); err != nil {
		return Result{}, err
	}
	var prepared jobEnvelope
	// The PREPARE body already carries the stable attempt idempotency key
	// (`idempotency_key`). Forwarding it as the HTTP header lets the Master's
	// generic idempotency middleware dedup before parsing the payload, and it
	// makes a PREPARE with a key replay-safe: a response lost after creation is
	// retried and reconciles to the same job instead of creating a second one.
	headers := idempotencyHeaders(pre)
	if err := c.requestWithHeaders(ctx, http.MethodPost, "/api/v1/jobs/pre", pre, &prepared, http.StatusAccepted, headers); err != nil {
		return Result{}, fmt.Errorf("remote PREPARE: %w", err)
	}
	jobID := strings.TrimSpace(prepared.JobID)
	if jobID == "" {
		jobID = strings.TrimSpace(prepared.ID)
	}
	if jobID == "" {
		return Result{}, fmt.Errorf("remote PREPARE returned no job_id")
	}
	state := unwrap(prepared)
	status := strings.ToUpper(strings.TrimSpace(state.Status))
	if terminalJobStatus(status) {
		return Result{JobID: jobID, Status: status}, &StaleJobError{JobID: jobID, Status: status}
	}
	return Result{JobID: jobID, Status: state.Status}, nil
}

// Prepare performs the Master's PREPARE phase and returns the job it created.
//
// It is split out of Submit so a caller can persist the job id BEFORE waiting
// on it: the id is the only handle to a render that outlives this process, and
// while it lived inside one blocking call a crash mid-render lost the address
// of a job the Master kept running. It is the id-only projection of PrepareJob.
func (c *Client) Prepare(ctx context.Context, pre map[string]any) (string, error) {
	result, err := c.PrepareJob(ctx, pre)
	return result.JobID, err
}

// Finalize performs the Master's FINALIZE phase for an already prepared job.
// Idempotent-by-job-id on the caller's side: the phase names the job, so a
// retried FINALIZE addresses the same Master job instead of creating one.
//
// A Master refusal that names a stale identity (a lease held elsewhere, or a
// job already canceled) is classified as StaleJobError: replaying FINALIZE on
// that id can never succeed, so the caller must replace it rather than retry.
func (c *Client) Finalize(ctx context.Context, jobID string, finalize map[string]any) error {
	if err := c.ready(); err != nil {
		return err
	}
	if strings.TrimSpace(jobID) == "" {
		return fmt.Errorf("remote FINALIZE requires a job id")
	}
	if err := c.requestWithHeaders(ctx, http.MethodPost, "/api/v1/jobs/"+url.PathEscape(jobID)+"/finalize", finalize, nil, http.StatusAccepted, idempotencyHeaders(finalize)); err != nil {
		wrapped := fmt.Errorf("remote FINALIZE job %s: %w", jobID, err)
		if staleJobResponse(wrapped.Error()) {
			return &StaleJobError{JobID: jobID, Status: "LEASE_CONFLICT", Cause: wrapped}
		}
		return wrapped
	}
	return nil
}

// Poll reads the job's state ONCE, which is what makes the wait hand-off-able:
// one call is a decision point (done / failed / still running) instead of a
// loop that owns the caller's goroutine until the render finishes.
//
//   - terminal success -> (result, nil)
//   - terminal failure -> (result, error)
//   - still running    -> (result carrying the RAW status, ErrRemotePending)
func (c *Client) Poll(ctx context.Context, jobID string) (Result, error) {
	return c.poll(ctx, jobID, true)
}

// PollRender reads the job's RENDER state once, without waiting for its
// delivery plan. The Master reports SUCCEEDED as soon as the artifact exists
// and keeps uploading it to the requested destinations afterwards; a run that
// asked for an optional delivery must be able to take the artifact and leave,
// instead of holding its worker for an upload it does not depend on. Every
// other caller keeps the blocking contract through Poll.
func (c *Client) PollRender(ctx context.Context, jobID string) (Result, error) {
	return c.poll(ctx, jobID, false)
}

// errRemoteLongPollUnsupported marks a Master that refuses the wait parameter.
// The attach loop degrades to plain polling instead of failing the wait.
var errRemoteLongPollUnsupported = errors.New("remote status long-poll unsupported")

func (c *Client) poll(ctx context.Context, jobID string, awaitDelivery bool) (Result, error) {
	return c.pollWithWait(ctx, jobID, awaitDelivery, 0)
}

func (c *Client) pollWithWait(ctx context.Context, jobID string, awaitDelivery bool, wait time.Duration) (Result, error) {
	if err := c.ready(); err != nil {
		return Result{}, err
	}
	if strings.TrimSpace(jobID) == "" {
		return Result{}, fmt.Errorf("remote poll requires a job id")
	}
	path := "/api/v1/jobs/" + url.PathEscape(jobID)
	if wait > 0 {
		path += "?wait=" + url.QueryEscape(wait.Round(time.Second).String())
	}
	var state jobEnvelope
	var statusErr *HTTPStatusError
	if err := c.request(ctx, http.MethodGet, path, nil, &state, http.StatusOK); err != nil {
		if wait > 0 {
			if errors.As(err, &statusErr) && longPollRefused(statusErr.StatusCode) {
				return Result{JobID: jobID}, errRemoteLongPollUnsupported
			}
		}
		// A 404 is the Master saying this identity no longer exists. It must be
		// typed, not buried in prose: a consumer retrying the same id would poll
		// a missing job forever, and one treating it as transient would rotate
		// identities on a Master hiccup. The JobGoneError makes the answer
		// mechanical (VeloxEditiingg #47, step 4).
		if errors.As(err, &statusErr) && statusErr.StatusCode == http.StatusNotFound {
			return Result{JobID: jobID}, &JobGoneError{JobID: jobID, Cause: err}
		}
		return Result{JobID: jobID}, fmt.Errorf("poll remote job %s: %w", jobID, err)
	}
	state = unwrap(state)
	// A preparation that FAILED permanently must not be polled forever: the
	// Master reports RUNNING while the error names the definitive cause
	// (r-Kaufmann: WINDOW_EXTRADATA_IDENTITY_MISMATCH). This classification runs
	// BEFORE the stale-lease window below: a permanent plan defect that happens
	// to sit in the waiting-for-assets posture satisfies both predicates, and
	// letting the stale window win would rotate the attempt into resubmitting
	// the same plan — reproducing the exact rejection InvalidPlanError exists
	// to stop.
	if code, permanent := remotePermanentPreparationFailure(state); permanent {
		// A plan/prepare defect is terminal but NOT a stale identity: rotating
		// the attempt would resubmit the same plan and reproduce it exactly.
		return resultFrom(jobID, state), &InvalidPlanError{
			JobID: jobID, Status: state.Status, Code: code,
			Cause: fmt.Errorf("master preparation failed permanently (%s): %s", code, strings.TrimSpace(state.Error)),
		}
	}
	// The Master can leave a preparation job marked RUNNING while a window
	// preparation executor has failed and runtime assets are still pending.
	// That state cannot reach rendering by polling: this identity needs to be
	// replaced so the producer can submit a fresh preparation. The window is
	// narrow (explicit waiting-for-assets phase and a reported error) and it
	// applies the same transient-hint filter as the permanent classifier: a
	// recoverable error on an otherwise progressing render stays observable as
	// RUNNING and never rotates the identity.
	if strings.EqualFold(strings.TrimSpace(state.Status), "RUNNING") &&
		strings.EqualFold(strings.TrimSpace(state.DispatchStatus), "waiting_runtime_assets") &&
		strings.EqualFold(strings.TrimSpace(state.FinalizationStatus), "WAITING_PREPARATION") &&
		state.RuntimeAssetsPending && strings.TrimSpace(state.Error) != "" &&
		!remoteTransientPreparationError(state) {
		return resultFrom(jobID, state), &StaleJobError{
			JobID: jobID, Status: state.Status,
			Cause: fmt.Errorf("master preparation failed while runtime assets remain pending: %s", strings.TrimSpace(state.Error)),
		}
	}
	switch strings.ToUpper(strings.TrimSpace(state.Status)) {
	case "SUCCEEDED", "SUCCESS", "COMPLETED":
		state.Status = "SUCCEEDED"
		if awaitDelivery && deliveryPending(state.DeliveryStatus) {
			return resultFrom(jobID, state), fmt.Errorf("remote job %s is awaiting artifact delivery: %w", jobID, ErrRemotePending)
		}
		return resultFrom(jobID, state), nil
	case "FAILED", "CANCELED", "CANCELLED", "REJECTED":
		return resultFrom(jobID, state), fmt.Errorf("remote job %s ended %s: %s", jobID, state.Status, state.Error)
	}
	return resultFrom(jobID, state), fmt.Errorf("remote job %s is still %s: %w", jobID, state.Status, ErrRemotePending)
}

func deliveryPending(status string) bool {
	switch strings.ToUpper(strings.TrimSpace(status)) {
	case "PENDING", "RUNNING", "RETRY_WAIT", "VERIFYING", "PUBLISHING":
		return true
	default:
		return false
	}
}

// Attach waits for a job that was ALREADY submitted: the poll phase of the
// split, usable with no PREPARE/FINALIZE and therefore resumable from a job id
// alone.
//
// budget bounds the wait. budget <= 0 waits up to PollTimeout, which is what
// Submit has always done; a positive budget is the caller saying "hold my
// worker for at most this long, then give me the handle back". Expiry is NOT a
// failure: it returns the last observed Result plus ErrRemotePending, so the
// caller decides whether to yield, defer, or poll again.
func (c *Client) Attach(ctx context.Context, jobID string, budget time.Duration) (Result, error) {
	return c.attach(ctx, jobID, budget, true)
}

// AttachRender is Attach with the delivery plan off the wait: the job is done
// when the render reaches SUCCEEDED, whatever the Master's delivery is still
// doing. The deployment budgets (attach, queue) and the poll pacing stay
// identical, so an optional delivery cannot outlive its own render by more than
// one observation.
func (c *Client) AttachRender(ctx context.Context, jobID string, budget time.Duration) (Result, error) {
	return c.attach(ctx, jobID, budget, false)
}

func (c *Client) attach(ctx context.Context, jobID string, budget time.Duration, awaitDelivery bool) (Result, error) {
	if err := c.ready(); err != nil {
		return Result{}, err
	}
	if strings.TrimSpace(jobID) == "" {
		return Result{}, fmt.Errorf("remote attach requires a job id")
	}
	wait := budget
	if wait <= 0 {
		wait = c.PollTimeout
	}
	interval := c.PollInterval
	if interval <= 0 {
		interval = 3 * time.Second
	}
	longPoll := c.PollLongWait > 0
	deadlineAt := time.Now().Add(wait)
	deadline := time.NewTimer(wait)
	defer deadline.Stop()
	// The first observation is immediate; the gaps after it start short and back
	// off to the configured interval. A render that ends in seconds must not be
	// observed a whole interval later (that delay lands in poll_lag, not in the
	// render), and a 50 minute one must still not hammer the Master.
	next := interval / 8
	if next < 10*time.Millisecond {
		next = 10 * time.Millisecond
	}
	started := time.Now()
	polls := 0
	var last Result
	finish := func(result Result, err error) (Result, error) {
		result.Timing.Polls = polls
		result.Timing.Wait = nonNegative(time.Since(started))
		if !result.Timing.CompletedAt.IsZero() {
			// Poll lag is local observation minus the Master's own completion
			// time: it is the polling interval and transport, never render work.
			result.Timing.PollLag = nonNegative(time.Since(result.Timing.CompletedAt))
		}
		return result, err
	}
	for {
		pollWait := time.Duration(0)
		if longPoll {
			if remaining := time.Until(deadlineAt); remaining > 0 {
				pollWait = c.PollLongWait
				if pollWait > remaining {
					pollWait = remaining
				}
			}
		}
		callStarted := time.Now()
		result, err := c.pollWithWait(ctx, jobID, awaitDelivery, pollWait)
		polls++
		last = result
		if errors.Is(err, errRemoteLongPollUnsupported) {
			// The Master refuses the wait parameter: plain polling, same state.
			longPoll = false
			continue
		}
		if pollWait > 0 && errors.Is(err, ErrRemotePending) && time.Since(callStarted) < longPollImmediateReturn {
			// The Master answered immediately with the wait parameter: it ignores
			// it. Degrade once instead of hammering it with back-to-back reads.
			longPoll = false
		}
		if err == nil {
			return finish(result, nil)
		}
		if errors.Is(err, ErrRemoteTransient) {
			// A transient status endpoint failure says nothing about the render's
			// state. Keep the same durable job id and retry with the normal bounded
			// backoff until the attach budget or caller context expires.
			select {
			case <-ctx.Done():
				return finish(last, ctx.Err())
			case <-deadline.C:
				return finish(last, fmt.Errorf("remote job %s status unavailable after %s: %w", jobID, wait, ErrRemotePending))
			case <-time.After(next):
			}
			if next *= 2; next > interval {
				next = interval
			}
			continue
		}
		if !errors.Is(err, ErrRemotePending) {
			// Terminal failure or a transport fault: the wait is over either way.
			return finish(result, err)
		}
		// A job that has not begun rendering cannot finish, so a BOUNDED wait
		// must not spend the render budget on it. This is the r9 failure mode:
		// the Master kept the job PENDING for 46 minutes and then cancelled it,
		// and the local run held its worker for the whole time. The handle is
		// still returned, so the next attempt resumes the SAME Master job.
		//
		// The rule belongs to the first, bounded wait ONLY. A resume
		// (budget <= 0) is the caller saying "the wait was already handed back
		// once; wait this job out", and its prefetch phase is bounded by the
		// attach budget. Enforcing the queue budget there is the 2026-12-08 r4w
		// failure: the Master job was still prefetching, every retry re-read
		// the same old created_at and yielded in under a second, and the three
		// run attempts were spent in ~20 s on a render that never started.
		// docs/operations/job-debug-runbook.md owns the contract ("the run-level
		// hand-off contract", "placement and the queue budget").
		if budget > 0 && c.QueueTimeout > 0 &&
			(result.Timing.StartedAt.IsZero() || remoteJobStillPrefetching(result.DispatchStatus)) {
			queuedFor := time.Since(started)
			if !result.Timing.CreatedAt.IsZero() {
				// A per-attach timer resets on every local retry. Use the Master's
				// creation time when available so a job stuck before rendering
				// cannot stay pending across repeated bounded attaches.
				queuedFor = time.Since(result.Timing.CreatedAt)
			}
			if queuedFor < 0 {
				queuedFor = 0
			}
			if queuedFor > c.QueueTimeout {
				return finish(last, fmt.Errorf("remote job %s has not started rendering after %s (status %q, dispatch %q; queue budget): %w",
					jobID, queuedFor, last.Status, last.DispatchStatus, ErrRemotePending))
			}
		}
		// A QUEUED job cannot complete, so a long gap there costs nothing; a
		// STARTED one can finish at any moment, and every second after the start
		// is a second the observation trails the artifact. r75 measured 1,93 s of
		// poll_lag over 11 polls at a 3 s ceiling: bound the gap to one second
		// for the rest of the wait, which is the window where it is measurable.
		next = boundPollGap(next, result.Timing.StartedAt)
		if pollWait > 0 && longPoll {
			// The long poll already waited (up to pollWait) for this state; only
			// the remainder of the paced gap is left to sleep.
			if waited := time.Since(callStarted); waited < next {
				next -= waited
			} else {
				next = 0
			}
		}
		select {
		case <-ctx.Done():
			return finish(last, ctx.Err())
		case <-deadline.C:
			if budget <= 0 {
				return finish(last, fmt.Errorf("remote job %s exceeded poll timeout: %w", jobID, ErrRemotePending))
			}
			return finish(last, fmt.Errorf("remote job %s still %s after %s: %w", jobID, last.Status, wait, ErrRemotePending))
		case <-time.After(next):
		}
		if next *= 2; next > interval {
			next = interval
		}
	}
}

// longPollImmediateReturn is the threshold under which a pending answer to a
// long-poll request proves the server ignored the wait parameter.
const longPollImmediateReturn = 500 * time.Millisecond

// longPollRefused reports the HTTP statuses with which a Master that does not
// implement the wait parameter refuses the request. A 404 is NOT here: a
// missing job is a real terminal answer.
func longPollRefused(status int) bool {
	switch status {
	case http.StatusBadRequest, http.StatusMethodNotAllowed, http.StatusNotAcceptable,
		http.StatusUnprocessableEntity, http.StatusNotImplemented:
		return true
	default:
		return false
	}
}

// startedPollInterval bounds the poll gap once the Master reports a STARTED
// job. It is the whole of the observable poll_lag, so it is set from the
// measured cost of trailing a 13 s render by half an interval (r75: 1,93 s),
// not from a request-rate budget: a queued wait keeps the configured ceiling.
const startedPollInterval = time.Second

// boundPollGap applies that ceiling: a job the Master has not started yet keeps
// whatever gap the backoff has reached, and a started one is observed at least
// once per startedPollInterval. A configured interval below the ceiling is left
// alone, so a caller that asked for faster polls still gets them.
func boundPollGap(next time.Duration, startedAt time.Time) time.Duration {
	if startedAt.IsZero() || next <= startedPollInterval {
		return next
	}
	return startedPollInterval
}

// nonNegative clamps a local delta so a Master clock ahead of this host cannot
// produce a negative phase duration.
func nonNegative(d time.Duration) time.Duration {
	if d < 0 {
		return 0
	}
	return d
}

// WaitTerminal waits for a job with the client's full poll timeout.
func (c *Client) WaitTerminal(ctx context.Context, jobID string) (Result, error) {
	return c.Attach(ctx, jobID, 0)
}

// Submit performs the Master's PREPARE → FINALIZE handoff and polls the job.
// It is the composition of Prepare, Finalize and WaitTerminal — the split is
// additive: every existing caller keeps the blocking contract it was written
// against, while a caller that needs to yield uses the phases directly.
func (c *Client) Submit(ctx context.Context, pre, finalize map[string]any) (Result, error) {
	jobID, err := c.Prepare(ctx, pre)
	if err != nil {
		return Result{}, err
	}
	if err := c.Finalize(ctx, jobID, finalize); err != nil {
		return Result{JobID: jobID}, err
	}
	return c.WaitTerminal(ctx, jobID)
}

func (c *Client) request(ctx context.Context, method, path string, body any, out any, wantStatus int) error {
	return c.requestWithHeaders(ctx, method, path, body, out, wantStatus, nil)
}

// idempotencyHeaders extracts the body's stable idempotency key, when present,
// and projects it onto the request header the Master's idempotency middleware
// reads. A body without a key stays a plain request.
func idempotencyHeaders(body any) map[string]string {
	const header = "Idempotency-Key"
	switch payload := body.(type) {
	case map[string]any:
		if key, ok := payload["idempotency_key"].(string); ok && strings.TrimSpace(key) != "" {
			return map[string]string{header: strings.TrimSpace(key)}
		}
	case interface{ HeaderIdempotencyKey() string }:
		if key := strings.TrimSpace(payload.HeaderIdempotencyKey()); key != "" {
			return map[string]string{header: key}
		}
	}
	return nil
}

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
