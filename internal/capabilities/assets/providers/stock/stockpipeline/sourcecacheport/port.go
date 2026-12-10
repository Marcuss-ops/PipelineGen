// Package sourcecacheport declares the cross-run source download cache ports.
//
// The ports live in this leaf package (stdlib only) instead of the
// stockpipeline root package so the SQLite adapter
// (internal/platform/sqlite/stocksourcecache) can implement them without
// importing stockpipeline. That import created a test-only cycle:
//
//	stockpipeline (test) → capabilities/assets → … → sqlite
//	→ stocksourcecache → stockpipeline
//
// The stockpipeline package re-exports these types as aliases, so every
// existing call site keeps compiling unchanged.
package sourcecacheport

import "context"

// Reader abstracts the read side of the source download cache.
// Concrete: stocksourcecache.Repository.
type Reader interface {
	// GetByCacheKey returns the active cache entry for the given key.
	// Returns (nil, nil) on cache miss.
	GetByCacheKey(ctx context.Context, cacheKey string) (*Entry, error)
}

// Writer abstracts the write side of the source download cache.
// Concrete: stocksourcecache.Repository.
type Writer interface {
	// Upsert inserts or replaces a cache entry.
	Upsert(ctx context.Context, entry *Entry) error
	// Invalidate marks a cache entry as invalid (e.g., file missing).
	Invalidate(ctx context.Context, cacheKey string) error
}

// Entry is the application-layer DTO for a cached source download.
type Entry struct {
	CacheKey        string
	Provider        string
	ExternalID      string
	SourceURL       string
	LocalPath       string
	FileSize        int64
	ContentSHA256   string
	DownloadSection string
	MergeFormat     string
	ForceKeyframes  bool
}
