package script

import (
	"fmt"
	"strings"
)

// ClipSilenceEdgesSpec is the optional clip-edge silence policy (CF-03).
// report only measures and records; edges additionally authorizes trimming
// source windows. Internal pauses are never compressed by this contract.
type ClipSilenceEdgesSpec struct {
	Mode        string   `json:"mode,omitempty"` // off | report | edges
	ThresholdDB float64  `json:"threshold_db,omitempty"`
	MinMS       int64    `json:"min_ms,omitempty"`
	MarginMS    int64    `json:"margin_ms,omitempty"`
	ClipIDs     []string `json:"clip_ids,omitempty"`

	// TrimmedSources maps an original clip asset ID to an already-trimmed
	// asset produced by the caller. The renderer swaps the clip reference and
	// consumes the whole trimmed asset, so no audio/subtitle/SFX retiming is
	// needed. Only valid with mode=edges.
	TrimmedSources map[string]TrimmedSourceAsset `json:"trimmed_sources,omitempty"`
}

// TrimmedSourceAsset is a caller-supplied, pre-trimmed replacement for one
// source clip. DurationUS is required so the scene timeline can be sealed
// before rendering; the matching audio certificate must use the same asset ID.
type TrimmedSourceAsset struct {
	AssetID    string `json:"asset_id"`
	DurationUS int64  `json:"duration_us"`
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
	if len(spec.TrimmedSources) > 50 {
		return fmt.Errorf("clip_silence_edges.trimmed_sources supports at most 50 clips")
	}
	for original, replacement := range spec.TrimmedSources {
		if spec.Mode != "edges" {
			return fmt.Errorf("clip_silence_edges.trimmed_sources requires mode=edges")
		}
		if strings.TrimSpace(original) == "" || strings.TrimSpace(replacement.AssetID) == "" {
			return fmt.Errorf("clip_silence_edges.trimmed_sources requires non-empty asset IDs")
		}
		if original == replacement.AssetID {
			return fmt.Errorf("clip_silence_edges.trimmed_sources[%s] must differ from the original asset", original)
		}
		if replacement.DurationUS <= 0 {
			return fmt.Errorf("clip_silence_edges.trimmed_sources[%s].duration_us must be positive", original)
		}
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
