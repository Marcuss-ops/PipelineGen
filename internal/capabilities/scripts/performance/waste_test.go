package performance

import (
	"strings"
	"testing"

	kernobs "github.com/Marcuss-ops/PipelineGen/internal/kernel/observability"
)

func TestWasteSummaryCountsDuplicateRendersAndReencode(t *testing.T) {
	run := kernobs.RunReport{
		JobID: "job-1",
		Operations: []kernobs.OperationReport{
			// The same source bytes rendered twice for two scenes: one request
			// is duplicate work, and the projection must say so.
			{ObservationID: "op-1", Operation: "render", SourceSHA256: "sha-a", OutputDurationMS: 6000, Strategy: "chronon_vulkan", DurationMs: 48000},
			{ObservationID: "op-2", Operation: "render", SourceSHA256: "sha-a", OutputDurationMS: 6000, Strategy: "chronon_vulkan", DurationMs: 47000},
			// A different window of the same source is a different render.
			{ObservationID: "op-3", Operation: "render", SourceSHA256: "sha-a", OutputDurationMS: 52000, Strategy: "chronon_vulkan", DurationMs: 51000},
			// A cache hit is a request that cost no render.
			{ObservationID: "op-4", Operation: "render", SourceSHA256: "sha-b", OutputDurationMS: 6000, Strategy: "chronon_vulkan", CacheHit: true},
			// The canonical re-encode after a native render.
			{ObservationID: "op-5", Operation: "encode", DurationMs: 15667},
			{ObservationID: "op-6", Operation: "encode", DurationMs: 15000},
			// Traffic and a delivery retried twice.
			{ObservationID: "op-7", Operation: "upload", Bytes: 1024 * 1024},
			{ObservationID: "op-8", Operation: "drive_publish", Bytes: 2 * 1024 * 1024, Attempts: 3},
			// A non-delivery operation with attempts must not count as a
			// delivery retry.
			{ObservationID: "op-9", Operation: "render", SourceSHA256: "sha-c", Attempts: 4},
		},
	}
	got := wasteSummary(run)
	if got.RenderRequests != 5 {
		t.Fatalf("render requests = %d, want 5", got.RenderRequests)
	}
	if got.RenderUnique != 4 {
		t.Fatalf("render unique = %d, want 4 (sha-a/6000, sha-a/52000, sha-b/6000, sha-c/0)", got.RenderUnique)
	}
	if got.DuplicateRenders() != 1 {
		t.Fatalf("duplicate renders = %d, want 1", got.DuplicateRenders())
	}
	if got.RenderCacheHits != 1 {
		t.Fatalf("cache hits = %d, want 1", got.RenderCacheHits)
	}
	if got.CanonicalReencodeMS != 30667 {
		t.Fatalf("canonical re-encode = %dms, want 30667", got.CanonicalReencodeMS)
	}
	if got.BytesTransferred != 3*1024*1024 {
		t.Fatalf("bytes transferred = %d, want %d", got.BytesTransferred, 3*1024*1024)
	}
	if got.DeliveryRetries != 2 {
		t.Fatalf("delivery retries = %d, want 2 (attempts 3 = two retries)", got.DeliveryRetries)
	}
}

func TestWasteSummaryKeepsUnknownRendersDistinct(t *testing.T) {
	// A row without a source hash must not collapse into one identity: two
	// unknown renders are two facts, not one duplicate.
	run := kernobs.RunReport{Operations: []kernobs.OperationReport{
		{ObservationID: "op-1", Operation: "render"},
		{ObservationID: "op-2", Operation: "render"},
	}}
	got := wasteSummary(run)
	if got.RenderUnique != 2 || got.DuplicateRenders() != 0 {
		t.Fatalf("unique=%d duplicate=%d, want 2/0", got.RenderUnique, got.DuplicateRenders())
	}
}

func TestAggregateSumsWasteAndTextRendersIt(t *testing.T) {
	reports := []PerformanceReport{
		{JobID: "a", Waste: WasteSummary{RenderRequests: 3, RenderUnique: 2, CanonicalReencodeMS: 1000, BytesTransferred: 2048, DeliveryRetries: 1}},
		{JobID: "b", Waste: WasteSummary{RenderRequests: 2, RenderUnique: 2, CanonicalReencodeMS: 500}},
	}
	agg := Aggregate(reports)
	if agg.Waste.RenderRequests != 5 || agg.Waste.RenderUnique != 4 || agg.Waste.CanonicalReencodeMS != 1500 {
		t.Fatalf("aggregate waste = %+v", agg.Waste)
	}
	if agg.Waste.DuplicateRenders() != 1 {
		t.Fatalf("aggregate duplicate renders = %d, want 1", agg.Waste.DuplicateRenders())
	}
	text := RenderText(agg)
	for _, want := range []string{"waste: renders 5", "duplicate 1", "canonical re-encode 1.50s", "transferred 2.0KiB", "delivery retries 1"} {
		if !strings.Contains(text, want) {
			t.Fatalf("text output missing %q:\n%s", want, text)
		}
	}
}
