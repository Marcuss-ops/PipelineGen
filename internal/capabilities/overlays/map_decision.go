// Package overlays — map_decision.go owns the Map Decision Report: the ONE
// per-map record of why a map came out the way it did. Places recognized,
// places actually geocoded, exclusions with reasons, the selected composition,
// the seed, the backend, any declared fallback and the phase timings all live
// here, so a missing or unexpected map is explainable without chasing logs
// across three repositories.
package overlays

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// MapDecisionReportSchema identifies the report document version.
const MapDecisionReportSchema = "pipelinegen.map-decision.v1"

// MapDecisionPlace is one grounded place as the report sees it. State is the
// lifecycle: eligible (passed admission) -> scheduled (has spoken timing
// inside the map window) -> rendered (renderer confirmed frames). Presented is
// retained for compatibility and is true only when State==rendered; never set
// it before the renderer confirms, so diagnostics cannot claim a pin was
// shown that still had to pass the renderer.
type MapDecisionPlace struct {
	EntityID   string  `json:"entity_id"`
	Label      string  `json:"label"`
	Scope      string  `json:"scope,omitempty"`
	Latitude   float64 `json:"latitude"`
	Longitude  float64 `json:"longitude"`
	Geocoded   bool    `json:"geocoded"`
	StartUS    int64   `json:"start_us,omitempty"`
	DurationUS int64   `json:"duration_us,omitempty"`
	State      string  `json:"state,omitempty"`
	Presented  bool    `json:"presented"`
}

// MapDecisionExclusion records one recognized place (or candidate) that did
// NOT become a pin, with the machine-readable reason and human detail.
type MapDecisionExclusion struct {
	Reason string `json:"reason"`
	Detail string `json:"detail,omitempty"`
}

// MapExclusionOutsideWindow is the machine-readable reason for a grounded
// place the planner recognized in the scene but left out of the map because
// its spoken interval falls before the map window opens (or after it closes).
// The map still renders; the report explains the missing place instead of
// leaving an unexplained gap between `detected_entities` and `places`.
const MapExclusionOutsideWindow = "outside_map_window"

// MapPlaceExclusionsParam carries the out-of-window places from the plan
// compiler to the render boundary. The decision report is written from the
// sealed plan alone, so the places that never became pins have to travel with
// the item they were excluded from.
const MapPlaceExclusionsParam = "map_place_exclusions"

// MapPlaceExclusion is one grounded place excluded from a map window. Times
// are absolute positions on the final timeline, so the detail can name both
// the place and when it was spoken without re-deriving anything.
type MapPlaceExclusion struct {
	EntityID string `json:"entity_id"`
	Label    string `json:"label"`
	StartUS  int64  `json:"start_us"`
	EndUS    int64  `json:"end_us"`
}

// MapPlaceExclusionWindow is the annotation's document: the place list plus
// the ABSOLUTE window it was measured against. The renderer receives the item
// rebased to zero (a per-item video), so the window has to travel with the
// places or the report would compare absolute spoken times against a relative
// window and claim the wrong thing.
type MapPlaceExclusionWindow struct {
	StartUS int64               `json:"start_us"`
	EndUS   int64               `json:"end_us"`
	Places  []MapPlaceExclusion `json:"places"`
}

// ParseMapPlaceExclusions decodes the annotation from an item's params. The
// param survives a JSON round-trip (plan freeze, wire, checkpoint), so it is
// decoded conservatively: a malformed entry is skipped rather than failing a
// render whose map is otherwise valid.
func ParseMapPlaceExclusions(params map[string]any) (MapPlaceExclusionWindow, bool) {
	if params == nil {
		return MapPlaceExclusionWindow{}, false
	}
	raw, ok := params[MapPlaceExclusionsParam]
	if !ok || raw == nil {
		return MapPlaceExclusionWindow{}, false
	}
	encoded, err := json.Marshal(raw)
	if err != nil {
		return MapPlaceExclusionWindow{}, false
	}
	var window MapPlaceExclusionWindow
	if err := json.Unmarshal(encoded, &window); err != nil {
		return MapPlaceExclusionWindow{}, false
	}
	kept := window.Places[:0]
	for _, exclusion := range window.Places {
		if strings.TrimSpace(exclusion.EntityID) == "" && strings.TrimSpace(exclusion.Label) == "" {
			continue
		}
		kept = append(kept, exclusion)
	}
	window.Places = kept
	if len(window.Places) == 0 {
		return MapPlaceExclusionWindow{}, false
	}
	return window, true
}

// MapDecisionReport is the complete decision trail of ONE map item.
type MapDecisionReport struct {
	Schema            string                 `json:"schema"`
	PlanID            string                 `json:"plan_id,omitempty"`
	ItemID            string                 `json:"item_id,omitempty"`
	Seed              string                 `json:"seed,omitempty"`
	Backend           string                 `json:"backend,omitempty"`
	BackendReason     string                 `json:"backend_reason,omitempty"`
	Requested         string                 `json:"requested,omitempty"`
	Composition       string                 `json:"composition,omitempty"`
	CompositionFamily string                 `json:"composition_family,omitempty"`
	Fallback          string                 `json:"fallback,omitempty"`
	CameraAnimation   string                 `json:"camera_animation,omitempty"`
	LabelAnimation    string                 `json:"label_animation,omitempty"`
	Basemap           string                 `json:"basemap,omitempty"`
	MapGroup          map[string]any         `json:"map_group,omitempty"`
	Strategy          string                 `json:"strategy,omitempty"`
	Places            []MapDecisionPlace     `json:"places,omitempty"`
	Exclusions        []MapDecisionExclusion `json:"exclusions,omitempty"`
	PhaseSeconds      map[string]float64     `json:"phase_seconds,omitempty"`
}

// NewMapDecisionReport starts the report for one map item.
func NewMapDecisionReport(planID, itemID, seed string) *MapDecisionReport {
	return &MapDecisionReport{
		Schema: MapDecisionReportSchema,
		PlanID: planID,
		ItemID: itemID,
		Seed:   seed,
	}
}

// AddExclusion records why a recognized place did not become a pin.
func (r *MapDecisionReport) AddExclusion(reason, detail string) {
	if r == nil {
		return
	}
	r.Exclusions = append(r.Exclusions, MapDecisionExclusion{Reason: reason, Detail: detail})
}

// RecordPhase stores one measured phase duration in seconds.
func (r *MapDecisionReport) RecordPhase(name string, seconds float64) {
	if r == nil {
		return
	}
	if r.PhaseSeconds == nil {
		r.PhaseSeconds = map[string]float64{}
	}
	r.PhaseSeconds[name] = seconds
}

// JSON encodes the report in its canonical, sorted-key form.
func (r *MapDecisionReport) JSON() ([]byte, error) {
	if r == nil {
		return nil, fmt.Errorf("map decision report is nil")
	}
	if strings.TrimSpace(r.Schema) == "" {
		r.Schema = MapDecisionReportSchema
	}
	return json.Marshal(r)
}

// WriteMapDecisionReportForPlan persists a report in a per-plan directory:
// <dir>/<plan_id>/<item>.map-decision.json. The durable operator directory
// outlives the run, and every run reuses item ids (`static__milano__map__01`),
// so the plan id is what keeps two jobs from overwriting each other's trail.
// A report without a plan id falls back to the flat layout.
func WriteMapDecisionReportForPlan(dir string, r *MapDecisionReport) (string, error) {
	if r == nil {
		return "", fmt.Errorf("map decision report is nil")
	}
	planID := strings.TrimSpace(r.PlanID)
	if planID == "" {
		return WriteMapDecisionReport(dir, r)
	}
	return WriteMapDecisionReport(filepath.Join(dir, planID), r)
}

// WriteMapDecisionReport persists the report as <dir>/<item>.map-decision.json.
// The caller owns the directory lifecycle; the write is atomic.
func WriteMapDecisionReport(dir string, r *MapDecisionReport) (string, error) {
	if r == nil {
		return "", fmt.Errorf("map decision report is nil")
	}
	name := strings.TrimSpace(r.ItemID)
	if name == "" {
		name = "map"
	}
	encoded, err := r.JSON()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("create map decision report directory: %w", err)
	}
	path := filepath.Join(dir, name+".map-decision.json")
	tmp, err := os.CreateTemp(dir, ".map-decision-*.tmp")
	if err != nil {
		return "", fmt.Errorf("create map decision report temp file: %w", err)
	}
	tmpPath := tmp.Name()
	defer func() { _ = os.Remove(tmpPath) }()
	if _, err := tmp.Write(append(encoded, '\n')); err != nil {
		_ = tmp.Close()
		return "", fmt.Errorf("write map decision report: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return "", fmt.Errorf("close map decision report: %w", err)
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return "", fmt.Errorf("promote map decision report: %w", err)
	}
	return path, nil
}
