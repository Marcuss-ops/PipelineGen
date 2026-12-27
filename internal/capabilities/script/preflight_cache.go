package script

import (
	"sync"
	"time"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/script/gate"
)

// gateReportTTL bounds how long a payload's gate verdict can be reused by a
// following /generate after a green /preflight.
const gateReportTTL = 60 * time.Second

type gateCacheEntry struct {
	report  gate.Report
	expires time.Time
}

// submissionGateCache is an in-memory LRU-less TTL cache keyed by the
// canonical payload hash + project list. It never returns a verdict for a
// different payload.
type submissionGateCache struct {
	mu      sync.RWMutex
	ttl     time.Duration
	entries map[string]gateCacheEntry
}

func newSubmissionGateCache(ttl time.Duration) *submissionGateCache {
	if ttl <= 0 {
		ttl = gateReportTTL
	}
	return &submissionGateCache{ttl: ttl, entries: make(map[string]gateCacheEntry)}
}

func (c *submissionGateCache) Get(key string) (gate.Report, bool) {
	if c == nil || key == "" {
		return gate.Report{}, false
	}
	c.mu.RLock()
	entry, ok := c.entries[key]
	c.mu.RUnlock()
	if !ok || time.Now().After(entry.expires) {
		if ok {
			c.mu.Lock()
			delete(c.entries, key)
			c.mu.Unlock()
		}
		return gate.Report{}, false
	}
	return entry.report, true
}

func (c *submissionGateCache) Put(key string, report gate.Report) {
	if c == nil || key == "" {
		return
	}
	c.mu.Lock()
	c.entries[key] = gateCacheEntry{report: report, expires: time.Now().Add(c.ttl)}
	c.mu.Unlock()
}

func (c *submissionGateCache) Clear() {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.entries = make(map[string]gateCacheEntry)
	c.mu.Unlock()
}
