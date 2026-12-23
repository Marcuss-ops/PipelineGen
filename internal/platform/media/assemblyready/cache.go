package assemblyready

import (
	"context"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/sync/singleflight"

	kerneldigest "github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/observability"
)

// Cache identity constants. A probe certificate is valid for one tuple of
// (cache schema, assembly-ready policy, ffprobe toolchain, content SHA-256).
// Bump CertificateCacheVersion when the stored shape changes and
// CertificatePolicyVersion when the certified contract changes; either one
// invalidates every persisted entry without a manual cleanup.
const (
	CertificateCacheVersion  = "v1"
	CertificatePolicyVersion = "VELOX_ASSEMBLY_READY_V1"

	// defaultMaxCachedCertificates bounds the in-process L1 map. When the limit
	// is reached the map is cleared (same policy as the preflight local probe
	// cache): derived data, cheap to rebuild.
	defaultMaxCachedCertificates = 4096
)

// CertificateStore is the optional persistent L2 cache for certificate probes.
// Implementations live under internal/platform/sqlite (only place where SQL
// lives); this package owns the contract and the key computation.
type CertificateStore interface {
	Load(ctx context.Context, key string) (VideoFacts, bool, error)
	Save(ctx context.Context, key string, facts VideoFacts) error
}

type probeCache struct {
	mu      sync.Mutex
	entries map[string]VideoFacts
	max     int
	store   CertificateStore
	group   singleflight.Group
}

var certificateCache = newProbeCache()

func newProbeCache() *probeCache {
	return &probeCache{
		entries: make(map[string]VideoFacts),
		max:     defaultMaxCachedCertificates,
	}
}

// ConfigureCertificateStore installs the persistent L2 store used by ProbeVideo
// (nil disables it and leaves the in-process L1 active).
func ConfigureCertificateStore(store CertificateStore) {
	certificateCache.mu.Lock()
	certificateCache.store = store
	certificateCache.mu.Unlock()
}

// ClearCertificateStore removes store only if it is still the configured one.
// Databases.Close uses it so a closed handle can never be called by a probe
// that races with shutdown (another live store is left untouched).
func ClearCertificateStore(store CertificateStore) {
	certificateCache.mu.Lock()
	if sameStore(certificateCache.store, store) {
		certificateCache.store = nil
	}
	certificateCache.mu.Unlock()
}

func sameStore(a, b CertificateStore) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	ta, tb := reflect.TypeOf(a), reflect.TypeOf(b)
	if ta != tb || !ta.Comparable() {
		return false
	}
	return a == b
}

func (c *probeCache) currentStore() CertificateStore {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.store
}

func (c *probeCache) remember(key string, facts VideoFacts) {
	c.mu.Lock()
	if len(c.entries) >= c.max {
		c.entries = make(map[string]VideoFacts)
	}
	c.entries[key] = facts
	observability.VideoCertificateCacheEntries.Set(float64(len(c.entries)))
	c.mu.Unlock()
}

func (c *probeCache) lookup(key string) (VideoFacts, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	facts, ok := c.entries[key]
	return facts, ok
}

// lookupAll resolves key from L1, then from the persistent L2 store. Store
// errors are cache misses: a broken cache must never fail a certification.
func (c *probeCache) lookupAll(ctx context.Context, key string) (VideoFacts, bool) {
	if facts, ok := c.lookup(key); ok {
		return facts, true
	}
	store := c.currentStore()
	if store == nil {
		return VideoFacts{}, false
	}
	facts, ok, err := store.Load(ctx, key)
	if err != nil || !ok {
		return VideoFacts{}, false
	}
	c.remember(key, facts)
	return facts, true
}

// probeLimiter bounds concurrent real ffprobe executions across the process.
// Cache hits and singleflight waiters never acquire a slot.
type probeLimiter struct {
	mu         sync.Mutex
	configured int
	sem        chan struct{}
}

var ffprobeLimiter = newProbeLimiter()

func newProbeLimiter() *probeLimiter {
	return &probeLimiter{sem: make(chan struct{}, resolveProbeLimit(0))}
}

// resolveProbeLimit applies the operator override when positive and otherwise
// derives the default from the host (max(2, NumCPU/4)).
func resolveProbeLimit(configured int) int {
	if configured > 0 {
		return configured
	}
	auto := runtime.NumCPU() / 4
	if auto < 2 {
		auto = 2
	}
	return auto
}

// SetFFprobeMaxConcurrent sets the global ffprobe concurrency cap. Values <= 0
// restore the host-derived default max(2, NumCPU/4). The Producer wiring calls
// it once at startup with config.Concurrency.FFprobeMaxConcurrent.
func SetFFprobeMaxConcurrent(limit int) {
	ffprobeLimiter.mu.Lock()
	ffprobeLimiter.configured = limit
	ffprobeLimiter.sem = make(chan struct{}, resolveProbeLimit(limit))
	ffprobeLimiter.mu.Unlock()
}

// FFprobeMaxConcurrent reports the currently configured cap (for logs/tests).
func FFprobeMaxConcurrent() int {
	ffprobeLimiter.mu.Lock()
	defer ffprobeLimiter.mu.Unlock()
	return cap(ffprobeLimiter.sem)
}

// acquireProbeSlot waits for an ffprobe slot or returns when ctx is done. The
// returned release must be called exactly once by the owner of the slot.
func acquireProbeSlot(ctx context.Context) (func(), error) {
	ffprobeLimiter.mu.Lock()
	sem := ffprobeLimiter.sem
	ffprobeLimiter.mu.Unlock()
	select {
	case sem <- struct{}{}:
		return func() { <-sem }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// certificateCacheKey binds a certificate to the exact bytes and toolchain.
// The content SHA-256 is the primary identity; the ffprobe fingerprint keeps a
// fake/test/upgraded binary from reusing another toolchain's measurements.
func certificateCacheKey(ffprobePath, contentSHA256 string) string {
	return fmt.Sprintf("%s|%s|%s|%s",
		CertificateCacheVersion,
		CertificatePolicyVersion,
		ffprobeFingerprint(ffprobePath),
		contentSHA256,
	)
}

// ffprobeFingerprint identifies the probe binary without executing it: resolved
// path, size and mtime. A replaced binary invalidates the persisted entries.
func ffprobeFingerprint(ffprobePath string) string {
	resolved := ffprobePath
	if !filepath.IsAbs(ffprobePath) && !strings.ContainsRune(ffprobePath, os.PathSeparator) && !strings.Contains(ffprobePath, "/") {
		if found, err := exec.LookPath(ffprobePath); err == nil {
			resolved = found
		}
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return resolved
	}
	return fmt.Sprintf("%s|%d|%d", resolved, info.Size(), info.ModTime().UnixNano())
}

// probeVideoRaw is the historical uncached probe: one ffprobe -count_frames
// execution bounded by probeTimeout. Kept separate so ProbeVideo can fall back
// to it for paths that cannot be hashed (remote-only fixtures, fake binaries).
func probeVideoRaw(ctx context.Context, ffprobePath, path string) (VideoFacts, error) {
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	return runFFprobe(ctx, ffprobePath, path)
}

// probeVideoCertified runs the real probe under the global semaphore and
// records the execution metrics.
func probeVideoCertified(ctx context.Context, ffprobePath, path string) (VideoFacts, error) {
	release, err := acquireProbeSlot(ctx)
	if err != nil {
		return VideoFacts{}, fmt.Errorf("probe video %s: wait for ffprobe slot: %w", filepath.Base(path), err)
	}
	defer release()

	observability.FFprobeInflight.Inc()
	defer observability.FFprobeInflight.Dec()

	started := time.Now()
	facts, err := probeVideoRaw(ctx, ffprobePath, path)
	observability.FFprobeProbeSeconds.Observe(time.Since(started).Seconds())
	return facts, err
}

// certificateKeyForPath hashes path and builds its cache key. ok=false means
// the file cannot be hashed (missing path, remote fixture, directory): the
// caller falls back to the raw probe so existing error semantics are kept.
func certificateKeyForPath(_ context.Context, ffprobePath, path string) (key string, size int64, mtimeNS int64, ok bool) {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 {
		return "", 0, 0, false
	}
	sha, hashedSize, err := kerneldigest.SHA256File(path)
	if err != nil || sha == "" || hashedSize != info.Size() {
		return "", 0, 0, false
	}
	return certificateCacheKey(ffprobePath, sha), hashedSize, info.ModTime().UnixNano(), true
}

// ProbeVideoWithSHA is ProbeVideo for callers that already hashed the file
// (for example the stock preflight, which must report LocalFileSHA256). It
// skips the duplicate full-file SHA-256 pass but still stats the path and
// verifies the file did not change during the probe. A malformed digest falls
// back to the regular content-addressed path.
func ProbeVideoWithSHA(ctx context.Context, ffprobePath, path, contentSHA256 string) (VideoFacts, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return VideoFacts{}, fmt.Errorf("probe video: empty path")
	}
	if strings.TrimSpace(ffprobePath) == "" {
		ffprobePath = FFprobePath("")
	}
	sha := strings.ToLower(strings.TrimSpace(contentSHA256))
	if decoded, err := hex.DecodeString(sha); err != nil || len(decoded) != 32 {
		sha = ""
	}
	return probeVideoCached(ctx, ffprobePath, path, sha)
}

type cachedProbeResult struct {
	facts VideoFacts
}

// probeVideoCached is the cache-aware entry point used by ProbeVideo. knownSHA
// is empty when the caller did not precompute the content digest.
func probeVideoCached(ctx context.Context, ffprobePath, path, knownSHA string) (VideoFacts, error) {
	if err := ctx.Err(); err != nil {
		return VideoFacts{}, err
	}
	var (
		key     string
		size    int64
		mtimeNS int64
		ok      bool
	)
	if knownSHA != "" {
		if info, statErr := os.Stat(path); statErr == nil && info.Mode().IsRegular() && info.Size() > 0 {
			key = certificateCacheKey(ffprobePath, knownSHA)
			size = info.Size()
			mtimeNS = info.ModTime().UnixNano()
			ok = true
		}
	} else {
		key, size, mtimeNS, ok = certificateKeyForPath(ctx, ffprobePath, path)
	}
	if !ok {
		return probeVideoRaw(ctx, ffprobePath, path)
	}

	if facts, found := certificateCache.lookupAll(ctx, key); found {
		observability.FFprobeProbeTotal.WithLabelValues("hit").Inc()
		return facts, nil
	}

	// singleflight coalesces concurrent probes of the same content SHA: the
	// loser becomes a cache hit instead of a second ffprobe decode. The leader
	// runs detached from the first caller's cancellation (bounded by its own
	// probeTimeout) so a cancelled waiter cannot poison the others.
	var leader atomic.Bool
	ch := certificateCache.group.DoChan(key, func() (any, error) {
		leader.Store(true)
		if facts, found := certificateCache.lookupAll(context.Background(), key); found {
			observability.FFprobeProbeTotal.WithLabelValues("hit").Inc()
			return cachedProbeResult{facts: facts}, nil
		}
		probeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), probeTimeout)
		defer cancel()
		facts, err := probeVideoCertified(probeCtx, ffprobePath, path)
		observability.FFprobeProbeTotal.WithLabelValues("miss").Inc()
		if err != nil {
			return nil, err
		}
		// A file rewritten while probing must not be cached under the old SHA.
		if after, statErr := os.Stat(path); statErr != nil ||
			after.Size() != size || after.ModTime().UnixNano() != mtimeNS {
			return nil, fmt.Errorf("probe video %s: file changed while probing; certificate discarded", filepath.Base(path))
		}
		certificateCache.remember(key, facts)
		if store := certificateCache.currentStore(); store != nil {
			_ = store.Save(context.Background(), key, facts)
		}
		return cachedProbeResult{facts: facts}, nil
	})

	select {
	case result := <-ch:
		if result.Err != nil {
			return VideoFacts{}, result.Err
		}
		// Every caller after the first one is served by the coalesced probe:
		// count it as a cache hit, never as a second miss.
		if !leader.Load() {
			observability.FFprobeProbeTotal.WithLabelValues("hit").Inc()
		}
		return result.Val.(cachedProbeResult).facts, nil
	case <-ctx.Done():
		return VideoFacts{}, ctx.Err()
	}
}
