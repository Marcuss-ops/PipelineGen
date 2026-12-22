// Package phasescheduler implements VS-23: longform jobs advance through
// independent phases instead of being serialized end-to-end. It deliberately
// owns no I/O; the runner supplies the phase transitions.
package phasescheduler

import (
	"errors"
	"fmt"
	"sync"
)

type Phase string

const (
	Preflight Phase = "PREFLIGHT"
	Text      Phase = "TEXT"
	TTS       Phase = "TTS"
	Render    Phase = "RENDER"
	Finalize  Phase = "FINALIZE"
	Deliver   Phase = "DELIVER"
	Done      Phase = "DONE"
	Failed    Phase = "FAILED"
)

var ordered = []Phase{Preflight, Text, TTS, Render, Finalize, Deliver, Done}

// Limits are the initial capacities from the audit. They are configuration,
// not constants: changing them must not require recompiling this package.
type Limits struct {
	Preflight int
	Text      int
	TTS       int
	Render    int // GPU lanes admitted for longform work
	Finalize  int
	Deliver   int
}

func DefaultLimits() Limits {
	return Limits{Preflight: 3, Text: 2, TTS: 2, Render: 1, Finalize: 2, Deliver: 2}
}

func (l Limits) cap(p Phase) int {
	switch p {
	case Preflight:
		return l.Preflight
	case Text:
		return l.Text
	case TTS:
		return l.TTS
	case Render:
		return l.Render
	case Finalize:
		return l.Finalize
	case Deliver:
		return l.Deliver
	default:
		return 0
	}
}

type Job struct {
	RunID string
	Phase Phase
	// PreflightOK is the VS-16 gate: RENDER cannot start without it.
	PreflightOK bool
}

// Scheduler tracks phase occupancy. It is safe for concurrent callers.
type Scheduler struct {
	mu     sync.Mutex
	limits Limits
	jobs   map[string]Job
}

func New(l Limits) *Scheduler {
	return &Scheduler{limits: l, jobs: make(map[string]Job)}
}

// Register adds or replaces a job's observable state.
func (s *Scheduler) Register(runID string, phase Phase, preflightOK bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.jobs[runID] = Job{RunID: runID, Phase: phase, PreflightOK: preflightOK}
}

// Advance moves a job to the next phase only if the target has capacity and
// every precondition holds. Refusals are typed so the caller can defer instead
// of silently queueing work on an overloaded resource.
func (s *Scheduler) Advance(runID string, target Phase) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	current, ok := s.jobs[runID]
	if !ok {
		return fmt.Errorf("unknown run %q", runID)
	}
	if !isNext(current.Phase, target) {
		return fmt.Errorf("%w: %s -> %s", ErrInvalidTransition, current.Phase, target)
	}
	if target == Render && !current.PreflightOK {
		return fmt.Errorf("%w: run %q has no valid preflight gate", ErrPreflightRequired, runID)
	}
	// Backpressure: finalization is the slower tail. A new GPU render is not
	// started while more jobs than the delivery lane can absorb are waiting.
	if target == Render && s.count(Finalize) >= s.limits.Finalize {
		return fmt.Errorf("%w: %d jobs in FINALIZE", ErrBackpressure, s.count(Finalize))
	}
	if busy := s.count(target); busy >= s.limits.cap(target) {
		return fmt.Errorf("%w: %s %d/%d", ErrCapacity, target, busy, s.limits.cap(target))
	}
	current.Phase = target
	s.jobs[runID] = current
	return nil
}

var (
	ErrInvalidTransition = errors.New("INVALID_PHASE_TRANSITION")
	ErrPreflightRequired = errors.New("PREFLIGHT_REQUIRED")
	ErrBackpressure      = errors.New("SCHEDULER_BACKPRESSURE")
	ErrCapacity          = errors.New("PHASE_CAPACITY")
)

func isNext(from, to Phase) bool {
	for i, p := range ordered {
		if p == from {
			return i+1 < len(ordered) && ordered[i+1] == to
		}
	}
	return false
}

func (s *Scheduler) count(p Phase) int {
	n := 0
	for _, j := range s.jobs {
		if j.Phase == p {
			n++
		}
	}
	return n
}

// Overlap reports whether at least one job is rendering while another is in
// finalization: the property the current one-job-at-a-time pipeline lacks.
func (s *Scheduler) Overlap() (render, finalize []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for run, j := range s.jobs {
		switch j.Phase {
		case Render:
			render = append(render, run)
		case Finalize:
			finalize = append(finalize, run)
		}
	}
	return render, finalize
}
