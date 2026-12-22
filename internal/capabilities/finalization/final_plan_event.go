package finalization

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
)

// FinalPlanSegment is one ordered, certified unit of the delivery timeline.
// It deliberately carries no log-derived inventory index: the index is the
// editor's order, frozen in the compiled plan (VS-18).
type FinalPlanSegment struct {
	Index      int    `json:"index"`
	AssetID    string `json:"asset_id"`
	SHA256     string `json:"sha256"`
	InUS       int64  `json:"in_us"`
	OutUS      int64  `json:"out_us"`
	StartFrame int64  `json:"start_frame"`
	EndFrame   int64  `json:"end_frame"`
	Role       string `json:"role,omitempty"`
}

// FinalPlanEvent is the structured FINAL_PLAN_READY payload. It replaces the
// watcher's journalctl scraping and is bound to a run/revision/plan hash.
type FinalPlanEvent struct {
	Event              string             `json:"event"`
	RunID              string             `json:"run_id"`
	JobID              string             `json:"job_id"`
	Revision           int                `json:"revision"`
	PlanSHA256         string             `json:"plan_sha256"`
	TimelineDurationUS int64              `json:"timeline_duration_us"`
	AudioAssetID       string             `json:"audio_asset_id"`
	AudioSHA256        string             `json:"audio_sha256"`
	DriveFolderID      string             `json:"drive_folder_id"`
	Segments           []FinalPlanSegment `json:"segments"`
}

// NewFinalPlanEvent validates and freezes a plan. Order is taken from the
// caller's slice (the compiled plan), never from completion order.
func NewFinalPlanEvent(runID, jobID string, revision int, durationUS int64, segments []FinalPlanSegment) (FinalPlanEvent, error) {
	if strings.TrimSpace(runID) == "" || strings.TrimSpace(jobID) == "" {
		return FinalPlanEvent{}, errors.New("FINAL_PLAN_READY requires run_id and job_id")
	}
	if len(segments) == 0 {
		return FinalPlanEvent{}, errors.New("FINAL_PLAN_READY requires at least one segment")
	}
	ordered := append([]FinalPlanSegment(nil), segments...)
	for i, s := range ordered {
		if s.Index != i {
			return FinalPlanEvent{}, fmt.Errorf("segment index %d at position %d: the compiled plan must be contiguous", s.Index, i)
		}
		if strings.TrimSpace(s.AssetID) == "" || strings.TrimSpace(s.SHA256) == "" {
			return FinalPlanEvent{}, fmt.Errorf("segment %d has no certified asset id/sha256", i)
		}
		if s.OutUS < s.InUS || s.EndFrame < s.StartFrame {
			return FinalPlanEvent{}, fmt.Errorf("segment %d has an inverted window", i)
		}
	}
	raw := struct {
		RunID    string             `json:"run_id"`
		JobID    string             `json:"job_id"`
		Revision int                `json:"revision"`
		Duration int64              `json:"timeline_duration_us"`
		Segments []FinalPlanSegment `json:"segments"`
	}{runID, jobID, revision, durationUS, ordered}
	buf, err := json.Marshal(raw)
	if err != nil {
		return FinalPlanEvent{}, fmt.Errorf("marshal final plan: %w", err)
	}
	return FinalPlanEvent{
		Event: "FINAL_PLAN_READY", RunID: runID, JobID: jobID, Revision: revision,
		PlanSHA256: digest.SHA256String(string(buf)), TimelineDurationUS: durationUS,
		Segments: ordered,
	}, nil
}

// BelongsTo is the run-binding guard: with several longform jobs in flight
// (VS-23) a consumer must never mix inventories.
func (e FinalPlanEvent) BelongsTo(runID string) bool {
	return e.Event == "FINAL_PLAN_READY" && e.RunID != "" && e.RunID == runID
}

// AssetSHAs returns the distinct certified SHAs in editorial order.
func (e FinalPlanEvent) AssetSHAs() []string {
	seen := make(map[string]struct{}, len(e.Segments))
	out := make([]string, 0, len(e.Segments))
	for _, s := range e.Segments {
		if _, dup := seen[s.SHA256]; dup {
			continue
		}
		seen[s.SHA256] = struct{}{}
		out = append(out, s.SHA256)
	}
	return out
}
