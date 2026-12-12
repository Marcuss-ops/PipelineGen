// Package semanticcache caches the two pure backend calls that dominate
// scene_analysis: VisualNER entity extraction and phrase selection.
//
// The cache sits on the port boundary, not on the enricher result. That keeps
// the SceneIR compile, identity fields, policy projection and editorial
// grounding per scene, while a repeated narration text reuses the expensive
// Rust work. A hit is a pure function of the same inputs: (language, text,
// entity count) for NER and the full selection request for phrases.
//
// The package is split out of capabilities/scripts/vidrush (2026-12-12) so the
// cache grows on its own. vidrush aliases NERBackend to the interface declared
// here, so the contract has one declaration.
package semanticcache

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"sort"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/sync/singleflight"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/phrases"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
)

// semanticCacheVersion invalidates every entry when the extraction or phrase
// contract changes. Bump it alongside a model or request-shape change.
const semanticCacheVersion = "semantic-cache/v2"

// maxSemanticCachePayload skips a persistent write for an unexpectedly large
// artifact. The cache is an optimization; a huge payload is not worth a BLOB
// write on the scene_analysis path.
const maxSemanticCachePayload = 1 << 20

// NERBackend is the shared extraction contract of the backends this cache
// wraps. Implementations live outside this package; the cache only needs the
// call shape. vidrush.NERBackend is an alias of this interface.
type NERBackend interface {
	Extract(ctx context.Context, language string, sourceText string, entityCount int) ([]contract.VisualEntity, error)
}

// SemanticCacheStore persists cache entries across process restarts. It is a
// rebuildable cache: any error is a miss, never a failed run. The store is
// keyed by the same SHA-256 the in-process cache uses (schema version + kind +
// inputs), so a hit is valid for exactly the same inputs.
type SemanticCacheStore interface {
	Load(ctx context.Context, key string) (payload []byte, storedAt time.Time, ok bool, err error)
	Save(ctx context.Context, key, kind string, payload []byte, storedAt time.Time) error
}

// SemanticCacheStats is a snapshot of the cache counters.
type SemanticCacheStats struct {
	NERHits      uint64
	NERMisses    uint64
	PhraseHits   uint64
	PhraseMisses uint64
	StoreHits    uint64
	StoreErrors  uint64
}

// CacheProbe is the per-call observation the coordinator attaches to its
// context. It is atomic because one enrichment may query NER and phrases
// concurrently; the probe answers "did any backend call hit?" without a
// process-wide counter that would mix scenes.
type CacheProbe struct {
	hit      atomic.Bool
	storeHit atomic.Bool
}

type cacheProbeKey struct{}

// WithCacheProbe returns a context carrying a fresh probe plus the probe. The
// caller reads it after the enrichment returns to stamp cache_hit/cache_status
// on the nlp.extract observation.
func WithCacheProbe(ctx context.Context) (context.Context, *CacheProbe) {
	probe := &CacheProbe{}
	return context.WithValue(ctx, cacheProbeKey{}, probe), probe
}

// Hit reports whether any wrapped backend served the call from memory or the
// persistent store.
func (p *CacheProbe) Hit() bool {
	return p != nil && p.hit.Load()
}

// StoreHit reports whether the hit came from the persistent store.
func (p *CacheProbe) StoreHit() bool {
	return p != nil && p.storeHit.Load()
}

func markCacheHit(ctx context.Context, store bool) {
	probe, _ := ctx.Value(cacheProbeKey{}).(*CacheProbe)
	if probe == nil {
		return
	}
	probe.hit.Store(true)
	if store {
		probe.storeHit.Store(true)
	}
}

type nerCacheEntry struct {
	entities []contract.VisualEntity
	storedAt time.Time
}

type phraseCacheEntry struct {
	selected []phrases.SelectedPhrase
	storedAt time.Time
}

// SemanticCache is a process-local, bounded, TTL cache for scene_analysis
// backends. It is safe for concurrent use: the coordinator fans out one
// enrichment per scene.
type SemanticCache struct {
	mu     sync.Mutex
	max    int
	ttl    time.Duration
	ner    map[string]nerCacheEntry
	phrase map[string]phraseCacheEntry
	stats  SemanticCacheStats
	// store is optional. When wired, a memory miss reads through to it and a
	// computed entry is written back; nil keeps the cache process-local.
	store SemanticCacheStore

	// Singleflight collapses concurrent misses for the same key: two runs
	// enriching the same scene text wait on one backend call instead of
	// stampeding it.
	nerGroup    singleflight.Group
	phraseGroup singleflight.Group
}

// NewSemanticCache builds a cache. Zero values select the defaults (4096
// entries, 24h). The cache is intentionally process-local: it removes the
// repeated NLP work of a retry or a re-run served by the same pipelinegen
// process, and never changes extraction semantics.
func NewSemanticCache(maxEntries int, ttl time.Duration) *SemanticCache {
	if maxEntries <= 0 {
		maxEntries = 4096
	}
	if ttl <= 0 {
		ttl = 24 * time.Hour
	}
	return &SemanticCache{
		max:    maxEntries,
		ttl:    ttl,
		ner:    make(map[string]nerCacheEntry),
		phrase: make(map[string]phraseCacheEntry),
	}
}

// SetStore wires the optional persistent store. Call it before the cache is
// used by concurrent runs; a later call is still safe (the pointer is read
// under the mutex).
func (c *SemanticCache) SetStore(store SemanticCacheStore) {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.store = store
	c.mu.Unlock()
}

// Stats returns a copy of the counters.
func (c *SemanticCache) Stats() SemanticCacheStats {
	if c == nil {
		return SemanticCacheStats{}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.stats
}

// WrapNER returns a caching NERBackend. A nil backend stays nil so the
// enricher keeps failing closed exactly as before.
func (c *SemanticCache) WrapNER(inner NERBackend) NERBackend {
	if c == nil || inner == nil {
		return inner
	}
	return &cachedNERBackend{inner: inner, cache: c}
}

// WrapPhraseSelector returns a caching PhraseSelector. A nil selector stays
// nil; the enricher treats it as "no selector requested".
func (c *SemanticCache) WrapPhraseSelector(inner phrases.PhraseSelector) phrases.PhraseSelector {
	if c == nil || inner == nil {
		return inner
	}
	return &cachedPhraseSelector{inner: inner, cache: c}
}

type cachedNERBackend struct {
	inner NERBackend
	cache *SemanticCache
}

func (b *cachedNERBackend) Extract(ctx context.Context, language string, sourceText string, entityCount int) ([]contract.VisualEntity, error) {
	key := b.cache.key("ner", language, strconv.Itoa(entityCount), sourceText)
	b.cache.mu.Lock()
	if entry, ok := b.cache.ner[key]; ok && len(entry.entities) > 0 && time.Since(entry.storedAt) < b.cache.ttl {
		out := append([]contract.VisualEntity(nil), entry.entities...)
		b.cache.stats.NERHits++
		b.cache.mu.Unlock()
		markCacheHit(ctx, false)
		return out, nil
	}
	b.cache.mu.Unlock()

	// A memory miss may still be a persistent hit (a previous process, or a
	// concurrent run that already wrote the entry).
	if entities, ok := b.cache.loadNER(ctx, key); ok {
		b.cache.mu.Lock()
		b.cache.stats.NERHits++
		b.cache.mu.Unlock()
		markCacheHit(ctx, true)
		return append([]contract.VisualEntity(nil), entities...), nil
	}

	b.cache.mu.Lock()
	b.cache.stats.NERMisses++
	b.cache.mu.Unlock()

	value, err, _ := b.cache.nerGroup.Do(key, func() (any, error) {
		// A concurrent caller may have filled the entry while this caller
		// waited for the group: re-check before paying for the backend.
		b.cache.mu.Lock()
		if entry, ok := b.cache.ner[key]; ok && len(entry.entities) > 0 && time.Since(entry.storedAt) < b.cache.ttl {
			out := append([]contract.VisualEntity(nil), entry.entities...)
			b.cache.mu.Unlock()
			return out, nil
		}
		b.cache.mu.Unlock()

		entities, err := b.inner.Extract(ctx, language, sourceText, entityCount)
		if err != nil {
			return nil, err
		}
		// Empty extraction is not a reusable answer. A backend may return an
		// empty projection when whole-script analysis loses its entity bundle;
		// caching that result would suppress the per-scene fallback for every
		// retry and later job with the same narration.
		if len(entities) == 0 {
			return []contract.VisualEntity{}, nil
		}
		storedAt := time.Now()
		b.cache.mu.Lock()
		b.cache.evictNERLocked()
		b.cache.ner[key] = nerCacheEntry{
			entities: append([]contract.VisualEntity(nil), entities...),
			storedAt: storedAt,
		}
		b.cache.mu.Unlock()
		b.cache.saveNER(ctx, key, entities, storedAt)
		return append([]contract.VisualEntity(nil), entities...), nil
	})
	if err != nil {
		return nil, err
	}
	entities, _ := value.([]contract.VisualEntity)
	return entities, nil
}

type cachedPhraseSelector struct {
	inner phrases.PhraseSelector
	cache *SemanticCache
}

func (s *cachedPhraseSelector) SelectPhrases(ctx context.Context, request phrases.PhraseSelectionRequest) ([]phrases.SelectedPhrase, error) {
	raw, err := json.Marshal(request)
	if err != nil {
		// A request we cannot fingerprint is never cached; the call still
		// runs and the caller sees the provider error, if any.
		return s.inner.SelectPhrases(ctx, request)
	}
	key := s.cache.key("phrases", string(raw))
	s.cache.mu.Lock()
	if entry, ok := s.cache.phrase[key]; ok && time.Since(entry.storedAt) < s.cache.ttl {
		out := append([]phrases.SelectedPhrase(nil), entry.selected...)
		s.cache.stats.PhraseHits++
		s.cache.mu.Unlock()
		markCacheHit(ctx, false)
		return out, nil
	}
	s.cache.mu.Unlock()

	if selected, ok := s.cache.loadPhrases(ctx, key); ok {
		s.cache.mu.Lock()
		s.cache.stats.PhraseHits++
		s.cache.mu.Unlock()
		markCacheHit(ctx, true)
		return append([]phrases.SelectedPhrase(nil), selected...), nil
	}

	s.cache.mu.Lock()
	s.cache.stats.PhraseMisses++
	s.cache.mu.Unlock()

	value, err, _ := s.cache.phraseGroup.Do(key, func() (any, error) {
		s.cache.mu.Lock()
		if entry, ok := s.cache.phrase[key]; ok && time.Since(entry.storedAt) < s.cache.ttl {
			out := append([]phrases.SelectedPhrase(nil), entry.selected...)
			s.cache.mu.Unlock()
			return out, nil
		}
		s.cache.mu.Unlock()

		selected, err := s.inner.SelectPhrases(ctx, request)
		if err != nil {
			return nil, err
		}
		storedAt := time.Now()
		s.cache.mu.Lock()
		s.cache.evictPhraseLocked()
		s.cache.phrase[key] = phraseCacheEntry{
			selected: append([]phrases.SelectedPhrase(nil), selected...),
			storedAt: storedAt,
		}
		s.cache.mu.Unlock()
		s.cache.savePhrases(ctx, key, selected, storedAt)
		return append([]phrases.SelectedPhrase(nil), selected...), nil
	})
	if err != nil {
		return nil, err
	}
	selected, _ := value.([]phrases.SelectedPhrase)
	return selected, nil
}

// loadNER reads through to the persistent store. Any error or malformed body
// is a miss: a corrupt cache row must never fail scene_analysis.
func (c *SemanticCache) loadNER(ctx context.Context, key string) ([]contract.VisualEntity, bool) {
	c.mu.Lock()
	store := c.store
	c.mu.Unlock()
	if store == nil {
		return nil, false
	}
	payload, storedAt, ok, err := store.Load(ctx, key)
	if err != nil {
		c.mu.Lock()
		c.stats.StoreErrors++
		c.mu.Unlock()
		return nil, false
	}
	if !ok || time.Since(storedAt) >= c.ttl {
		return nil, false
	}
	var entities []contract.VisualEntity
	if err := json.Unmarshal(payload, &entities); err != nil {
		c.mu.Lock()
		c.stats.StoreErrors++
		c.mu.Unlock()
		return nil, false
	}
	if len(entities) == 0 {
		return nil, false
	}
	c.mu.Lock()
	c.evictNERLocked()
	c.ner[key] = nerCacheEntry{
		entities: append([]contract.VisualEntity(nil), entities...),
		storedAt: storedAt,
	}
	c.stats.StoreHits++
	c.mu.Unlock()
	return entities, true
}

func (c *SemanticCache) saveNER(ctx context.Context, key string, entities []contract.VisualEntity, storedAt time.Time) {
	if len(entities) == 0 {
		return
	}
	c.mu.Lock()
	store := c.store
	c.mu.Unlock()
	if store == nil {
		return
	}
	payload, err := json.Marshal(entities)
	if err != nil || len(payload) > maxSemanticCachePayload {
		return
	}
	saveCtx, cancel := c.persistContext(ctx)
	defer cancel()
	if err := store.Save(saveCtx, key, "ner", payload, storedAt); err != nil {
		c.mu.Lock()
		c.stats.StoreErrors++
		c.mu.Unlock()
	}
}

func (c *SemanticCache) loadPhrases(ctx context.Context, key string) ([]phrases.SelectedPhrase, bool) {
	c.mu.Lock()
	store := c.store
	c.mu.Unlock()
	if store == nil {
		return nil, false
	}
	payload, storedAt, ok, err := store.Load(ctx, key)
	if err != nil {
		c.mu.Lock()
		c.stats.StoreErrors++
		c.mu.Unlock()
		return nil, false
	}
	if !ok || time.Since(storedAt) >= c.ttl {
		return nil, false
	}
	var selected []phrases.SelectedPhrase
	if err := json.Unmarshal(payload, &selected); err != nil {
		c.mu.Lock()
		c.stats.StoreErrors++
		c.mu.Unlock()
		return nil, false
	}
	c.mu.Lock()
	c.evictPhraseLocked()
	c.phrase[key] = phraseCacheEntry{
		selected: append([]phrases.SelectedPhrase(nil), selected...),
		storedAt: storedAt,
	}
	c.stats.StoreHits++
	c.mu.Unlock()
	return selected, true
}

func (c *SemanticCache) savePhrases(ctx context.Context, key string, selected []phrases.SelectedPhrase, storedAt time.Time) {
	c.mu.Lock()
	store := c.store
	c.mu.Unlock()
	if store == nil {
		return
	}
	payload, err := json.Marshal(selected)
	if err != nil || len(payload) > maxSemanticCachePayload {
		return
	}
	saveCtx, cancel := c.persistContext(ctx)
	defer cancel()
	if err := store.Save(saveCtx, key, "phrases", payload, storedAt); err != nil {
		c.mu.Lock()
		c.stats.StoreErrors++
		c.mu.Unlock()
	}
}

// persistContext keeps the write alive after the caller's context is done: a
// cache miss that just paid for the backend should still persist its result
// when the run is being canceled. The timeout bounds a slow disk.
func (c *SemanticCache) persistContext(ctx context.Context) (context.Context, context.CancelFunc) {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
}

func (c *SemanticCache) key(parts ...string) string {
	h := digest.NewSHA256()
	h.Write([]byte(semanticCacheVersion))
	for _, part := range parts {
		h.Write([]byte{0})
		h.Write([]byte(part))
	}
	return hex.EncodeToString(h.Sum(nil))
}

// evictNERLocked drops the oldest tenth when the map reaches its bound. The
// cache is an optimization, not a correctness boundary: eviction only costs a
// recomputation.
func (c *SemanticCache) evictNERLocked() {
	if len(c.ner) < c.max {
		return
	}
	type entry struct {
		key      string
		storedAt time.Time
	}
	entries := make([]entry, 0, len(c.ner))
	for key, value := range c.ner {
		entries = append(entries, entry{key: key, storedAt: value.storedAt})
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].storedAt.Before(entries[j].storedAt) })
	drop := c.max / 10
	if drop < 1 {
		drop = 1
	}
	for i := 0; i < drop && i < len(entries); i++ {
		delete(c.ner, entries[i].key)
	}
}

func (c *SemanticCache) evictPhraseLocked() {
	if len(c.phrase) < c.max {
		return
	}
	type entry struct {
		key      string
		storedAt time.Time
	}
	entries := make([]entry, 0, len(c.phrase))
	for key, value := range c.phrase {
		entries = append(entries, entry{key: key, storedAt: value.storedAt})
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].storedAt.Before(entries[j].storedAt) })
	drop := c.max / 10
	if drop < 1 {
		drop = 1
	}
	for i := 0; i < drop && i < len(entries); i++ {
		delete(c.phrase, entries[i].key)
	}
}
