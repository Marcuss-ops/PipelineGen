package semanticcache

import (
	"context"
	"testing"
	"time"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/phrases"
)

type countingNERBackend struct {
	calls int
}

func (b *countingNERBackend) Extract(_ context.Context, _ string, _ string, _ int) ([]contract.VisualEntity, error) {
	b.calls++
	return []contract.VisualEntity{{}}, nil
}

type countingPhraseSelector struct {
	calls int
}

func (s *countingPhraseSelector) SelectPhrases(_ context.Context, _ phrases.PhraseSelectionRequest) ([]phrases.SelectedPhrase, error) {
	s.calls++
	return []phrases.SelectedPhrase{{Text: "phrase"}}, nil
}

func TestSemanticCacheDeduplicatesNER(t *testing.T) {
	inner := &countingNERBackend{}
	cache := NewSemanticCache(16, time.Hour)
	wrapped := cache.WrapNER(inner)

	for i := 0; i < 2; i++ {
		got, err := wrapped.Extract(context.Background(), "it", "stesso testo", 3)
		if err != nil {
			t.Fatalf("extract %d: %v", i, err)
		}
		if len(got) != 1 {
			t.Fatalf("extract %d: entities = %d, want 1", i, len(got))
		}
	}
	if inner.calls != 1 {
		t.Fatalf("inner calls = %d, want 1 (second call cached)", inner.calls)
	}

	if _, err := wrapped.Extract(context.Background(), "it", "altro testo", 3); err != nil {
		t.Fatalf("extract other text: %v", err)
	}
	if _, err := wrapped.Extract(context.Background(), "it", "stesso testo", 4); err != nil {
		t.Fatalf("extract other limit: %v", err)
	}
	if inner.calls != 3 {
		t.Fatalf("inner calls = %d, want 3 (text and limit are part of the key)", inner.calls)
	}

	stats := cache.Stats()
	if stats.NERHits != 1 || stats.NERMisses != 3 {
		t.Fatalf("stats = %+v, want 1 hit / 3 misses", stats)
	}
}

func TestSemanticCacheDeduplicatesPhraseSelection(t *testing.T) {
	inner := &countingPhraseSelector{}
	cache := NewSemanticCache(16, time.Hour)
	wrapped := cache.WrapPhraseSelector(inner)

	request := phrases.PhraseSelectionRequest{Text: "stesso testo", Limit: 3}
	for i := 0; i < 2; i++ {
		got, err := wrapped.SelectPhrases(context.Background(), request)
		if err != nil {
			t.Fatalf("select %d: %v", i, err)
		}
		if len(got) != 1 || got[0].Text != "phrase" {
			t.Fatalf("select %d: %#v", i, got)
		}
	}
	if inner.calls != 1 {
		t.Fatalf("inner calls = %d, want 1 (second request cached)", inner.calls)
	}

	request.Text = "altro testo"
	if _, err := wrapped.SelectPhrases(context.Background(), request); err != nil {
		t.Fatalf("select other text: %v", err)
	}
	if inner.calls != 2 {
		t.Fatalf("inner calls = %d, want 2", inner.calls)
	}

	stats := cache.Stats()
	if stats.PhraseHits != 1 || stats.PhraseMisses != 2 {
		t.Fatalf("stats = %+v, want 1 hit / 2 misses", stats)
	}
}

type fakeCacheStoreEntry struct {
	kind     string
	payload  []byte
	storedAt time.Time
}

type fakeSemanticCacheStore struct {
	entries map[string]fakeCacheStoreEntry
	loadErr error
	saveErr error
}

func (s *fakeSemanticCacheStore) Load(_ context.Context, key string) ([]byte, time.Time, bool, error) {
	if s.loadErr != nil {
		return nil, time.Time{}, false, s.loadErr
	}
	entry, ok := s.entries[key]
	if !ok {
		return nil, time.Time{}, false, nil
	}
	return entry.payload, entry.storedAt, true, nil
}

func (s *fakeSemanticCacheStore) Save(_ context.Context, key, kind string, payload []byte, storedAt time.Time) error {
	if s.saveErr != nil {
		return s.saveErr
	}
	if s.entries == nil {
		s.entries = make(map[string]fakeCacheStoreEntry)
	}
	s.entries[key] = fakeCacheStoreEntry{kind: kind, payload: append([]byte(nil), payload...), storedAt: storedAt}
	return nil
}

func TestSemanticCachePersistsNERAcrossInstances(t *testing.T) {
	store := &fakeSemanticCacheStore{entries: make(map[string]fakeCacheStoreEntry)}
	inner := &countingNERBackend{}

	first := NewSemanticCache(16, time.Hour)
	first.SetStore(store)
	if _, err := first.WrapNER(inner).Extract(context.Background(), "it", "stesso testo", 3); err != nil {
		t.Fatalf("first extract: %v", err)
	}
	if len(store.entries) != 1 {
		t.Fatalf("store entries = %d, want 1", len(store.entries))
	}

	// A new process-local cache reads the entry from the shared store.
	second := NewSemanticCache(16, time.Hour)
	second.SetStore(store)
	if _, err := second.WrapNER(inner).Extract(context.Background(), "it", "stesso testo", 3); err != nil {
		t.Fatalf("second extract: %v", err)
	}
	if inner.calls != 1 {
		t.Fatalf("inner calls = %d, want 1 (persistent hit)", inner.calls)
	}
	stats := second.Stats()
	if stats.StoreHits != 1 || stats.NERHits != 1 || stats.NERMisses != 0 {
		t.Fatalf("second stats = %+v, want 1 store hit / 1 ner hit / 0 misses", stats)
	}
}

func TestSemanticCachePersistsPhrasesAcrossInstances(t *testing.T) {
	store := &fakeSemanticCacheStore{entries: make(map[string]fakeCacheStoreEntry)}
	inner := &countingPhraseSelector{}
	request := phrases.PhraseSelectionRequest{Text: "stesso testo", Limit: 3}

	first := NewSemanticCache(16, time.Hour)
	first.SetStore(store)
	if _, err := first.WrapPhraseSelector(inner).SelectPhrases(context.Background(), request); err != nil {
		t.Fatalf("first select: %v", err)
	}

	second := NewSemanticCache(16, time.Hour)
	second.SetStore(store)
	if _, err := second.WrapPhraseSelector(inner).SelectPhrases(context.Background(), request); err != nil {
		t.Fatalf("second select: %v", err)
	}
	if inner.calls != 1 {
		t.Fatalf("inner calls = %d, want 1 (persistent hit)", inner.calls)
	}
	if stats := second.Stats(); stats.StoreHits != 1 || stats.PhraseHits != 1 {
		t.Fatalf("second stats = %+v, want 1 store hit / 1 phrase hit", stats)
	}
}

func TestSemanticCacheExpiredStoreEntryIsAMiss(t *testing.T) {
	store := &fakeSemanticCacheStore{entries: map[string]fakeCacheStoreEntry{}}
	inner := &countingNERBackend{}
	cache := NewSemanticCache(16, time.Hour)
	cache.SetStore(store)
	key := cache.key("ner", "it", "3", "testo vecchio")
	store.entries[key] = fakeCacheStoreEntry{
		kind:     "ner",
		payload:  []byte(`[{}]`),
		storedAt: time.Now().Add(-2 * time.Hour),
	}
	if _, err := cache.WrapNER(inner).Extract(context.Background(), "it", "testo vecchio", 3); err != nil {
		t.Fatalf("extract: %v", err)
	}
	if inner.calls != 1 {
		t.Fatalf("inner calls = %d, want 1 (expired entry recomputed)", inner.calls)
	}
}

func TestSemanticCacheCorruptStoreEntryIsAMiss(t *testing.T) {
	store := &fakeSemanticCacheStore{entries: map[string]fakeCacheStoreEntry{}}
	inner := &countingNERBackend{}
	cache := NewSemanticCache(16, time.Hour)
	cache.SetStore(store)
	key := cache.key("ner", "it", "3", "testo corrotto")
	store.entries[key] = fakeCacheStoreEntry{
		kind:     "ner",
		payload:  []byte(`{not-json`),
		storedAt: time.Now(),
	}
	if _, err := cache.WrapNER(inner).Extract(context.Background(), "it", "testo corrotto", 3); err != nil {
		t.Fatalf("extract: %v", err)
	}
	if inner.calls != 1 {
		t.Fatalf("inner calls = %d, want 1 (corrupt entry recomputed)", inner.calls)
	}
}

func TestSemanticCacheProbeMarksHits(t *testing.T) {
	store := &fakeSemanticCacheStore{entries: make(map[string]fakeCacheStoreEntry)}
	inner := &countingNERBackend{}

	first := NewSemanticCache(16, time.Hour)
	first.SetStore(store)
	if _, err := first.WrapNER(inner).Extract(context.Background(), "it", "testo", 3); err != nil {
		t.Fatalf("first extract: %v", err)
	}

	second := NewSemanticCache(16, time.Hour)
	second.SetStore(store)
	wrapped := second.WrapNER(inner)

	ctx, probe := WithCacheProbe(context.Background())
	if _, err := wrapped.Extract(ctx, "it", "testo", 3); err != nil {
		t.Fatalf("store hit extract: %v", err)
	}
	if !probe.Hit() || !probe.StoreHit() {
		t.Fatalf("store probe = hit %v storeHit %v, want true/true", probe.Hit(), probe.StoreHit())
	}

	ctx, probe = WithCacheProbe(context.Background())
	if _, err := wrapped.Extract(ctx, "it", "testo", 3); err != nil {
		t.Fatalf("memory hit extract: %v", err)
	}
	if !probe.Hit() || probe.StoreHit() {
		t.Fatalf("memory probe = hit %v storeHit %v, want true/false", probe.Hit(), probe.StoreHit())
	}
}

func TestSemanticCacheStoreErrorIsAMiss(t *testing.T) {
	store := &fakeSemanticCacheStore{loadErr: context.DeadlineExceeded}
	inner := &countingNERBackend{}
	cache := NewSemanticCache(16, time.Hour)
	cache.SetStore(store)
	if _, err := cache.WrapNER(inner).Extract(context.Background(), "it", "testo", 3); err != nil {
		t.Fatalf("extract must not fail on a cache error: %v", err)
	}
	if inner.calls != 1 {
		t.Fatalf("inner calls = %d, want 1", inner.calls)
	}
	if stats := cache.Stats(); stats.StoreErrors == 0 {
		t.Fatalf("stats = %+v, want StoreErrors > 0", stats)
	}
}

func TestSemanticCacheNilReceiversStayNil(t *testing.T) {
	var cache *SemanticCache
	if got := cache.WrapNER(nil); got != nil {
		t.Fatalf("WrapNER(nil) = %#v, want nil", got)
	}
	if got := cache.WrapPhraseSelector(nil); got != nil {
		t.Fatalf("WrapPhraseSelector(nil) = %#v, want nil", got)
	}
}
