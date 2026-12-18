// Package shutdown provides worker lifecycle management: graceful drain,
// lease fencing on resume, and artifact-verified restart (ticket #138).
//
// All operations are pure Go with no external dependencies beyond stdlib.
package shutdown

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"
)

// DrainMode tracks whether the worker has entered drain phase.
type DrainMode struct {
	mu        sync.RWMutex
	enteredAt time.Time
	reason    string
	done      chan struct{}
}

// NewDrainMode constructs a DrainMode that is not yet drained.
func NewDrainMode() *DrainMode {
	return &DrainMode{}
}

// Enter sets drain mode with an optional reason. Returns immediately if already
// drained; subsequent calls are no-ops preserving the original entry time/reason.
// The Done channel is closed exactly once when drain begins.
func (d *DrainMode) Enter(reason string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.enteredAt.IsZero() {
		d.enteredAt = time.Now()
		d.reason = reason
		if d.done == nil {
			d.done = make(chan struct{})
		}
		close(d.done)
	}
}

// Done returns a channel closed the instant drain mode is entered. A claim
// loop selects on it to stop accepting new work while in-flight leases keep
// renewing until the grace window expires.
func (d *DrainMode) Done() <-chan struct{} {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.done == nil {
		d.done = make(chan struct{})
		if !d.enteredAt.IsZero() {
			close(d.done)
		}
	}
	return d.done
}

// IsDrained reports whether the worker has entered drain mode.
func (d *DrainMode) IsDrained() bool {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return !d.enteredAt.IsZero()
}

// Reason returns the drain reason set at entry.
func (d *DrainMode) Reason() string {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.reason
}

// Duration returns how long the worker has been in drain.
func (d *DrainMode) Duration() time.Duration {
	d.mu.RLock()
	defer d.mu.RUnlock()
	if d.enteredAt.IsZero() {
		return 0
	}
	return time.Since(d.enteredAt)
}

// Fence implements monotonic fencing tokens for resume safety. Each unique
// restart produces a fresh nonce; concurrent workers compete on CAS.
type Fence struct {
	nonce atomic.Value // int64
}

// NewFence creates a fence with a random start nonce.
func NewFence() *Fence {
	f := &Fence{}
	f.nonce.Store(time.Now().UnixNano())
	return f
}

// CurrentNonce returns the active fencing nonce. Callers pass this as the
// attempt token when claiming or publishing.
func (f *Fence) CurrentNonce() int64 {
	v := f.nonce.Load()
	if v == nil {
		return 0
	}
	return v.(int64)
}

// Step increments the nonce atomically. It must be called at every retry boundary
// so a restarted worker cannot reuse a stale claim/token.
func (f *Fence) Step() {
	v := f.nonce.Load()
	var prev int64
	if v == nil {
		prev = 0
	} else {
		prev = v.(int64)
	}
	for {
		next := prev + 1
		if f.nonce.CompareAndSwap(v, next) {
			return
		}
		v = f.nonce.Load()
		if v == nil {
			prev = 0
		} else {
			prev = v.(int64)
		}
	}
}

// LeaseResult records what happened to a job during shutdown.
type LeaseResult struct {
	JobID     string        `json:"job_id"`
	Phase     string        `json:"phase"` // prepare/render/audio/upload/finalize
	Succeeded bool          `json:"succeeded"`
	Fenced    bool          `json:"fenced"`
	Duration  time.Duration `json:"duration,omitempty"`
	Cancelled bool          `json:"cancelled,omitempty"`
	Resumed   bool          `json:"resumed,omitempty"`
	Token     int64         `json:"token,omitempty"`
	Reason    string        `json:"reason,omitempty"`
}

// FencedCommitter is a monotonic attempt-token CAS for artifact manifests and
// publish commits (ticket #138). A new owner issues a strictly greater token;
// commits from an older token are rejected (the previous owner's terminal
// write loses) while an identical (token, sha) retry is idempotent. Certified
// artifacts already accepted are never overwritten by a lower token.
type FencedCommitter struct {
	mu       sync.Mutex
	accepted map[string]fencedArtifact
}

type fencedArtifact struct {
	token int64
	sha   string
}

// NewFencedCommitter constructs an empty committer.
func NewFencedCommitter() *FencedCommitter {
	return &FencedCommitter{accepted: make(map[string]fencedArtifact)}
}

// Accept records a commit for key when its token is not older than the last
// accepted one. Rules:
//   - token < accepted token: refused (stale owner).
//   - token == accepted token and sha differs: rejected (replay/tamper).
//   - token > accepted token: newer token wins and replaces the record.
//
// An empty key is rejected. The same digest under a newer token is accepted
// because a resumed attempt may re-verify the same certified artifact.
func (c *FencedCommitter) Accept(key string, token int64, sha string) bool {
	if c == nil || key == "" || sha == "" {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.accepted == nil {
		c.accepted = make(map[string]fencedArtifact)
	}
	prev, ok := c.accepted[key]
	if ok {
		if token < prev.token {
			return false
		}
		if token == prev.token {
			return prev.sha == sha
		}
	}
	c.accepted[key] = fencedArtifact{token: token, sha: sha}
	return true
}

// Current returns the accepted token and digest for key.
func (c *FencedCommitter) Current(key string) (token int64, sha string, ok bool) {
	if c == nil {
		return 0, "", false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	v, found := c.accepted[key]
	return v.token, v.sha, found
}

// ResumeChecker inspects whether a job's artifacts are already verified so
// a restart can skip redos.
type ResumeChecker interface {
	// ArtifactVerified returns nil (and optionally size/sha) if the artifact
	// at the given location is content-addressed and intact.
	ArtifactVerified(ctx context.Context, artifactPath string) (size int64, sha256 string, err error)
}

// ResumeResult holds the outcome of a resume check.
type ResumeResult struct {
	JobID     string
	Artifacts map[string]ArtifactInfo
}

// ArtifactInfo carries metadata about a verified artifact.
type ArtifactInfo struct {
	Path   string
	Size   int64
	SHA256 string
	Ready  bool
}

// ErrFenced signals that a lease was invalidated by a newer fencing token.
var ErrFenced = errors.New("lease fenced by newer attempt")

// ErrLeaseLost is returned when the remote holder already owns the lease.
var ErrLeaseLost = errors.New("lease lost to concurrent worker")

// ErrDrainNoNewClaims is returned when a claim attempt finds the worker draining.
var ErrDrainNoNewClaims = errors.New("draining: no new claims accepted")

// ResumePlan computes which scenes/jobs can be resumed from verified artifacts
// and which must be retried. It uses the checker to validate each artifact path.
func ResumePlan(ctx context.Context, checker ResumeChecker, jobID string, artifactPaths []string) (*ResumeResult, error) {
	result := &ResumeResult{
		JobID:     jobID,
		Artifacts: make(map[string]ArtifactInfo),
	}
	for _, p := range artifactPaths {
		info := ArtifactInfo{Path: p}
		size, sha, err := checker.ArtifactVerified(ctx, p)
		if err != nil {
			continue // unverified → needs render
		}
		info.Size = size
		info.SHA256 = sha
		info.Ready = true
		result.Artifacts[p] = info
	}
	return result, nil
}

// DrainTracker aggregates lease results from all worker phases.
type DrainTracker struct {
	mu      sync.Mutex
	results []LeaseResult
	start   time.Time
}

// NewDrainTracker initializes a tracker for the current shutdown window.
func NewDrainTracker() *DrainTracker {
	return &DrainTracker{start: time.Now()}
}

// Record adds a phase result.
func (t *DrainTracker) Record(r LeaseResult) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.results = append(t.results, r)
}

// Snapshot returns a copy of all recorded results.
func (t *DrainTracker) Snapshot() []LeaseResult {
	t.mu.Lock()
	defer t.mu.Unlock()
	out := make([]LeaseResult, len(t.results))
	copy(out, t.results)
	return out
}

// Summary summarizes success rate and drain duration.
func (t *DrainTracker) Summary() string {
	total, succeeded, cancelled, fenced := t.Counters()
	dur := t.Duration()
	return fmt.Sprintf("drain=%s total=%d succeeded=%d cancelled=%d fenced=%d", dur.Round(time.Millisecond), total, succeeded, cancelled, fenced)
}

// Duration returns how long this tracker has been observing the drain window.
func (t *DrainTracker) Duration() time.Duration {
	return time.Since(t.start)
}

// Counters returns the aggregate totals for telemetry (ticket #138).
func (t *DrainTracker) Counters() (total, succeeded, cancelled, fenced int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	total = len(t.results)
	for _, r := range t.results {
		if r.Succeeded {
			succeeded++
		}
		if r.Cancelled {
			cancelled++
		}
		if r.Fenced {
			fenced++
		}
	}
	return total, succeeded, cancelled, fenced
}

// GracefulStop represents a controllable stop signal for a worker group.
type GracefulStop struct {
	mu      sync.Mutex
	stopped bool
}

// Stop sets the stopped flag. Idempotent — once true it stays true.
func (g *GracefulStop) Stop() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.stopped = true
}

// Stopped returns true if Stop() was called.
func (g *GracefulStop) Stopped() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.stopped
}

// WaitIdle blocks until ctx is done (no active goroutine count needed).
// Workers should periodically call this between claims to honor the stop signal.
func (g *GracefulStop) WaitIdle(ctx context.Context) {
	<-ctx.Done()
}
