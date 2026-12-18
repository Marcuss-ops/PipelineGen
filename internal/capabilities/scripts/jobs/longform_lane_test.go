package jobs

import (
	"sync/atomic"
	"testing"
	"time"

	"go.uber.org/zap"

	job "github.com/Marcuss-ops/PipelineGen/internal/kernel/job"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func longformEnvelope(scenes, targetWords int) *scriptpkg.GenerationEnvelopeV2 {
	segments := make([]scriptpkg.ScriptSegment, scenes)
	for i := range segments {
		segments[i] = scriptpkg.ScriptSegment{ID: "s", Topic: "t"}
	}
	return &scriptpkg.GenerationEnvelopeV2{Items: []scriptpkg.GenerationItemV2{{
		ScriptParams: scriptpkg.ScriptSpec{Segments: segments, TargetWords: targetWords},
	}}}
}

func handlerWithLane(max int) *GenerateJobHandler {
	h := &GenerateJobHandler{log: zap.NewNop()}
	h.SetLongformLane(max, 20, 60)
	return h
}

// TestLongformLaneSerializesTwoJobs pins the measured incident: two heavy jobs
// cannot enter together; the second gets a deferral, and starts after release.
func TestLongformLaneSerializesTwoJobs(t *testing.T) {
	h := handlerWithLane(1)
	release, deferred := h.acquireLongformLane(longformEnvelope(90, 3000))
	if deferred != nil || release == nil {
		t.Fatalf("first acquire deferred=%v (slot=%t); want a slot", deferred, release != nil)
	}
	if _, second := h.acquireLongformLane(longformEnvelope(90, 3000)); second == nil {
		t.Fatal("second longform must be deferred while the first holds the slot")
	} else if _, ok := job.AsDeferral(second); !ok {
		t.Fatalf("second refusal = %T %v, want a job deferral (no attempt consumed)", second, second)
	}
	release()
	release2, deferred2 := h.acquireLongformLane(longformEnvelope(90, 3000))
	if deferred2 != nil || release2 == nil {
		t.Fatalf("acquire after release deferred=%v (slot=%t); want a slot", deferred2, release2 != nil)
	}
	release2()
}

// Ticket 01 (risoluzione-20261216): capacity 2 admits two heavy jobs at once
// and defers the third; this is the configured A/B width for the 16/12 wave.
func TestLongformLaneAllowsTwoJobsAtCapacityTwo(t *testing.T) {
	h := handlerWithLane(2)
	release1, deferred1 := h.acquireLongformLane(longformEnvelope(90, 3000))
	if deferred1 != nil || release1 == nil {
		t.Fatalf("first acquire deferred=%v (slot=%t); want a slot", deferred1, release1 != nil)
	}
	release2, deferred2 := h.acquireLongformLane(longformEnvelope(90, 3000))
	if deferred2 != nil || release2 == nil {
		t.Fatalf("second acquire deferred=%v (slot=%t); want a slot with capacity 2", deferred2, release2 != nil)
	}
	if _, third := h.acquireLongformLane(longformEnvelope(90, 3000)); third == nil {
		t.Fatal("third longform must be deferred when both slots are held")
	} else if _, ok := job.AsDeferral(third); !ok {
		t.Fatalf("third refusal = %T %v, want a job deferral", third, third)
	}
	release1()
	release3, deferred3 := h.acquireLongformLane(longformEnvelope(90, 3000))
	if deferred3 != nil || release3 == nil {
		t.Fatalf("acquire after release deferred=%v (slot=%t); want a slot", deferred3, release3 != nil)
	}
	release2()
	release3()
}

func TestLongformLaneIgnoresShortJobs(t *testing.T) {
	h := handlerWithLane(1)
	release, deferred := h.acquireLongformLane(longformEnvelope(10, 400))
	if deferred != nil || release != nil {
		t.Fatalf("short job deferred=%v (slot=%t); want no lane involvement", deferred, release != nil)
	}
	// The slot is still free for a real longform.
	releaseLong, deferredLong := h.acquireLongformLane(longformEnvelope(90, 3000))
	if deferredLong != nil || releaseLong == nil {
		t.Fatalf("longform after a short job deferred=%v (slot=%t); want a slot", deferredLong, releaseLong != nil)
	}
	releaseLong()
}

func TestLongformLaneDisabledWhenZero(t *testing.T) {
	h := handlerWithLane(0)
	release, deferred := h.acquireLongformLane(longformEnvelope(90, 3000))
	if deferred != nil || release != nil {
		t.Fatalf("disabled lane deferred=%v (slot=%t); want no lane involvement", deferred, release != nil)
	}
}

func TestLongformRequestThreshold(t *testing.T) {
	for _, tc := range []struct {
		name   string
		scenes int
		words  int
		want   bool
	}{
		{name: "20 scenes", scenes: 20, want: true},
		{name: "19 scenes", scenes: 19, want: false},
		{name: "1500 words", scenes: 5, words: 1500, want: true},
		{name: "1499 words", scenes: 5, words: 1499, want: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := IsLongformEnvelope(longformEnvelope(tc.scenes, tc.words), 20); got != tc.want {
				t.Fatalf("IsLongformEnvelope = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestLongformDeferralDoesNotConsumeAttempt pins the broker contract: a busy
// lane returns a deferral, never a classified failure, so retry_count is not
// incremented and next_retry_at is set by the scheduler (ticket 16, §9.6).
func TestLongformDeferralDoesNotConsumeAttempt(t *testing.T) {
	h := handlerWithLane(1)
	release, _ := h.acquireLongformLane(longformEnvelope(90, 3000))
	defer release()
	_, err := h.acquireLongformLane(longformEnvelope(90, 3000))
	if _, classified := job.ClassifiedFailureFrom(err); classified {
		t.Fatalf("busy lane returned a classified failure (%v); a deferral must not consume an attempt", err)
	}
	deferral, ok := job.AsDeferral(err)
	if !ok || deferral == nil {
		t.Fatalf("err = %v, want a deferral", err)
	}
	if deferral.Reason == "" {
		t.Fatal("a deferral must explain why the job was not started")
	}
}

func TestLongformDeferralDelay(t *testing.T) {
	h := handlerWithLane(1)
	release, _ := h.acquireLongformLane(longformEnvelope(90, 3000))
	defer release()
	_, err := h.acquireLongformLane(longformEnvelope(90, 3000))
	deferral, ok := job.AsDeferral(err)
	if !ok {
		t.Fatalf("err = %v, want a deferral", err)
	}
	if deferral.Delay != 60*time.Second {
		t.Fatalf("delay = %s, want 60s", deferral.Delay)
	}
	if deferral.Delay <= 0 {
		t.Fatal("a busy lane must not request an immediate re-dispatch loop")
	}
}

type stubDiskReservation struct{ released int }

func (r *stubDiskReservation) Release() { r.released++ }

type stubDiskGate struct {
	lease *stubDiskReservation
	err   error
	calls int
	bytes int64
}

func (g *stubDiskGate) Acquire(owner string, estimateBytes int64) (DiskReservation, error) {
	g.calls++
	g.bytes = estimateBytes
	if g.err != nil {
		return nil, g.err
	}
	return g.lease, nil
}

type stubDiskError struct{ retry time.Duration }

func (e *stubDiskError) Error() string             { return "disk full" }
func (e *stubDiskError) RetryDelay() time.Duration { return e.retry }

func TestLongformDiskAdmissionDeniedDefersAndFreeLaneSlot(t *testing.T) {
	h := handlerWithLane(1)
	gate := &stubDiskGate{err: &stubDiskError{retry: 45 * time.Second}}
	h.SetDiskAdmissionGate(gate, 1024)
	release, deferred := h.acquireLongformLane(longformEnvelope(90, 3000))
	if deferred == nil || release != nil {
		t.Fatalf("release set=%t deferred=%v, want typed deferral when disk denied", release != nil, deferred)
	}
	if gate.calls != 1 || gate.bytes != 1024 {
		t.Fatalf("gate calls=%d bytes=%d, want 1/1024", gate.calls, gate.bytes)
	}
	def, ok := job.AsDeferral(deferred)
	if !ok || def == nil || def.Delay != 45*time.Second {
		t.Fatalf("deferral = %#v, want retry delay 45s from disk gate", def)
	}
	// The lane slot must have been released when the disk gate refused.
	gate.err = nil
	gate.lease = &stubDiskReservation{}
	release2, deferred2 := h.acquireLongformLane(longformEnvelope(90, 3000))
	if deferred2 != nil || release2 == nil {
		t.Fatalf("second acquire deferred=%v release set=%t, want admitted after disk recovery", deferred2, release2 != nil)
	}
	release2()
	if gate.lease.released != 1 {
		t.Fatalf("disk lease releases = %d, want 1", gate.lease.released)
	}
}

// Ticket #133: one released slot must produce ONE wake-up, not a wake-up per
// deferred job (the 17,488-deferral storm). Releasing a slot that was never
// acquired is a no-op, so duplicate releases cannot wake a second row.
func TestLongformLaneReleaseWakesOneJobWithoutHerd(t *testing.T) {
	lane := NewLongformLane(1)
	var wakes atomic.Int32
	lane.SetOnRelease(func() { wakes.Add(1) })

	if !lane.TryAcquire() {
		t.Fatal("first acquire must get the only slot")
	}
	if lane.TryAcquire() {
		t.Fatal("second acquire must be deferred while the slot is held")
	}
	lane.Release()
	deadline := time.Now().Add(time.Second)
	for wakes.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if wakes.Load() != 1 {
		t.Fatalf("wake-ups = %d, want exactly 1 per release", wakes.Load())
	}
	lane.Release()
	time.Sleep(10 * time.Millisecond)
	if wakes.Load() != 1 {
		t.Fatalf("duplicate release caused %d wake-ups, want 1", wakes.Load())
	}
}

func TestLongformLaneOnReleaseIsNilSafeAndReplaceable(t *testing.T) {
	var nilLane *LongformLane
	nilLane.SetOnRelease(func() {})
	nilLane.Release()

	lane := NewLongformLane(2)
	var first, second atomic.Int32
	lane.SetOnRelease(func() { first.Add(1) })
	lane.SetOnRelease(func() { second.Add(1) })
	if !lane.TryAcquire() {
		t.Fatal("acquire failed")
	}
	lane.Release()
	deadline := time.Now().Add(time.Second)
	for second.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if first.Load() != 0 || second.Load() != 1 {
		t.Fatalf("callbacks first=%d second=%d, want only the replacement to fire", first.Load(), second.Load())
	}
}
