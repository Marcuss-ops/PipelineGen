// Package app — voiceover rate-limit adapters (FASE 8 VO-OPERATIONAL-READINESS, July 2026).
//
// Three thin adapter wrappers that add bounded concurrency (per-owner-fair
// semaphore), per-call timeouts (context.WithTimeout), and Drive-upload
// retry (pkg/retry.Do) to the voiceover pipeline. Each adapter satisfies
// exactly one voiceover port (Pattern 0) so the composition root can
// swap the rate-limited version in-place without the voiceover package
// knowing about concurrency.
//
// Adapter topology:
//
//	rateLimitedTTSProvider   wraps voiceover.TTSProvider
//	rateLimitedPublisher     wraps voiceover.VoiceoverPublisher
//
// rateLimitedTranslator was DELETED from this file on 2026-09-20: it had no
// construction site anywhere in the tree. Removing it changes no runtime
// behaviour, because the canonical path already passes the un-wrapped
// translation.NewOllamaTranslator to translation.TranslationPort; what it does
// remove is the illusion that translation calls are semaphore-bounded and
// per-call-timeout-bounded. If that protection is wanted, it has to be wired as
// a real injection site next to the TTS and publisher adapters above, not kept
// as a satisfied-looking port implementation that nothing constructs.
//
// Gate acquire happens BEFORE timeout-derivation so the per-call timeout
// budget covers execution only, and the wait itself is recorded as a typed
// WaitSemaphore interval on the bound run (kernel/observability). That keeps
// the timeout budget predictable AND keeps the queue wait out of the call's
// work time: a task that queues for 4 minutes still gets its full 2-minute TTS
// timeout once it acquires the slot, and the 4 minutes appear as blocked time
// instead of an inflated inference/upload duration. Cancellation while queued
// returns ctx.Err() without holding a slot.
//
// godlike/06 SSOT: each adapter is the SOLE owner of its semaphore and
// its timeout/retry policy. The composition root (build_bundles_voiceover.go)
// constructs them and injects them into the voiceover.Service.
// godlike/07 minimum-blast-radius: zero changes to the voiceover package.
package voiceover

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"time"

	"go.uber.org/zap"

	voiceover "github.com/Marcuss-ops/PipelineGen/internal/capabilities/voiceover/service"
	kernobs "github.com/Marcuss-ops/PipelineGen/internal/kernel/observability"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/config"
	"github.com/Marcuss-ops/PipelineGen/pkg/concurrent"
	"github.com/Marcuss-ops/PipelineGen/pkg/retry"
)

// ── retryableTTSProvider (FASE 6, July 2026) ──────────────────────────────

// retryableTTSProvider wraps a voiceover.TTSProvider with exponential-backoff
// retry (pkg/retry.Do) and a circuit breaker that opens after N consecutive
// failures, rejecting calls for a cooldown period.
//
// Circuit breaker states:
//
//	closed   – normal operation; calls pass through to inner.
//	open     – threshold exceeded; calls are rejected immediately with
//	           ErrTTSCircuitBreakerOpen until the cooldown expires.
//	half-open – cooldown expired; the NEXT call probes the inner provider.
//	           If it succeeds → closed (counter reset). If it fails →
//	           open again (cooldown restarts).
//
// Concurrency: atomic.Int64 for the failure counter + atomic.Int64 for the
// opened-at timestamp. No mutex — the circuit breaker tolerates transient
// over-count (a few extra failures past the threshold) because the cooldown
// timer is the authoritative gate.
//
// Compile-time assertion: satisfies TTSProvider.
var _ voiceover.TTSProvider = (*retryableTTSProvider)(nil)

var (
	// ErrTTSCircuitBreakerOpen is returned when the circuit breaker is
	// open and the cooldown has not yet expired.
	ErrTTSCircuitBreakerOpen = fmt.Errorf("voiceover TTS circuit breaker is open")
)

// ttsCircuitBreakerOpenError carries the REMAINING cooldown of an open breaker
// and satisfies pkg/retry.RetryAfterError. Without it a scene retried 3 times
// with 250ms → 500ms backoff inside a 30s cooldown burned every attempt in
// under a second and failed permanently — the retry could never observe the
// half-open probe it was waiting for.
//
// It unwraps to ErrTTSCircuitBreakerOpen so errors.Is keep working for callers
// that only need to know the class of the failure.
type ttsCircuitBreakerOpenError struct{ remaining time.Duration }

func (e *ttsCircuitBreakerOpenError) Error() string {
	return fmt.Sprintf("%s (retry after %s)", ErrTTSCircuitBreakerOpen, e.remaining)
}

func (e *ttsCircuitBreakerOpenError) Unwrap() error { return ErrTTSCircuitBreakerOpen }

// RetryAfterDuration is the pkg/retry contract: a non-negative wait before the
// next attempt. The retry loop takes max(computed backoff, this value).
func (e *ttsCircuitBreakerOpenError) RetryAfterDuration() time.Duration {
	if e.remaining < 0 {
		return 0
	}
	return e.remaining
}

// TTSPermanentLanguageMismatchError is the typed outcome of a provider 422
// caused by a text/voice/language mismatch (RJ-15). It carries the actual
// number of provider calls, the envelope language and the chosen voice so the
// runner can refuse an identical restart instead of classifying one bad scene
// as an infrastructure outage.
type TTSPermanentLanguageMismatchError struct {
	Filename string
	Language string
	Voice    string
	Attempts int
	Cause    error
}

func (e *TTSPermanentLanguageMismatchError) Error() string {
	return fmt.Sprintf("TTS language/voice mismatch: filename=%s language=%s voice=%s attempts=%d: %v",
		e.Filename, e.Language, e.Voice, e.Attempts, e.Cause)
}

func (e *TTSPermanentLanguageMismatchError) Unwrap() error { return e.Cause }

// isPermanentTTSContentError recognizes a provider refusal that cannot change
// on retry with the same text and voice. It is deliberately string-based at
// this seam: the provider is an external port and does not export a typed 422.
func isPermanentTTSContentError(err error) bool {
	if err == nil {
		return false
	}
	return strings.Contains(strings.ToLower(err.Error()), "synthesize returned 422:")
}

type retryableTTSProvider struct {
	inner voiceover.TTSProvider

	// Retry config.
	maxRetries  int
	initialWait time.Duration

	// Circuit breaker config.
	cbThreshold int           // consecutive failures before opening
	cbCooldown  time.Duration // how long the breaker stays open

	// Circuit breaker state (atomic, lock-free).
	consecutiveFailures atomic.Int64
	openedAt            atomic.Int64 // unix nano timestamp; 0 = closed

	log *zap.Logger
}

func NewRetryableTTSProvider(inner voiceover.TTSProvider, vcfg config.VoiceoverConcurrencyConfig, log *zap.Logger) *retryableTTSProvider {
	maxRetries := vcfg.TTSMaxRetries
	if maxRetries < 1 {
		maxRetries = 3
	}
	initialWait := time.Duration(vcfg.TTSRetryBackoffMs) * time.Millisecond
	if initialWait <= 0 {
		initialWait = 2 * time.Second
	}
	cbThreshold := vcfg.TTSCircuitBreakerThreshold
	if cbThreshold < 1 {
		cbThreshold = 5
	}
	cbCooldown := time.Duration(vcfg.TTSCircuitBreakerCooldownMs) * time.Millisecond
	if cbCooldown <= 0 {
		cbCooldown = 30 * time.Second
	}
	return &retryableTTSProvider{
		inner:       inner,
		maxRetries:  maxRetries,
		initialWait: initialWait,
		cbThreshold: cbThreshold,
		cbCooldown:  cbCooldown,
		log:         log,
	}
}

func (r *retryableTTSProvider) Synthesize(ctx context.Context, input voiceover.TTSInput) (voiceover.TTSOutput, error) {
	// Circuit breaker gate: if open and cooldown not expired, reject immediately.
	if opened := r.openedAt.Load(); opened != 0 {
		if elapsed := time.Since(time.Unix(0, opened)); elapsed < r.cbCooldown {
			remaining := r.cbCooldown - elapsed
			r.log.Warn("voiceover TTS circuit breaker open — rejecting call",
				zap.Duration("elapsed", elapsed),
				zap.Duration("cooldown", r.cbCooldown),
				zap.Int64("remaining_ms", remaining.Milliseconds()),
			)
			return voiceover.TTSOutput{}, &ttsCircuitBreakerOpenError{remaining: remaining}
		}
		// Cooldown expired → half-open: allow one probe call.
		r.log.Info("voiceover TTS circuit breaker half-open — probing")
	}

	// Retry loop with exponential backoff. Count the calls actually made: the
	// historical wrapper printed the configured maximum even when retry.Do
	// stopped after a permanent 422 (RJ-15).
	var out voiceover.TTSOutput
	actualCalls := 0
	err := retry.Do(ctx, func() error {
		actualCalls++
		var attemptErr error
		out, attemptErr = r.inner.Synthesize(ctx, input)
		if attemptErr != nil && !isPermanentTTSContentError(attemptErr) && retry.IsTransient(attemptErr) && actualCalls < r.maxRetries {
			r.log.Warn("voiceover TTS synthesis attempt failed (will retry)",
				zap.String("filename", input.Filename),
				zap.Int("actual_attempt", actualCalls),
				zap.Error(attemptErr),
			)
		}
		return attemptErr
	}, retry.Options{
		MaxAttempts:    r.maxRetries,
		InitialBackoff: r.initialWait,
		MaxBackoff:     10 * time.Second,
		BackoffFactor:  2.0,
		IsRetryable: func(err error) bool {
			// A 422 language/voice mismatch is permanent for this text: do not
			// spend the remaining attempts on an identical request (RJ-15).
			return !isPermanentTTSContentError(err) && retry.IsTransient(err)
		},
	})

	if err != nil {
		// Keep the typed failure available to the runner while preserving the
		// historical error text that dashboards and existing tests match on.
		wrapped := err
		if isPermanentTTSContentError(err) {
			wrapped = &TTSPermanentLanguageMismatchError{
				Filename: input.Filename,
				Language: string(input.Language),
				Voice:    input.Voice,
				Attempts: actualCalls,
				Cause:    err,
			}
		}
		if !countsTowardTTSCircuitBreaker(err) {
			r.log.Warn("voiceover TTS failure excluded from circuit breaker",
				zap.String("filename", input.Filename),
				zap.Int("actual_attempts", actualCalls),
				zap.Error(err),
			)
			return voiceover.TTSOutput{}, fmt.Errorf("retryableTTSProvider.Synthesize: all %d attempts failed (configured max %d): %w", actualCalls, r.maxRetries, wrapped)
		}
		// All retries exhausted — increment circuit breaker counter.
		failures := r.consecutiveFailures.Add(1)
		r.log.Warn("voiceover TTS synthesis failed after all retries",
			zap.Int("max_retries", r.maxRetries),
			zap.Int64("consecutive_failures", failures),
			zap.Error(err),
		)
		if failures >= int64(r.cbThreshold) {
			// Open (or re-open) the circuit breaker. Store
			// (not CompareAndSwap) because openedAt may already
			// be non-zero from a prior open (half-open → open
			// transition). CAS would silently fail when openedAt
			// is non-zero, leaving the circuit stuck half-open
			// forever. Store unconditionally resets the cooldown
			// timer correctly for both closed→open and
			// half-open→open transitions.
			prev := r.openedAt.Swap(time.Now().UnixNano())
			if prev == 0 {
				r.log.Error("voiceover TTS circuit breaker OPEN",
					zap.Int64("consecutive_failures", failures),
					zap.Duration("cooldown", r.cbCooldown),
				)
			} else {
				r.log.Error("voiceover TTS circuit breaker remains OPEN after probe failure",
					zap.Int64("consecutive_failures", failures),
					zap.Duration("cooldown", r.cbCooldown),
				)
			}
		}
		return voiceover.TTSOutput{}, fmt.Errorf("retryableTTSProvider.Synthesize: all %d attempts failed (configured max %d): %w", actualCalls, r.maxRetries, wrapped)
	}

	// Success — reset circuit breaker state.
	r.consecutiveFailures.Store(0)
	if r.openedAt.Swap(0) != 0 {
		r.log.Info("voiceover TTS circuit breaker closed (probe succeeded)")
	}
	return out, nil
}

// countsTowardTTSCircuitBreaker excludes failures that say nothing about
// provider health. Cancellation and local timeouts commonly come from sibling
// chunks or scene deadlines; a 422 language-gate response is specific to the
// submitted text/voice pair. Counting these globally lets one bad chunk open
// the breaker for unrelated scenes.
func countsTowardTTSCircuitBreaker(err error) bool {
	if err == nil || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, ErrTTSCircuitBreakerOpen) {
		return false
	}
	return !strings.Contains(strings.ToLower(err.Error()), "synthesize returned 422:")
}

// ── rateLimitedTTSProvider ────────────────────────────────────────────────

// maxTTSProviderSlots is the measured ceiling of the provider gate. The
// 2026-10-29 sentence-chunk benchmark (120 chunks, 20-scene shape, live Edge
// bridge) measured 10.765 s wall at 12 concurrent and 5.465 s at 24, with
// p50 ~1.0 s and zero errors: throughput scales linearly through 24. The
// former 16-slot clamp silently ignored a configured
// voiceover.max_concurrent_tts of 24, so the declared width never reached
// the bridge.
const maxTTSProviderSlots = 24

// ttsLocalWorkAllowance keeps local post-processing OUT of the provider
// admission decision. The outer gate in this file spans the whole
// Generate call (stream + MD5/duration probe + loudness). The network bound is
// owned by audioasset.Processor.requestSlots; without this allowance a 24-slot
// gate also reserved slots for local ffmpeg work, so the streaming pool was
// effectively 24 minus the local workers and the measured TTS stage stayed at
// ~21 s. The allowance matches DefaultTTSPostprocessConcurrency: 24 network
// streams + 12 local workers can be in flight, while the processor still
// admits exactly 24 HTTP requests.
const ttsLocalWorkAllowance = 12

// rateLimitedTTSProvider wraps a voiceover.TTSProvider with a bounded
// concurrency gate and per-call timeout. The configured provider width is
// clamped to [1, maxTTSProviderSlots]; ttsLocalWorkAllowance is added on top
// so local post-processing can overlap the network stream. Zero or negative
// values default to 1 network slot.
//
// The gate is a per-owner-FAIR semaphore, and the time spent waiting on it is
// recorded as a WaitSemaphore interval on the bound run: a job whose scenes
// queue behind another job's synthesis now sees the queue wait as blocked time
// instead of an inflated TTS work time (2026-09-28: the shared gate was
// invisible in the timing report).
//
// Compile-time assertion: the adapter satisfies the TTSProvider port.
var _ voiceover.TTSProvider = (*rateLimitedTTSProvider)(nil)

type rateLimitedTTSProvider struct {
	inner   voiceover.TTSProvider
	sem     *concurrent.FairSemaphore
	timeout time.Duration
	log     *zap.Logger
}

func NewRateLimitedTTSProvider(inner voiceover.TTSProvider, vcfg config.VoiceoverConcurrencyConfig, log *zap.Logger) *rateLimitedTTSProvider {
	_ = log // reserved for future timeout/queue-wait observability
	cap := vcfg.MaxConcurrentTTS
	if cap < 1 {
		cap = 1
	}
	if cap > maxTTSProviderSlots {
		cap = maxTTSProviderSlots
	}
	// The gate spans the whole Generate call, including the local
	// post-processing that now runs outside the processor's network slots.
	// Reserve the network width plus the local allowance so local work never
	// consumes a streaming slot; the HTTP request bound stays
	// maxTTSProviderSlots inside audioasset.Processor.
	cap += ttsLocalWorkAllowance
	timeout := time.Duration(vcfg.TTSTimeoutSec) * time.Second
	if timeout <= 0 {
		timeout = 120 * time.Second
	}
	return &rateLimitedTTSProvider{
		inner:   inner,
		sem:     concurrent.NewFairSemaphore(cap),
		timeout: timeout,
		log:     log,
	}
}

func (r *rateLimitedTTSProvider) Synthesize(ctx context.Context, input voiceover.TTSInput) (voiceover.TTSOutput, error) {
	release, err := kernobs.AcquireFairSlot(ctx, r.sem, kernobs.WaitOwner(ctx), kernobs.ComponentTTS, kernobs.WaitSemaphore)
	if err != nil {
		return voiceover.TTSOutput{}, err
	}
	defer release()
	timedCtx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()
	return r.inner.Synthesize(timedCtx, input)
}

// NewDriveUploadGate builds the Drive-upload gate a process shares across every
// publisher that talks to Drive. One authority, one capacity: the configured
// `max_concurrent_drive_uploads` is a process-wide ceiling ("limits parallel
// Google Drive upload calls"), so callers that each built their own gate would
// multiply the ceiling by the number of publishers instead of enforcing it.
//
// Capacity is clamped to [1, 16]; zero or negative defaults to 3, matching the
// historical adapter default.
func NewDriveUploadGate(vcfg config.VoiceoverConcurrencyConfig) *concurrent.FairSemaphore {
	capacity := vcfg.MaxConcurrentDriveUploads
	if capacity < 1 {
		capacity = 3
	}
	if capacity > 16 {
		capacity = 16
	}
	return concurrent.NewFairSemaphore(capacity)
}

// rateLimitedTranslator lived here until 2026-09-20. See the file header for
// why it was deleted and what would have to exist before the protection it
// described could be claimed.
