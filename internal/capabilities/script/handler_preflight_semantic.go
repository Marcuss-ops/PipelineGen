package script

import (
	"context"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// SemanticEngineProbe answers one question before a job starts: can the
// configured semantic engine analyze a minimal fixture in this language?
//
// The engine is allowed to reject an individual scene (a malformed transcript
// fragment). It is not allowed to reject its own fixture: that means the model,
// the binary or the version is missing, and the job would run for minutes only
// to produce an empty script. The probe turns that into a preflight error.
type SemanticEngineProbe interface {
	Probe(ctx context.Context, language string) error
}

// semanticProbeCoder lets a probe attach a stable preflight code without this
// package importing the adapter that produced it.
type semanticProbeCoder interface {
	PreflightCode() string
}

// probeCache caches semantic probe verdicts per language for a short TTL and
// deduplicates concurrent probes with singleflight (SG-06).
type probeCache struct {
	mu      sync.Mutex
	ttl     time.Duration
	errTTL  time.Duration
	entries map[string]probeEntry
	group   singleflight.Group
}

type probeEntry struct {
	err     error
	expires time.Time
}

func newProbeCache(ttl time.Duration) *probeCache {
	if ttl <= 0 {
		ttl = semanticProbeTTLFromEnv()
	}
	errTTL := 5 * time.Second
	if errTTL > ttl {
		errTTL = ttl
	}
	return &probeCache{ttl: ttl, errTTL: errTTL, entries: make(map[string]probeEntry)}
}

func semanticProbeTTLFromEnv() time.Duration {
	raw := strings.TrimSpace(os.Getenv("SCRIPT_SEMANTIC_PROBE_TTL"))
	if raw != "" {
		if parsed, err := time.ParseDuration(raw); err == nil && parsed > 0 {
			return parsed
		}
	}
	return 30 * time.Second
}

func (c *probeCache) Get(language string) (error, bool) {
	if c == nil {
		return nil, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.entries[language]
	if !ok {
		return nil, false
	}
	if time.Now().After(entry.expires) {
		delete(c.entries, language)
		return nil, false
	}
	return entry.err, true
}

func (c *probeCache) put(language string, err error) {
	if c == nil {
		return
	}
	ttl := c.ttl
	if err != nil {
		ttl = c.errTTL
	}
	c.mu.Lock()
	c.entries[language] = probeEntry{err: err, expires: time.Now().Add(ttl)}
	c.mu.Unlock()
}

// probeWithCache runs the probe through the cache + singleflight.
func (c *probeCache) probeWithCache(ctx context.Context, probe SemanticEngineProbe, language string) error {
	if err, ok := c.Get(language); ok {
		return err
	}
	value, _, _ := c.group.Do(language, func() (any, error) {
		if err, ok := c.Get(language); ok {
			return err, nil
		}
		err := probe.Probe(ctx, language)
		c.put(language, err)
		return err, nil
	})
	if value == nil {
		return nil
	}
	err, _ := value.(error)
	return err
}

// SetSemanticProbe wires the engine probe. A nil probe keeps the route
// contract-only: it never reports the engine as verified.
func (h *HandlerGenerate) SetSemanticProbe(probe SemanticEngineProbe) {
	if h == nil {
		return
	}
	h.preflightSemantic = probe
}

func (h *HandlerGenerate) semanticCache() *probeCache {
	if h == nil {
		return nil
	}
	h.semanticProbeOnce.Do(func() {
		if h.semanticProbeCache == nil {
			h.semanticProbeCache = newProbeCache(semanticProbeTTLFromEnv())
		}
	})
	return h.semanticProbeCache
}

// collectPreflightSemanticEngine probes every distinct payload language
// (sorted for deterministic output) through the TTL cache.
func (h *HandlerGenerate) collectPreflightSemanticEngine(ctx context.Context, env *scriptpkg.GenerationEnvelopeV2, report *preflightReport) {
	if h == nil || h.preflightSemantic == nil || env == nil || report == nil {
		return
	}
	languages := preflightProbeLanguages(env)
	if len(languages) == 0 {
		return
	}
	cache := h.semanticCache()
	engines := make(map[string]string, len(languages))
	allOK := true
	var firstCode string
	for _, language := range languages {
		err := cache.probeWithCache(ctx, h.preflightSemantic, language)
		if err != nil {
			allOK = false
			code := "SEMANTIC_ENGINE_UNAVAILABLE"
			if coder, ok := err.(semanticProbeCoder); ok && strings.TrimSpace(coder.PreflightCode()) != "" {
				code = strings.TrimSpace(coder.PreflightCode())
			}
			if firstCode == "" {
				firstCode = code
			}
			engines[language] = code
			report.Errors = append(report.Errors, fmt.Sprintf("%s: %s: %v", language, code, err))
			continue
		}
		engines[language] = "ok"
	}
	report.SemanticEngines = engines
	if !allOK {
		report.SemanticEngine = firstCode
		return
	}
	report.SemanticEngine = "ok"
}

// preflightProbeLanguages returns the sorted distinct non-empty languages
// declared by the payload (SG-07).
func preflightProbeLanguages(env *scriptpkg.GenerationEnvelopeV2) []string {
	if env == nil {
		return nil
	}
	seen := make(map[string]struct{})
	for _, item := range env.Items {
		if language := strings.TrimSpace(string(item.Language)); language != "" {
			seen[language] = struct{}{}
		}
	}
	out := make([]string, 0, len(seen))
	for language := range seen {
		out = append(out, language)
	}
	sort.Strings(out)
	return out
}

// preflightProbeLanguage is kept for callers that only need the primary
// language; the probe itself now covers all languages.
func preflightProbeLanguage(env *scriptpkg.GenerationEnvelopeV2) string {
	languages := preflightProbeLanguages(env)
	if len(languages) == 0 {
		return ""
	}
	return languages[0]
}
