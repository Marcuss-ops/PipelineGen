package jobs

import (
	"testing"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func verbatimEnvelope(scenes, targetWords int) *scriptpkg.GenerationEnvelopeV2 {
	env := longformEnvelope(scenes, targetWords)
	env.Items[0].ScriptParams.SourceTextVerbatim = true
	return env
}

func handlerWithLanes(longformMax, verbatimMax int) *GenerateJobHandler {
	h := &GenerateJobHandler{}
	h.SetLongformLane(longformMax, 20, 60)
	h.SetVerbatimLane(verbatimMax, 20, 60)
	return h
}

// TestVerbatimEnvelopeDetection pins the classifier: only an envelope whose
// EVERY item narrates verbatim is exempt from the text-model lane.
func TestVerbatimEnvelopeDetection(t *testing.T) {
	if IsVerbatimEnvelope(nil) {
		t.Fatal("nil envelope must not be verbatim")
	}
	if !IsVerbatimEnvelope(verbatimEnvelope(25, 2000)) {
		t.Fatal("verbatim envelope must be detected")
	}
	if IsVerbatimEnvelope(longformEnvelope(25, 2000)) {
		t.Fatal("generative envelope must not be verbatim")
	}
	mixed := longformEnvelope(25, 2000)
	mixed.Items = append(mixed.Items, scriptpkg.GenerationItemV2{
		ScriptParams: scriptpkg.ScriptSpec{SourceTextVerbatim: true},
	})
	if IsVerbatimEnvelope(mixed) {
		t.Fatal("mixed envelope must keep the longform lane: one item still calls the model")
	}
}

// TestVerbatimLaneSeparateFromGenerativeLane pins the structural fix for the
// 2026-12-23 queue: a verbatim heavy job must be admitted while the generative
// lane is full, and its own capacity must still be bounded.
func TestVerbatimLaneSeparateFromGenerativeLane(t *testing.T) {
	h := handlerWithLanes(2, 4)

	releaseGen1, deferGen1 := h.acquireLongformLane(longformEnvelope(90, 3000))
	releaseGen2, deferGen2 := h.acquireLongformLane(longformEnvelope(90, 3000))
	if deferGen1 != nil || deferGen2 != nil {
		t.Fatalf("generative lane should admit 2 jobs: d1=%v d2=%v", deferGen1, deferGen2)
	}
	if _, deferred := h.acquireLongformLane(longformEnvelope(90, 3000)); deferred == nil {
		t.Fatal("third generative job must be deferred while the generative lane is full")
	}

	// The generative lane is full, but verbatim has its own four slots.
	var verbatimReleases []func()
	for i := 0; i < 4; i++ {
		release, deferred := h.acquireLongformLane(verbatimEnvelope(90, 3000))
		if deferred != nil || release == nil {
			t.Fatalf("verbatim job %d deferred=%v slot=%t while only the generative lane is full", i, deferred, release != nil)
		}
		verbatimReleases = append(verbatimReleases, release)
	}
	if _, deferred := h.acquireLongformLane(verbatimEnvelope(90, 3000)); deferred == nil {
		t.Fatal("fifth verbatim job must be deferred: the verbatim lane is still bounded")
	}

	for _, release := range verbatimReleases {
		release()
	}
	releaseGen1()
	releaseGen2()
}

// TestVerbatimLaneIgnoresShortJobs keeps the longform threshold common to both
// lanes: a tiny verbatim payload must not occupy a slot.
func TestVerbatimLaneIgnoresShortJobs(t *testing.T) {
	h := handlerWithLanes(1, 1)
	release, deferred := h.acquireLongformLane(verbatimEnvelope(5, 300))
	if deferred != nil || release != nil {
		t.Fatalf("short verbatim job deferred=%v slot=%t; want no lane involvement", deferred, release != nil)
	}
}

// TestSetLongformLaneOnReleaseCoversBothLanes pins the wake-up wiring: both
// lanes must fire the same callback so a deferred job is re-queued immediately.
func TestSetLongformLaneOnReleaseCoversBothLanes(t *testing.T) {
	h := handlerWithLanes(1, 1)
	woke := make(chan struct{}, 2)
	h.SetLongformLaneOnRelease(func() { woke <- struct{}{} })

	releaseGen, _ := h.acquireLongformLane(longformEnvelope(90, 3000))
	releaseGen()
	<-woke

	releaseVerb, _ := h.acquireLongformLane(verbatimEnvelope(90, 3000))
	releaseVerb()
	<-woke
}
