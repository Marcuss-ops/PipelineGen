package gencore

// segment_validation_softfloor.go — the per-run cap on soft-floor acceptances.
//
// The rule itself (is this deficit small?) lives in softFloorAcceptable. How
// many scenes in ONE run may use it is a run-level fact, and it used to be
// missing: a plan whose slack was evaluated per segment could either reject a
// single 1-word raccordo or (without the aggregate branch) accept ninety
// scenes at 90% of their minimum. The ledger is per run, not per Engine: the
// same Engine serves every job in the process.

import "sync"

// softFloorLedger bounds how many scenes in one generation run may be accepted
// below their effective minimum.
type softFloorLedger struct {
	mu       sync.Mutex
	used     int
	max      int
	accepted map[int]struct{}
}

// softFloorCapForRun scales the configured soft-floor budget with the number of
// scenes in the run. A flat cap of 2 is meaningless for a 15-scene job: two
// earlier scenes short by a couple of words consume the ledger and the third
// small deficit kills a whole run (2026-12-23, words=134 vs minimum=141).
// The configured value stays the floor; zero keeps the soft floor disabled.
func softFloorCapForRun(configured, scenes int) int {
	if configured <= 0 {
		return 0
	}
	scaled := configured + scenes/4
	if scaled < configured {
		return configured
	}
	return scaled
}

func newSoftFloorLedger(max int) *softFloorLedger {
	if max < 0 {
		max = 0
	}
	return &softFloorLedger{max: max, accepted: make(map[int]struct{})}
}

// tryConsume reserves one soft-floor slot for a segment index. A nil ledger or
// a zero cap refuses, which is exactly the "soft floor disabled" behaviour.
// The index is recorded so the aggregate re-validation can honour the same
// decision instead of failing the text it just accepted.
func (l *softFloorLedger) tryConsume(index int) bool {
	if l == nil {
		return false
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.used >= l.max {
		return false
	}
	l.used++
	l.accepted[index] = struct{}{}
	return true
}

// tolerated returns the accepted segment indexes as a read-only set for the
// aggregate gate.
func (l *softFloorLedger) tolerated() map[int]struct{} {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.accepted) == 0 {
		return nil
	}
	out := make(map[int]struct{}, len(l.accepted))
	for index := range l.accepted {
		out[index] = struct{}{}
	}
	return out
}

func (l *softFloorLedger) Used() int {
	if l == nil {
		return 0
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.used
}

func (l *softFloorLedger) Max() int {
	if l == nil {
		return 0
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.max
}
