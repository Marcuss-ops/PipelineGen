package gencore

import (
	"context"
	"errors"
	"strings"
	"testing"

	"go.uber.org/zap"

	scriptports "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/ports"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func softFloorTestPlan(segments ...scriptpkg.ScriptSegment) *scriptpkg.ResolvedGenerationPlan {
	return &scriptpkg.ResolvedGenerationPlan{
		Model: "gemma4:e4b", Language: "it", TargetWords: 60,
		Segments: segments,
	}
}

// TestSoftFloorLedgerCapsAcceptedSegments pins the run-level contract: a small
// deficit is tolerated twice per run, not on every scene.
func TestSoftFloorLedgerCapsAcceptedSegments(t *testing.T) {
	segments := []scriptpkg.ScriptSegment{
		{ID: "s1", Topic: "one", TargetWords: 20, MinWords: 10},
		{ID: "s2", Topic: "two", TargetWords: 20, MinWords: 10},
		{ID: "s3", Topic: "three", TargetWords: 20, MinWords: 10},
	}
	plan := softFloorTestPlan(segments...)
	gen := &fakeOllamaGen{result: &scriptports.GenerationResult{Script: textOfNWords(8)}}
	engine := NewEngine(gen, nil, zap.NewNop())
	engine.ConfigureSegmentSoftFloorMax(2)

	if _, err := engine.generateSegments(context.Background(), plan, scriptports.TextGenerationRequest{Model: "gemma4:e4b"}); err == nil {
		t.Fatal("third soft-floor segment must fail the run")
	}
	if gen.calls.Load() == 0 {
		t.Fatal("generator must run")
	}
}

// TestSoftFloorDisabledAtZero keeps the explicit kill switch.
func TestSoftFloorDisabledAtZero(t *testing.T) {
	plan := softFloorTestPlan(scriptpkg.ScriptSegment{ID: "s1", Topic: "one", TargetWords: 20, MinWords: 10})
	gen := &fakeOllamaGen{result: &scriptports.GenerationResult{Script: textOfNWords(8)}}
	engine := NewEngine(gen, nil, zap.NewNop())
	engine.ConfigureSegmentSoftFloorMax(0)
	if _, err := engine.generateSegments(context.Background(), plan, scriptports.TextGenerationRequest{Model: "gemma4:e4b"}); err == nil {
		t.Fatal("soft floor disabled must fail an 8/10 segment")
	}
}

func TestSoftFloorSingleSegmentStillAccepted(t *testing.T) {
	plan := softFloorTestPlan(scriptpkg.ScriptSegment{ID: "epilogo", Topic: "epilogo", TargetWords: 150, MinWords: 90})
	// The original regression was an 86-word epilogue against 90 (a 4-word
	// deficit, now beyond the floor). The boundary case that must stay
	// accepted is a deficit inside the absolute 3-word floor.
	gen := &fakeOllamaGen{result: &scriptports.GenerationResult{Script: textOfNWords(88)}}
	engine := NewEngine(gen, nil, zap.NewNop())
	if accepted, err := engine.exhaustedAttemptOutcome(plan, 0, plan.Segments[0],
		segmentBudgetFor(plan, 0, 40),
		exhaustedAttemptState{lastCandidate: textOfNWords(88), lastWords: 88, lastReasons: []string{"segment[0] words=88 below effective minimum=90 (requested_minimum=90 target=150)"}},
		newSoftFloorLedger(2)); err != nil || accepted == "" {
		t.Fatalf("direct soft-floor outcome = %q, %v; budget=%+v settings=%+v", accepted, err, segmentBudgetFor(plan, 0, 40), engine.segmentSettings())
	}
	t.Logf("settings=%+v", engine.segmentSettings())
	result, err := engine.generateSegments(context.Background(), plan, scriptports.TextGenerationRequest{Model: "gemma4:e4b"})
	if err != nil {
		t.Fatalf("2-word deficit on a single scene must be accepted: %v", err)
	}
	if result == nil || strings.TrimSpace(result.Script) == "" {
		t.Fatal("accepted scene must produce text")
	}
}

func TestSegmentCacheHitSkipsGeneration(t *testing.T) {
	plan := softFloorTestPlan(scriptpkg.ScriptSegment{ID: "s1", Topic: "one", TargetWords: 20, MinWords: 8})
	plan.Project = "garlasco"
	gen := &fakeOllamaGen{result: &scriptports.GenerationResult{Script: textOfNWords(12)}}
	engine := NewEngine(gen, nil, zap.NewNop())
	cache := newFakeScriptMemoryGate()
	engine.SetSegmentCache(cache)

	req := scriptports.TextGenerationRequest{Model: "gemma4:e4b"}
	first, err := engine.generateSegments(context.Background(), plan, req)
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	if first == nil {
		t.Fatal("first run must produce a result")
	}
	callsAfterFirst := gen.calls.Load()
	if callsAfterFirst == 0 {
		t.Fatal("first run must call the generator")
	}
	second, err := engine.generateSegments(context.Background(), plan, req)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if gen.calls.Load() != callsAfterFirst {
		t.Fatalf("second run regenerated: calls %d -> %d", callsAfterFirst, gen.calls.Load())
	}
	if second == nil || second.Script != first.Script {
		t.Fatalf("cached result = %+v, want %+v", second, first)
	}
}

func TestSegmentCacheKeyChangesWithContract(t *testing.T) {
	base := softFloorTestPlan(scriptpkg.ScriptSegment{ID: "s1", Topic: "one", TargetWords: 20, MinWords: 8})
	segment := base.Segments[0]
	req := scriptports.TextGenerationRequest{Prompt: "p", SourceText: "source"}
	original := segmentCacheKey(base, segment, req)

	changedModel := softFloorTestPlan(segment)
	changedModel.Model = "gemma4:2b"
	if segmentCacheKey(changedModel, segment, req) == original {
		t.Fatal("model change must change the key")
	}
	changedMin := segment
	changedMin.MinWords = 9
	if segmentCacheKey(base, changedMin, req) == original {
		t.Fatal("min_words change must change the key")
	}
	changedPrompt := req
	changedPrompt.SegmentAssignment = "different"
	if segmentCacheKey(base, segment, changedPrompt) == original {
		t.Fatal("prompt change must change the key")
	}
	if segmentCacheKey(base, segment, req) != original {
		t.Fatal("the key must be deterministic")
	}
}

func TestSegmentCacheBypassedByForceRefresh(t *testing.T) {
	plan := softFloorTestPlan(scriptpkg.ScriptSegment{ID: "s1", Topic: "one", TargetWords: 20, MinWords: 8})
	gen := &fakeOllamaGen{result: &scriptports.GenerationResult{Script: textOfNWords(12)}}
	engine := NewEngine(gen, nil, zap.NewNop())
	engine.SetSegmentCache(newFakeScriptMemoryGate())

	req := scriptports.TextGenerationRequest{Model: "gemma4:e4b"}
	if _, err := engine.generateSegments(context.Background(), plan, req); err != nil {
		t.Fatalf("first run: %v", err)
	}
	before := gen.calls.Load()
	forced := *plan
	forced.ForceRefresh = true
	if _, err := engine.generateSegments(context.Background(), &forced, req); err != nil {
		t.Fatalf("forced run: %v", err)
	}
	if gen.calls.Load() == before {
		t.Fatal("force_refresh must bypass the segment cache")
	}
}

// TestSegmentCacheHitRevalidatesText seeds a too-short text under the exact
// key: the hit must be rejected and the generator consulted.
func TestSegmentCacheHitRevalidatesText(t *testing.T) {
	plan := softFloorTestPlan(scriptpkg.ScriptSegment{ID: "s1", Topic: "one", TargetWords: 20, MinWords: 8})
	gen := &fakeOllamaGen{result: &scriptports.GenerationResult{Script: textOfNWords(12)}}
	engine := NewEngine(gen, nil, zap.NewNop())
	cache := newFakeScriptMemoryGate()
	engine.SetSegmentCache(cache)

	segmentReq := scriptports.TextGenerationRequest{Model: "gemma4:e4b"}
	key := segmentCacheKey(plan, plan.Segments[0], segmentReq)
	cache.entries[cache.cacheKey(segmentCacheSpace(plan), segmentCacheMode, key)] = &scriptports.GenerationOutput{
		OutputText: textOfNWords(3),
	}
	if _, err := engine.generateSegments(context.Background(), plan, segmentReq); err != nil {
		t.Fatalf("generation after a bad cache hit: %v", err)
	}
	if gen.calls.Load() == 0 {
		t.Fatal("a cached text that fails the current gates must not be used")
	}
}

type failingSegmentCache struct{ fakeScriptMemoryGate }

func (f *failingSegmentCache) FindExactOutput(context.Context, string, string, string) (*scriptports.GenerationOutput, error) {
	return nil, errors.New("cache unavailable")
}

func TestSegmentCacheErrorIsNonFatal(t *testing.T) {
	plan := softFloorTestPlan(scriptpkg.ScriptSegment{ID: "s1", Topic: "one", TargetWords: 20, MinWords: 8})
	gen := &fakeOllamaGen{result: &scriptports.GenerationResult{Script: textOfNWords(12)}}
	engine := NewEngine(gen, nil, zap.NewNop())
	engine.SetSegmentCache(&failingSegmentCache{fakeScriptMemoryGate: *newFakeScriptMemoryGate()})

	if _, err := engine.generateSegments(context.Background(), plan, scriptports.TextGenerationRequest{Model: "gemma4:e4b"}); err != nil {
		t.Fatalf("cache read error must not fail generation: %v", err)
	}
	if gen.calls.Load() == 0 {
		t.Fatal("generation must proceed after a cache error")
	}
}
