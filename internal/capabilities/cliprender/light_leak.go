package cliprender

// light_leak.go owns the optional light-leak transition of a clip.render
// request. A light leak is an asset-less overlay: the renderer draws the glow
// itself from the registered light_leak_v1 motion, so the payload selects only
// WHICH animation and HOW LONG, and the plan anchors it to the first frame.
//
// The start anchoring is the contract, not a convention: a leak that starts at
// the end of the clip (or later) closes the clip on the leak instead of
// opening it, and the shared media contract caps it at one second. Both rules
// are enforced here at the request boundary and again on the sealed plan, so a
// caller cannot request an "end" leak that actually starts mid-clip.

import (
	"fmt"
	"sort"
	"strings"
)

const (
	// MaxLightLeakDurationMS is the shared ceiling: a light leak may never run
	// longer than one second at the clip start.
	MaxLightLeakDurationMS int64 = 1000
	// MinLightLeakDurationMS keeps the effect above a single-frame flicker.
	MinLightLeakDurationMS int64 = 200
	// DefaultLightLeakDurationMS is the resolved duration when the payload
	// omits duration_ms: a 0.9s tail, comfortably inside the cap.
	DefaultLightLeakDurationMS int64 = 900
)

// clipLightLeakMotions is the closed set of registered light_leak_v1 motions a
// clip may name. It mirrors the animation registry family (12 entries); a test
// keeps the two lists in sync so a new authored leak is one entry here, not a
// silent "unsupported motion" at render time.
var clipLightLeakMotions = map[string]struct{}{
	"lightleak_anamorphic_pass":  {},
	"lightleak_bokeh_pass":       {},
	"lightleak_corner_bloom":     {},
	"lightleak_diagonal_sweep":   {},
	"lightleak_dual_edge":        {},
	"lightleak_edge_warm":        {},
	"lightleak_film_burn":        {},
	"lightleak_focus_glow":       {},
	"lightleak_horizontal_sweep": {},
	"lightleak_prismatic":        {},
	"lightleak_pulse":            {},
	"lightleak_soft_flare":       {},
}

// LightLeakMotions returns the supported motion ids in stable order (for
// diagnostics and docs).
func LightLeakMotions() []string {
	out := make([]string, 0, len(clipLightLeakMotions))
	for id := range clipLightLeakMotions {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

// LightLeakSpec selects the clip-opening light leak. The leak always STARTS on
// the clip's first frame: StartMS is 0 and EndMS is duration_ms, never sent by
// the caller.
type LightLeakSpec struct {
	// MotionID is one of the registered light_leak_v1 motions.
	MotionID string `json:"motion_id"`
	// DurationMS is the leak length in milliseconds. Zero means the default
	// (900ms); the accepted range is [200,1000].
	DurationMS int64 `json:"duration_ms,omitempty"`
}

// Normalize applies the default duration exactly once.
func (s *LightLeakSpec) Normalize() {
	if s != nil && s.DurationMS == 0 {
		s.DurationMS = DefaultLightLeakDurationMS
	}
}

// ValidateLightLeakSpec is the single validator shared by the request and the
// sealed plan. clipDurationMS is 0 when the duration is not known yet (the
// request boundary); the plan boundary passes the resolved duration and the
// window is then range-checked against it.
func ValidateLightLeakSpec(spec *LightLeakSpec, clipDurationMS int64) error {
	if spec == nil {
		return nil
	}
	motion := strings.TrimSpace(spec.MotionID)
	if _, ok := clipLightLeakMotions[motion]; !ok {
		return fmt.Errorf("light_leak.motion_id must be one of %s (got %q)", strings.Join(LightLeakMotions(), ", "), spec.MotionID)
	}
	if spec.DurationMS < MinLightLeakDurationMS || spec.DurationMS > MaxLightLeakDurationMS {
		return fmt.Errorf("light_leak.duration_ms must be within [%d,%d] (got %d)", MinLightLeakDurationMS, MaxLightLeakDurationMS, spec.DurationMS)
	}
	if clipDurationMS > 0 && spec.DurationMS > clipDurationMS {
		return fmt.Errorf("light_leak.duration_ms %d exceeds the clip duration %d", spec.DurationMS, clipDurationMS)
	}
	return nil
}

// PlanLightLeak is the resolved clip-opening transition: the motion and its
// window on the clip timeline. StartMS is always 0, so the leak opens the clip
// on its first frame.
type PlanLightLeak struct {
	MotionID string `json:"motion_id"`
	StartMS  int64  `json:"start_ms"`
	EndMS    int64  `json:"end_ms"`
}

// ValidatePlanLightLeak enforces the sealed window: it starts exactly on the
// clip's first frame and never runs longer than the shared cap.
func ValidatePlanLightLeak(leak *PlanLightLeak, clipDurationMS int64) error {
	if leak == nil {
		return nil
	}
	if _, ok := clipLightLeakMotions[strings.TrimSpace(leak.MotionID)]; !ok {
		return fmt.Errorf("%w: light leak motion %q is not supported", ErrInvalidClipPlan, leak.MotionID)
	}
	if clipDurationMS <= 0 {
		return fmt.Errorf("%w: light leak requires a positive clip duration", ErrInvalidClipPlan)
	}
	if leak.StartMS != 0 {
		return fmt.Errorf("%w: light leak must start on the clip's first frame (0ms), got %dms", ErrInvalidClipPlan, leak.StartMS)
	}
	if leak.EndMS <= leak.StartMS || leak.EndMS > clipDurationMS {
		return fmt.Errorf("%w: light leak window [%d,%d) is invalid for a %dms clip", ErrInvalidClipPlan, leak.StartMS, leak.EndMS, clipDurationMS)
	}
	if leak.EndMS-leak.StartMS > MaxLightLeakDurationMS {
		return fmt.Errorf("%w: light leak is %dms, above the %dms cap", ErrInvalidClipPlan, leak.EndMS-leak.StartMS, MaxLightLeakDurationMS)
	}
	return nil
}
