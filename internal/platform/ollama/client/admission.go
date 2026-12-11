package client

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	logger "github.com/Marcuss-ops/PipelineGen/internal/platform/logging"

	"github.com/Marcuss-ops/PipelineGen/internal/platform/config"
	"go.uber.org/zap"
)

// Ollama runs a bounded number of requests against the resident model
// (OLLAMA_NUM_PARALLEL, 3 on this host). Everything that overshoots that
// ceiling does not run faster: it queues INSIDE the server, and because the
// queue is FIFO, the client-side pools that queued first make every later pool
// wait for them. Measured on the translation path: with translation, cue and
// NLP fan-outs each sized independently, `work/wall` collapsed towards 1.0 and
// the pools serialized against each other.
//
// The pools cannot see each other — they are built by different wiring bundles
// and never share a semaphore. The one place they all funnel through is the
// Ollama client, so the budget lives here: one limiter per Ollama endpoint,
// shared by every client instance pointing at it (the LLM client, the stock
// enrichment client, the creator client, ...). Each pool keeps its own width
// (that is a scheduling choice about its own work); this is the hard ceiling on
// requests actually outstanding against the server.
// ErrAdmissionCanceled reports that a request never reached the model because
// the shared in-flight budget stayed saturated until its context died. It is
// deliberately a QUEUE fact, not a model verdict: the caller retries it as a
// deadline, and the model's circuit breaker must not count it (an endpoint
// under load would otherwise open its own breaker and turn saturation into
// "all models skipped by circuit breaker" — the r24-r26 cascade).
var ErrAdmissionCanceled = errors.New("ollama admission wait cancelled")

const (
	// DefaultMaxInFlightRequests mirrors the certified OLLAMA_NUM_PARALLEL.
	// It is only a fallback: the value is resolved from the environment when
	// the operator tells us what the server was started with.
	DefaultMaxInFlightRequests = 3

	// maxAdmissionLimit bounds an operator override so a typo cannot turn the
	// budget into "unbounded" (which is the bug this code exists to prevent).
	maxAdmissionLimit = 64

	// admissionLimitEnvVar is the explicit operator knob.
	admissionLimitEnvVar = "VELOX_OLLAMA_MAX_INFLIGHT"

	// serverParallelEnvVar is the server-side knob (systemd drop-in for
	// ollama.service). Reading it keeps the client aligned with the server
	// without a second place to edit.
	serverParallelEnvVar = "OLLAMA_NUM_PARALLEL"

	// defaultAdmissionWaitTimeout bounds the QUEUE wait (the shared in-flight
	// budget), not the generation. Before this, a saturated endpoint consumed
	// the same three-minute budget as inference, so a scene could be killed for
	// waiting in line while the model was healthy. Zero disables the bound.
	defaultAdmissionWaitTimeout = 60 * time.Second

	admissionWaitEnvVar = "VELOX_OLLAMA_ADMISSION_TIMEOUT"
)

// admissionWaitTimeout is the explicit queue-wait budget. It is deliberately
// separate from the generation deadline: queuing and inference are different
// failures with different remedies (add capacity vs. change the model/prompt).
func admissionWaitTimeout() time.Duration {
	raw := strings.TrimSpace(os.Getenv(admissionWaitEnvVar))
	if raw == "" {
		return defaultAdmissionWaitTimeout
	}
	parsed, err := time.ParseDuration(raw)
	if err != nil || parsed < 0 {
		return defaultAdmissionWaitTimeout
	}
	return parsed
}

// AdmissionStats is a snapshot of one endpoint's admission limiter. Peak and
// Deferred are the evidence that the budget is actually binding: Peak must
// never exceed Limit.
type AdmissionStats struct {
	Endpoint string `json:"endpoint"`
	Limit    int    `json:"limit"`
	InFlight int64  `json:"in_flight"`
	Peak     int64  `json:"peak"`
	Deferred int64  `json:"deferred"`
	Granted  int64  `json:"granted"`
}

// ollamaAdmission is the shared limiter for one Ollama endpoint.
type ollamaAdmission struct {
	endpoint string
	limit    int

	// mu/cond implement the priority queue. A foreground request is granted
	// before any background request that is already waiting; background can
	// still use a free slot while a foreground request is merely running.
	mu                sync.Mutex
	cond              *sync.Cond
	inFlight          int
	foregroundWaiting int

	current        atomic.Int64
	inFlightAtomic atomic.Int64
	peak           atomic.Int64
	deferred       atomic.Int64
	granted        atomic.Int64
	observer       atomic.Pointer[admissionObserverBox]
}

// admissionLimiters is keyed by normalized endpoint so two Client instances
// built by different wiring bundles for the same Ollama URL share one budget.
var (
	admissionMu       sync.Mutex
	admissionLimiters = map[string]*ollamaAdmission{}
)

// normalizeOllamaEndpoint makes the limiter key insensitive to the trailing
// slash and host casing that appear across config files.
func normalizeOllamaEndpoint(baseURL string) string {
	normalized := strings.TrimSpace(baseURL)
	normalized = strings.TrimRight(normalized, "/")
	if normalized == "" {
		return config.LoopbackBaseURL(11434)
	}
	return strings.ToLower(normalized)
}

// String returns the limiter's normalized endpoint.
func (a *ollamaAdmission) String() string {
	if a == nil {
		return ""
	}
	return a.endpoint
}

// Limit returns the configured maximum number of in-flight requests.
func (a *ollamaAdmission) Limit() int {
	if a == nil {
		return 0
	}
	return a.limit
}

// stats snapshots the limiter counters.
func (a *ollamaAdmission) stats() AdmissionStats {
	if a == nil {
		return AdmissionStats{}
	}
	return AdmissionStats{
		Endpoint: a.endpoint,
		Limit:    a.limit,
		InFlight: a.inFlightAtomic.Load(),
		Peak:     a.peak.Load(),
		Deferred: a.deferred.Load(),
		Granted:  a.granted.Load(),
	}
}

// recordPeak publishes the running high-water mark of concurrent requests.
func (a *ollamaAdmission) recordPeak(value int64) {
	for {
		peak := a.peak.Load()
		if value <= peak {
			return
		}
		if a.peak.CompareAndSwap(peak, value) {
			return
		}
	}
}

// RequestPriority classifies one model request. The zero value is
// foreground: every existing call site keeps its current behaviour unless it
// explicitly marks itself as background maintenance (translations, autotag,
// enrichment).
type RequestPriority int

const (
	PriorityForeground RequestPriority = iota
	PriorityBackground
)

type priorityContextKey struct{}

// WithBackgroundPriority marks work that must yield to a foreground
// production. The marker travels in the context, so no call signature and no
// second queue is needed.
func WithBackgroundPriority(ctx context.Context) context.Context {
	if ctx == nil {
		return context.Background()
	}
	return context.WithValue(ctx, priorityContextKey{}, PriorityBackground)
}

// WithForegroundPriority is the explicit override for a foreground lane that
// inherited a background context (for example a request resumed by an
// operator).
func WithForegroundPriority(ctx context.Context) context.Context {
	if ctx == nil {
		return context.Background()
	}
	return context.WithValue(ctx, priorityContextKey{}, PriorityForeground)
}

func requestPriority(ctx context.Context) RequestPriority {
	if ctx == nil {
		return PriorityForeground
	}
	if priority, ok := ctx.Value(priorityContextKey{}).(RequestPriority); ok {
		return priority
	}
	return PriorityForeground
}

// acquire takes one slot, blocking until the server has room. The returned
// flag reports whether the caller had to queue for its slot. It is
// cancellation-aware: a pool that is shutting down must not hold the budget
// hostage.
//
// Foreground priority is STRICT: while at least one foreground request is
// waiting, no background request may take a slot, even if one is free. This is
// the fix for the measured 30.7s Ollama queue on 35 asset.text.materialize
// translations while a script production was active.
func (a *ollamaAdmission) acquire(ctx context.Context, priority RequestPriority) (bool, error) {
	if a == nil {
		return false, nil
	}

	a.mu.Lock()
	if a.cond == nil {
		a.cond = sync.NewCond(&a.mu)
	}
	foreground := priority == PriorityForeground
	if foreground {
		a.foregroundWaiting++
	}
	// The cleanup runs with a.mu held (registered last, so it runs first).
	defer func() {
		if foreground {
			a.foregroundWaiting--
		}
		a.cond.Broadcast()
		a.mu.Unlock()
	}()
	stop := context.AfterFunc(ctx, func() {
		a.mu.Lock()
		a.cond.Broadcast()
		a.mu.Unlock()
	})
	defer stop()

	canRun := func() bool {
		if a.inFlight >= a.limit {
			return false
		}
		if !foreground && a.foregroundWaiting > 0 {
			return false
		}
		return true
	}
	waited := !canRun()
	if waited {
		a.deferred.Add(1)
	}
	for !canRun() {
		if err := ctx.Err(); err != nil {
			return false, fmt.Errorf("%w: %w", ErrAdmissionCanceled, err)
		}
		a.cond.Wait()
	}

	a.inFlight++
	a.current.Store(int64(a.inFlight))
	a.inFlightAtomic.Store(int64(a.inFlight))
	inFlight := a.inFlightAtomic.Load()
	a.recordPeak(inFlight)
	a.granted.Add(1)
	if waited {
		a.notifyAdmissionDeferred()
	}
	a.notifyAdmissionChanged()
	return waited, nil
}

// release returns the slot taken by acquire. Safe on a limiter that never
// granted one (zero-value clients built by tests), so callers can defer it
// unconditionally.
func (a *ollamaAdmission) release() {
	if a == nil {
		return
	}
	a.mu.Lock()
	if a.inFlight > 0 {
		a.inFlight--
	}
	a.current.Store(int64(a.inFlight))
	a.inFlightAtomic.Store(int64(a.inFlight))
	if a.cond != nil {
		a.cond.Broadcast()
	}
	a.mu.Unlock()
	a.notifyAdmissionChanged()
}

// resolveAdmissionLimit reads the operator override, then the server-side
// knob, then falls back to the certified default.
func resolveAdmissionLimit() int {
	if limit, ok := positiveIntFromEnv(admissionLimitEnvVar); ok {
		return limit
	}
	if limit, ok := positiveIntFromEnv(serverParallelEnvVar); ok {
		return limit
	}
	return DefaultMaxInFlightRequests
}

// positiveIntFromEnv parses a positive integer, clamped to a sane maximum.
// Zero, negative and unparsable values are rejected rather than silently
// meaning "unbounded" or "serialize everything".
func positiveIntFromEnv(name string) (int, bool) {
	raw := strings.TrimSpace(os.Getenv(name))
	if raw == "" {
		return 0, false
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value <= 0 {
		return 0, false
	}
	if value > maxAdmissionLimit {
		value = maxAdmissionLimit
	}
	return value, true
}

// admissionFor returns the process-wide limiter for an Ollama endpoint,
// creating it on first use. The limit is resolved at creation time from the
// environment, which is stable for the process lifetime.
func admissionFor(baseURL string) *ollamaAdmission {
	endpoint := normalizeOllamaEndpoint(baseURL)

	admissionMu.Lock()
	defer admissionMu.Unlock()

	if existing, ok := admissionLimiters[endpoint]; ok {
		return existing
	}

	limit := resolveAdmissionLimit()
	limiter := &ollamaAdmission{
		endpoint: endpoint,
		limit:    limit,
	}
	limiter.cond = sync.NewCond(&limiter.mu)
	admissionLimiters[endpoint] = limiter
	return limiter
}

// acquireOllamaSlot takes one unit of the endpoint's in-flight budget. It is a
// no-op for the vLLM/NVIDIA backends, which own their own batching and live on
// a different endpoint.
func (c *Client) acquireOllamaSlot(ctx context.Context) error {
	if c == nil || c.admission == nil {
		return nil
	}
	if c.useVLLM || c.useNvidiaForLLM {
		return nil
	}
	waited, err := c.admission.acquire(ctx, requestPriority(ctx))
	if err != nil {
		if errors.Is(err, ErrAdmissionCanceled) {
			logger.Warn("ollama admission budget saturated until the request deadline — request never reached the model",
				zap.Int("limit", c.admission.Limit()),
				zap.Int64("deferred_total", c.admission.stats().Deferred),
				zap.Error(err))
		}
		return err
	}
	if waited {
		// One line per queued request, at debug level: this is the trace that
		// shows a pool was throttled by the shared budget instead of by its own
		// width.
		stats := c.admission.stats()
		logger.Debug("ollama admission budget saturated, request queued",
			zap.String("endpoint", stats.Endpoint),
			zap.Int("limit", stats.Limit),
			zap.Int64("deferred_total", stats.Deferred),
		)
	}
	return nil
}

// releaseOllamaSlot returns the unit taken by acquireOllamaSlot.
func (c *Client) releaseOllamaSlot() {
	if c == nil || c.admission == nil {
		return
	}
	if c.useVLLM || c.useNvidiaForLLM {
		return
	}
	c.admission.release()
}

// AdmissionStats reports this client's endpoint budget. It is the diagnostic
// that answers "was the server the bottleneck?" without guessing: Peak is the
// highest number of requests ever outstanding, Deferred counts the calls that
// had to queue for a slot.
func (c *Client) AdmissionStats() AdmissionStats {
	if c == nil || c.admission == nil {
		return AdmissionStats{}
	}
	return c.admission.stats()
}

// AdmissionLimit returns the resolved in-flight ceiling for this client's
// endpoint (0 when the client has no budget, e.g. a zero-value Client).
func (c *Client) AdmissionLimit() int {
	if c == nil || c.admission == nil {
		return 0
	}
	return c.admission.Limit()
}
