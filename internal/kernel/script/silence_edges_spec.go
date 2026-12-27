package script

import "fmt"

// ClipSilenceEdgesSpec is the optional clip-edge silence policy (CF-03).
// report only measures and records; edges additionally authorizes trimming
// source windows. Internal pauses are never compressed by this contract.
type ClipSilenceEdgesSpec struct {
	Mode        string   `json:"mode,omitempty"` // off | report | edges
	ThresholdDB float64  `json:"threshold_db,omitempty"`
	MinMS       int64    `json:"min_ms,omitempty"`
	MarginMS    int64    `json:"margin_ms,omitempty"`
	ClipIDs     []string `json:"clip_ids,omitempty"`
}

// ValidateClipSilenceEdges validates the optional policy fail-closed.
func ValidateClipSilenceEdges(spec *ClipSilenceEdgesSpec) error {
	if spec == nil {
		return nil
	}
	switch spec.Mode {
	case "", "off", "report", "edges":
	default:
		return fmt.Errorf("clip_silence_edges.mode must be off, report or edges")
	}
	if spec.ThresholdDB != 0 && (spec.ThresholdDB < -80 || spec.ThresholdDB > -10) {
		return fmt.Errorf("clip_silence_edges.threshold_db must be within [-80,-10]")
	}
	if spec.MinMS < 0 || spec.MinMS > 5000 {
		return fmt.Errorf("clip_silence_edges.min_ms must be within [0,5000]")
	}
	if spec.MarginMS < 0 || spec.MarginMS > 1000 {
		return fmt.Errorf("clip_silence_edges.margin_ms must be within [0,1000]")
	}
	return nil
}

func (s *ClipSilenceEdgesSpec) EffectiveThresholdDB() float64 {
	if s != nil && s.ThresholdDB != 0 {
		return s.ThresholdDB
	}
	return -45
}

func (s *ClipSilenceEdgesSpec) EffectiveMinMS() int64 {
	if s != nil && s.MinMS > 0 {
		return s.MinMS
	}
	return 350
}

func (s *ClipSilenceEdgesSpec) EffectiveMarginMS() int64 {
	if s == nil {
		return 100
	}
	return s.MarginMS
}
