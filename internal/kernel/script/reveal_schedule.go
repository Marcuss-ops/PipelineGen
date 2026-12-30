package script

// reveal_schedule.go is the read-only contract between the renderer's glyph
// reveal and PipelineGen's audio projection. RenderingGen owns the actual
// progression; this type only carries its measured frames so a typing cue can
// be placed on the frame a cluster becomes visible. No second reveal algorithm
// is allowed on the producer side (R61-08/R61-09).

// OverlayRevealCluster is one visible grapheme/word cluster of a typewriter
// motion. Frame is absolute on the sealed plan's canonical frame clock.
type OverlayRevealCluster struct {
	VisualID     string `json:"visual_id"`
	ClusterIndex int    `json:"cluster_index,omitempty"`
	Frame        int64  `json:"frame"`
}

// OverlayRevealSchedule is the complete reveal timeline of one visual leaf.
type OverlayRevealSchedule struct {
	VisualID        string                 `json:"visual_id"`
	MotionID        string                 `json:"motion_id,omitempty"`
	FPSNum          int                    `json:"fps_num,omitempty"`
	FPSDen          int                    `json:"fps_den,omitempty"`
	Clusters        []OverlayRevealCluster `json:"clusters,omitempty"`
	PlanFingerprint string                 `json:"plan_fingerprint,omitempty"`
}
