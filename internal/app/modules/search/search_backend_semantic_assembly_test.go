package search

import (
	"context"
	"strings"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/assets/search"
)

// Ticket 09: the ANN lane hydrates media_assets through GetMany. Until the
// catalog row carried its measured facts, every ANN hit had AssemblyReady=nil
// and no duration/geometry, so selecting a clip cost one operator GET per
// candidate. These tests pin the projection so a future hydration rewrite
// cannot silently drop it again.
func TestSemanticHydrationCarriesMeasuredAssemblyFacts(t *testing.T) {
	notReady := false
	reg := &mockEmbeddingRegistry{vec: []float32{0.1}}
	vs := &mockVectorStore{
		annRes: []search.VectorSearchResult{{AssetID: "clip-1", Score: 0.9}},
	}
	mr := &mockMediaReader{
		assets: []search.MediaAsset{{
			ID:                  "clip-1",
			Name:                "clip one",
			MediaType:           "video",
			Source:              "youtube",
			LifecycleState:      "ACTIVE",
			DurationMs:          61_000,
			Width:               1920,
			Height:              1080,
			FPS:                 "25/1",
			AssemblyReady:       &notReady,
			AssemblyReadyReason: "b_frames=2 (atteso 0)",
			ExtradataSHA256:     "abc123",
			HasBFrames:          2,
		}},
	}
	b := newSemanticBackend(reg, vs, mr, &mockDelivery{})

	candidates, err := b.Search(context.Background(), search.Query{
		Text:  "totti",
		Mode:  search.RetrievalModeANN,
		Limit: 5,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(candidates) != 1 {
		t.Fatalf("expected 1 candidate, got %d", len(candidates))
	}
	c := candidates[0]
	if c.DurationMs != 61_000 || c.Width != 1920 || c.Height != 1080 || c.FPS != "25/1" {
		t.Fatalf("measured geometry not projected: duration=%d %dx%d fps=%q",
			c.DurationMs, c.Width, c.Height, c.FPS)
	}
	if c.AssemblyReady == nil || *c.AssemblyReady {
		t.Fatalf("assembly_ready = %v, want measured false", c.AssemblyReady)
	}
	if !strings.Contains(c.AssemblyReadyReason, "b_frames=2") {
		t.Fatalf("reason = %q, want the measured deficiency", c.AssemblyReadyReason)
	}
	if c.HasBFrames != 2 || c.ExtradataSHA256 != "abc123" {
		t.Fatalf("assembly facts not projected: %+v", c)
	}
}

func TestSemanticHydrationLeavesUnmeasuredReadinessUnknown(t *testing.T) {
	vs := &mockVectorStore{
		annRes: []search.VectorSearchResult{{AssetID: "legacy", Score: 0.5}},
	}
	mr := &mockMediaReader{
		assets: []search.MediaAsset{{
			ID:             "legacy",
			Name:           "old clip",
			MediaType:      "video",
			LifecycleState: "ACTIVE",
			DurationMs:     12_000,
		}},
	}
	b := newSemanticBackend(&mockEmbeddingRegistry{vec: []float32{0.1}}, vs, mr, &mockDelivery{})

	candidates, err := b.Search(context.Background(), search.Query{
		Text:  "old",
		Mode:  search.RetrievalModeANN,
		Limit: 5,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(candidates) != 1 {
		t.Fatalf("expected 1 candidate, got %d", len(candidates))
	}
	if candidates[0].AssemblyReady != nil {
		t.Fatalf("assembly_ready = %v, want nil for an unmeasured row", *candidates[0].AssemblyReady)
	}
	if candidates[0].AssemblyReadyReason != "" {
		t.Fatalf("reason = %q, want empty for an unmeasured row", candidates[0].AssemblyReadyReason)
	}
}

func TestSemanticAssemblyFilterDropsUnmeasuredRows(t *testing.T) {
	ready := true
	vs := &mockVectorStore{
		annRes: []search.VectorSearchResult{
			{AssetID: "ready-1", Score: 0.9},
			{AssetID: "old-1", Score: 0.8},
		},
	}
	mr := &mockMediaReader{
		assets: []search.MediaAsset{
			{ID: "ready-1", Name: "ready", MediaType: "video", LifecycleState: "ACTIVE", AssemblyReady: &ready},
			{ID: "old-1", Name: "old", MediaType: "video", LifecycleState: "ACTIVE"},
		},
	}
	b := newSemanticBackend(&mockEmbeddingRegistry{vec: []float32{0.1}}, vs, mr, &mockDelivery{})

	candidates, err := b.Search(context.Background(), search.Query{
		Text:    "clip",
		Mode:    search.RetrievalModeANN,
		Limit:   5,
		Filters: search.Filters{AssemblyReady: &ready},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(candidates) != 1 || candidates[0].AssetID != "ready-1" {
		t.Fatalf("assembly_ready=true returned %+v, want only ready-1 (unknown is not ready)", candidates)
	}
	if vs.lastAnnReq == nil {
		t.Fatal("expected ANN Search to be called")
	}
	if vs.lastAnnReq.Limit <= 5 {
		t.Fatalf("pgvector fetch limit = %d, want the bounded over-fetch window", vs.lastAnnReq.Limit)
	}
}
