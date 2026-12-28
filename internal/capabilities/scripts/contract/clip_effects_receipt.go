package contract

// ClipEffectState is the lifecycle of one effect on one cut. Disabled and
// excluded cuts are recorded explicitly so a run can prove that silence was
// requested, not accidentally produced.
type ClipEffectState string

const (
	ClipEffectDisabled   ClipEffectState = "disabled"
	ClipEffectExcluded   ClipEffectState = "excluded_by_probability"
	ClipEffectPlanned    ClipEffectState = "planned"
	ClipEffectRendered   ClipEffectState = "rendered"
	ClipEffectVerified   ClipEffectState = "verified"
	ClipEffectImpossible ClipEffectState = "impossible"
)

// ClipCutReceipt records the decision and the measured outcome for one real
// visual cut.
type ClipCutReceipt struct {
	SceneID              string          `json:"scene_id"`
	ClipAssetID          string          `json:"clip_asset_id"`
	PlacementIndex       int             `json:"placement_index"`
	OccurrenceKey        string          `json:"occurrence_key,omitempty"`
	StartUS              int64           `json:"start_us"`
	EndUS                int64           `json:"end_us"`
	SFXState             ClipEffectState `json:"sfx_state,omitempty"`
	SFXAssetID           string          `json:"sfx_asset_id,omitempty"`
	SFXAtUS              int64           `json:"sfx_at_us,omitempty"`
	SFXDurationUS        int64           `json:"sfx_duration_us,omitempty"`
	SFXSourceInUS        int64           `json:"sfx_source_in_us,omitempty"`
	SFXSourceDurationUS  int64           `json:"sfx_source_duration_us,omitempty"`
	SFXGainDB            float64         `json:"sfx_gain_db,omitempty"`
	SFXFadeOutUS         int64           `json:"sfx_fade_out_us,omitempty"`
	SFXBaselineStartUS   int64           `json:"sfx_baseline_start_us,omitempty"`
	SFXBaselineEndUS     int64           `json:"sfx_baseline_end_us,omitempty"`
	SFXRMSDeltaDB        float64         `json:"sfx_rms_delta_db,omitempty"`
	SFXBaselineCompared  bool            `json:"sfx_baseline_compared,omitempty"`
	SFXWindowRMSDB       float64         `json:"sfx_window_rms_db,omitempty"`
	SFXBaselineRMSDB     float64         `json:"sfx_baseline_rms_db,omitempty"`
	SFXAudible           bool            `json:"sfx_audible,omitempty"`
	TransitionState      ClipEffectState `json:"transition_state,omitempty"`
	MotionID             string          `json:"motion_id,omitempty"`
	TransitionDurationUS int64           `json:"transition_duration_us,omitempty"`
	TransitionLumaDelta  float64         `json:"transition_luma_delta,omitempty"`
	TransitionVisible    bool            `json:"transition_visible,omitempty"`
	Reason               string          `json:"reason,omitempty"`
}

// ClipEffectsReceipt is the durable per-run certificate. The counts make a
// mandatory selection without an event visible as a delivery error.
type ClipEffectsReceipt struct {
	Seed                      string           `json:"seed,omitempty"`
	EligibleClips             int              `json:"eligible_clips"`
	SFXRequested              int              `json:"sfx_requested"`
	SFXMaterialized           int              `json:"sfx_materialized"`
	SFXVerified               int              `json:"sfx_verified"`
	SFXFadesVerified          int              `json:"sfx_fades_verified"`
	SFXAudibleVerified        int              `json:"sfx_audible_verified"`
	TransitionsRequested      int              `json:"transitions_requested"`
	TransitionsRendered       int              `json:"transitions_rendered"`
	TransitionsVerified       int              `json:"transitions_verified"`
	TransitionsVisualVerified int              `json:"transitions_visual_verified"`
	AVDriftUS                 int64            `json:"av_drift_us,omitempty"`
	Cuts                      []ClipCutReceipt `json:"cuts,omitempty"`
}
