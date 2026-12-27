package finaljob

// GOPGridUS is the packet-copy keyframe grid shared by the compiled-plan
// builder and the hand-off dry-run. It used to be duplicated as two local
// constants, which allowed the compiler to snap to one value while the
// validator certified another.
const GOPGridUS int64 = 2_000_000

// GOPWindowDecision separates what the editor asked for from what the
// packet-copy lane can decode from. SourceInUS stays the editorial truth;
// DecodeInUS is the enclosing GOP boundary used only to obtain the preroll.
type GOPWindowDecision struct {
	EditorialInUS int64 `json:"editorial_source_in_us"`
	DecodeInUS    int64 `json:"decode_source_in_us"`
	PrerollUS     int64 `json:"decode_preroll_us,omitempty"`
	Exact         bool  `json:"exact"`
}

// ResolveGOPWindow computes the decode window for one certified base clip.
// allowSnapping preserves the legacy tolerant behavior; a strict consumer
// must leave it false and refuse (not silently retreat) when the requested
// cut is not on the keyframe grid.
func ResolveGOPWindow(requestedInUS, clipSourceInUS int64, sourceLocked bool, allowSnapping bool) GOPWindowDecision {
	decision := GOPWindowDecision{EditorialInUS: requestedInUS, DecodeInUS: requestedInUS, Exact: true}
	if sourceLocked || clipSourceInUS%GOPGridUS != 0 || requestedInUS%GOPGridUS == 0 || requestedInUS < clipSourceInUS {
		return decision
	}
	aligned := (requestedInUS / GOPGridUS) * GOPGridUS
	if aligned < clipSourceInUS {
		return decision
	}
	decision.Exact = false
	if !allowSnapping {
		return decision
	}
	decision.DecodeInUS = aligned
	decision.PrerollUS = requestedInUS - aligned
	return decision
}
