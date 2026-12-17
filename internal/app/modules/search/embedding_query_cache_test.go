package search

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"

	searchpkg "github.com/Marcuss-ops/PipelineGen/internal/capabilities/assets/search"
)

type countingTextEmbedder struct {
	calls atomic.Int64
	fail  bool
}

func (c *countingTextEmbedder) Embed(_ context.Context, text string) ([]float32, error) {
	c.calls.Add(1)
	if c.fail || text == "boom" {
		return nil, errors.New("embed failed")
	}
	return []float32{1, 2, 3}, nil
}

func TestEmbeddingRegistryAdapterCachesQueryVectors(t *testing.T) {
	ctx := context.Background()
	fake := &countingTextEmbedder{}
	reg := NewEmbeddingRegistryAdapter(fake, nil)

	first, err := reg.EmbedQuery(ctx, searchpkg.ChannelText, "Mario")
	if err != nil {
		t.Fatalf("first EmbedQuery: %v", err)
	}
	if fake.calls.Load() != 1 {
		t.Fatalf("underlying calls = %d, want 1", fake.calls.Load())
	}

	first[0] = 99 // caller mutation must not poison the cached vector
	second, err := reg.EmbedQuery(ctx, searchpkg.ChannelText, "Mario")
	if err != nil {
		t.Fatalf("second EmbedQuery: %v", err)
	}
	if fake.calls.Load() != 1 {
		t.Fatalf("underlying calls after cache hit = %d, want 1", fake.calls.Load())
	}
	if second[0] != 1 || second[1] != 2 || second[2] != 3 {
		t.Fatalf("cached vector = %v, want [1 2 3]", second)
	}

	if _, err := reg.EmbedQuery(ctx, searchpkg.ChannelText, "Luigi"); err != nil {
		t.Fatalf("different query: %v", err)
	}
	if fake.calls.Load() != 2 {
		t.Fatalf("underlying calls after a different text = %d, want 2", fake.calls.Load())
	}

	if _, err := reg.EmbedQuery(ctx, searchpkg.ChannelTranscript, "Mario"); err != nil {
		t.Fatalf("transcript channel: %v", err)
	}
	if fake.calls.Load() != 3 {
		t.Fatalf("underlying calls after the same text on another channel = %d, want 3", fake.calls.Load())
	}

	if _, err := reg.EmbedQuery(ctx, searchpkg.ChannelText, "boom"); err == nil {
		t.Fatal("expected embed error for boom")
	}
	if _, err := reg.EmbedQuery(ctx, searchpkg.ChannelText, "boom"); err == nil {
		t.Fatal("expected embed error for boom on second call")
	}
	if fake.calls.Load() != 5 {
		t.Fatalf("underlying calls after two failing queries = %d, want 5 (errors must not be cached)", fake.calls.Load())
	}
}
