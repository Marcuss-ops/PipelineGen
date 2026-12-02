package semantic

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"sync"
)

// SceneEntityCache carries the entities already projected by the unified
// whole-script analysis to the per-scene extraction pass that runs later in
// the same generation. It is bound to the run context, never process-global:
// the same sentence in another script may resolve different coreference and
// must not inherit this run's links.
type SceneEntityCache struct {
	mu     sync.RWMutex
	byText map[string][]VisualEntity
}

type sceneEntityCacheContextKey struct{}

// WithSceneEntityCache binds an empty cache to ctx. It is idempotent: a run
// that already carries one keeps it, so nested callers cannot split the cache.
func WithSceneEntityCache(ctx context.Context) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	if _, ok := ctx.Value(sceneEntityCacheContextKey{}).(*SceneEntityCache); ok {
		return ctx
	}
	return context.WithValue(ctx, sceneEntityCacheContextKey{}, &SceneEntityCache{byText: make(map[string][]VisualEntity)})
}

// SceneEntityCacheFromContext returns the run-scoped cache, or nil when the
// caller did not install one.
func SceneEntityCacheFromContext(ctx context.Context) *SceneEntityCache {
	if ctx == nil {
		return nil
	}
	cache, _ := ctx.Value(sceneEntityCacheContextKey{}).(*SceneEntityCache)
	return cache
}

func (c *SceneEntityCache) key(language, text string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(text)))
	return strings.ToLower(strings.TrimSpace(language)) + ":" + hex.EncodeToString(sum[:])
}

// Put stores one scene's projected entities. Defensive copies keep a caller
// from mutating the cached slice after the fact.
func (c *SceneEntityCache) Put(language, text string, entities []VisualEntity) {
	if c == nil || strings.TrimSpace(text) == "" {
		return
	}
	c.mu.Lock()
	c.byText[c.key(language, text)] = cloneVisualEntities(entities)
	c.mu.Unlock()
}

// Get returns a defensive copy of the entities for this language and text.
func (c *SceneEntityCache) Get(language, text string) ([]VisualEntity, bool) {
	if c == nil || strings.TrimSpace(text) == "" {
		return nil, false
	}
	c.mu.RLock()
	entities, ok := c.byText[c.key(language, text)]
	c.mu.RUnlock()
	if !ok {
		return nil, false
	}
	return cloneVisualEntities(entities), true
}

func cloneVisualEntities(entities []VisualEntity) []VisualEntity {
	out := make([]VisualEntity, len(entities))
	for i, entity := range entities {
		out[i] = entity
		out[i].SearchIntents = append([]string(nil), entity.SearchIntents...)
	}
	return out
}
