package renderunits

import (
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	mediadomain "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	"github.com/stretchr/testify/require"
)

func TestLocalizedRenderErrorCapacityIncludesFinalJobPostSegments(t *testing.T) {
	req := contract.GenerateRequest{
		FinalJob:       true,
		SourceLanguage: "en",
		Languages:      []contract.Language{"en", "it"},
		Render: scriptpkg.VideoRenderSpec{
			Enabled:   true,
			Subtitles: &scriptpkg.VideoSubtitlesSpec{Enabled: true},
		},
		MediaPlan: mediadomain.MediaPlanSpec{
			PostSegments: []mediadomain.PostSegmentVisualPlan{
				{
					SegmentID: "seg-1",
					VisualSlotPlan: mediadomain.VisualSlotPlan{
						Clips: []mediadomain.VisualClip{
							{AssetID: "clip-1"},
							{AssetID: "clip-2"},
						},
					},
				},
				{
					SegmentID: "seg-2",
					VisualSlotPlan: mediadomain.VisualSlotPlan{
						Clips: []mediadomain.VisualClip{
							{AssetID: "clip-3"},
						},
					},
				},
			},
		},
	}

	got := LocalizedRenderErrorCapacity(req, nil)
	require.Equal(t, 6, got, "3 post-segment clips across 2 languages must have 6 error slots before projectVoiceoverMetrics appends those scenes")

	// SourceLanguage missing from Languages must still be counted.
	req.Languages = []contract.Language{"it"}
	require.Equal(t, 6, LocalizedRenderErrorCapacity(req, nil))

	// Non-final jobs do not append post-segment scenes.
	req.FinalJob = false
	require.Equal(t, 1, LocalizedRenderErrorCapacity(req, nil))
}
