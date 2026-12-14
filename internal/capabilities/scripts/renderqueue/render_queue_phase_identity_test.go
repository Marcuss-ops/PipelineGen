package renderqueue

import (
	"context"
	"strconv"
	"testing"

	kernobs "github.com/Marcuss-ops/PipelineGen/internal/kernel/observability"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/script/renderqueue"
)

const testSourceSHA = "aabbccddeeff00112233445566778899aabbccddeeff00112233445566778899"

func newRunCtx(t *testing.T) (context.Context, *kernobs.Run) {
	t.Helper()
	obs := kernobs.NewRunObserver(nil)
	run := obs.StartRun(context.Background(), kernobs.RunInfo{JobID: "job-render-identity", AttemptID: "attempt-1"})
	return kernobs.WithRun(context.Background(), run), run
}

// TestRecordRenderingGenPhasesCarriesRenderIdentity pins ticket 01: a phase row
// without the source digest, the output window and the strategy collapses into
// its own observation id, so the waste projection can never see a duplicate
// render. The producer must stamp all three.
func TestRecordRenderingGenPhasesCarriesRenderIdentity(t *testing.T) {
	ctx, run := newRunCtx(t)
	artifact := &renderqueue.RenderArtifact{
		SizeBytes:  4 << 20,
		DurationUS: 13_000_000,
		Backend:    "chronon_vulkan",
		RenderMS:   56_000,
		PlanMS:     120,
		HashMS:     40,
		ProbeMS:    25,
		UploadMS:   90,
	}
	recordRenderingGenPhases(ctx, artifact, renderPhaseFacts{SourceSHA256: testSourceSHA, OutputDurationMS: 13_000, Strategy: "chronon_vulkan"})

	var sawRender, sawUpload bool
	for _, op := range run.Report().Operations {
		if op.SourceSHA256 != testSourceSHA {
			t.Errorf("operation %s source_sha256 = %q, want the plan digest", op.Operation, op.SourceSHA256)
		}
		if op.OutputDurationMS != 13_000 {
			t.Errorf("operation %s output_duration_ms = %d, want 13000", op.Operation, op.OutputDurationMS)
		}
		if op.Strategy != "chronon_vulkan" {
			t.Errorf("operation %s strategy = %q, want chronon_vulkan", op.Operation, op.Strategy)
		}
		switch op.Operation {
		case "render":
			sawRender = true
			if op.CacheHit {
				t.Errorf("fresh render marked as cache hit")
			}
		case "objectstore_upload":
			sawUpload = true
			if op.OutputSizeBytes != 4<<20 {
				t.Errorf("upload output_size_bytes = %d, want %d", op.OutputSizeBytes, int64(4<<20))
			}
		}
	}
	if !sawRender || !sawUpload {
		t.Fatalf("missing render/upload operations: %+v", run.Report().Operations)
	}
}

// TestRecordRenderingGenPhasesRecordsCacheHit pins the second half of ticket 01:
// on a cache hit no worker phase runs, so the historical loop recorded nothing
// and the request vanished from the report. The hit must be one explicit render
// operation with a measured lookup duration.
func TestRecordRenderingGenPhasesRecordsCacheHit(t *testing.T) {
	ctx, run := newRunCtx(t)
	artifact := &renderqueue.RenderArtifact{SizeBytes: 1 << 20, DurationUS: 6_000_000, Backend: "chronon_vulkan"}

	recordRenderingGenPhases(ctx, artifact, renderPhaseFacts{
		SourceSHA256: testSourceSHA, OutputDurationMS: 6_000, Strategy: "chronon_vulkan",
		CacheHit: true, CacheLookupMS: 7,
	})

	ops := run.Report().Operations
	if len(ops) != 1 {
		t.Fatalf("operations = %d, want exactly the cache-hit fact: %+v", len(ops), ops)
	}
	op := ops[0]
	if op.Operation != "render" || !op.CacheHit {
		t.Fatalf("cache hit operation = %+v, want render with cache_hit", op)
	}
	if op.DurationMs != 7 {
		t.Fatalf("cache hit duration = %d ms, want the measured lookup 7 ms", op.DurationMs)
	}
}

// TestDuplicateRenderIdentityIsDetectable is the end of the chain. The waste
// projection derives render identity as source|output_duration|strategy
// (performance.renderIdentity), so two renders of the same window must produce
// the SAME key — otherwise they can never be collapsed into one duplicate.
func TestDuplicateRenderIdentityIsDetectable(t *testing.T) {
	ctx, run := newRunCtx(t)
	artifact := &renderqueue.RenderArtifact{SizeBytes: 1 << 20, DurationUS: 6_000_000, Backend: "chronon_vulkan", RenderMS: 48_000}
	for i := 0; i < 2; i++ {
		recordRenderingGenPhases(ctx, artifact, renderPhaseFacts{
			SourceSHA256: testSourceSHA, OutputDurationMS: 6_000, Strategy: "chronon_vulkan",
		})
	}

	var identities []string
	for _, op := range run.Report().Operations {
		if op.Operation != "render" {
			continue
		}
		identities = append(identities, op.SourceSHA256+"|"+strconv.FormatInt(op.OutputDurationMS, 10)+"|"+op.Strategy)
	}
	if len(identities) != 2 {
		t.Fatalf("render operations = %d, want 2", len(identities))
	}
	if identities[0] != identities[1] {
		t.Fatalf("identical renders produced different identities: %q vs %q", identities[0], identities[1])
	}
}
