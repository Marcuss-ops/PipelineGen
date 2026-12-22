package phasescheduler

import (
	"errors"
	"testing"
)

func advanceToRender(t *testing.T, s *Scheduler, run string, preflightOK bool) {
	t.Helper()
	s.Register(run, Preflight, preflightOK)
	for _, phase := range []Phase{Text, TTS, Render} {
		if err := s.Advance(run, phase); err != nil {
			t.Fatalf("%s -> %s: %v", run, phase, err)
		}
	}
}

func TestSchedulerAllowsOverlapWithOneGpuLane(t *testing.T) {
	s := New(DefaultLimits())
	advanceToRender(t, s, "run-01", true)
	// Job 01 releases the single GPU lane and moves into finalization.
	if err := s.Advance("run-01", Finalize); err != nil {
		t.Fatal(err)
	}
	advanceToRender(t, s, "run-02", true)
	render, finalize := s.Overlap()
	if len(render) != 1 || len(finalize) != 1 {
		t.Fatalf("expected one rendering and one finalizing job: %v / %v", render, finalize)
	}
}

func TestSchedulerRefusesSecondRenderOnSameLane(t *testing.T) {
	s := New(DefaultLimits())
	advanceToRender(t, s, "run-01", true)
	s.Register("run-02", Preflight, true)
	for _, p := range []Phase{Text, TTS} {
		if err := s.Advance("run-02", p); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Advance("run-02", Render); !errors.Is(err, ErrCapacity) {
		t.Fatalf("single lane must refuse a second render: %v", err)
	}
}

func TestSchedulerGatesPreflightAndBackpressure(t *testing.T) {
	s := New(DefaultLimits())
	s.Register("run-false", TTS, false)
	if err := s.Advance("run-false", Render); !errors.Is(err, ErrPreflightRequired) {
		t.Fatalf("a missing preflight gate must block RENDER: %v", err)
	}
	s.Register("run-bad", Preflight, true)
	if err := s.Advance("run-bad", Text); err != nil {
		t.Fatal(err)
	}
	// Cannot reach RENDER from PREFLIGHT directly; go through the phases and
	// assert the preflight guard at the boundary.
	if err := s.Advance("run-bad", Render); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("phase skip: %v", err)
	}
	if err := s.Advance("run-bad", TTS); err != nil {
		t.Fatalf("Text -> TTS is a valid transition: %v", err)
	}
	s2 := New(DefaultLimits())
	s2.Register("f1", Render, true)
	s2.Register("f2", Finalize, false)
	s2.Register("f3", Finalize, false)
	s2.Register("run-new", Preflight, true)
	for _, phase := range []Phase{Text, TTS} {
		if err := s2.Advance("run-new", phase); err != nil {
			t.Fatalf("run-new -> %s: %v", phase, err)
		}
	}
	if err := s2.Advance("run-new", Render); !errors.Is(err, ErrBackpressure) {
		t.Fatalf("two jobs in FINALIZE must block a new render: %v", err)
	}
}

func TestSchedulerRejectsUnknownAndSkippedPhases(t *testing.T) {
	s := New(DefaultLimits())
	if err := s.Advance("missing", Text); err == nil {
		t.Fatal("unknown run must fail")
	}
	s.Register("r", Preflight, true)
	if err := s.Advance("r", Deliver); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("skipped phase: %v", err)
	}
}
