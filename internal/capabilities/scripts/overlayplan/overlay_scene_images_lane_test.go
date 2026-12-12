package overlayplan

import (
	"testing"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func TestSceneImageCandidateAllowedSeparatesPortraitFromContext(t *testing.T) {
	cases := []struct {
		name      string
		candidate scriptpkg.SegmentAssetCandidate
		want      bool
	}{
		{name: "portrait purpose", candidate: scriptpkg.SegmentAssetCandidate{Purpose: scriptpkg.ImagePurposePortrait}, want: false},
		{name: "contextual purpose", candidate: scriptpkg.SegmentAssetCandidate{Purpose: scriptpkg.ImagePurposeContextual}, want: true},
		{name: "manual pin", candidate: scriptpkg.SegmentAssetCandidate{Purpose: scriptpkg.ImagePurposeManual}, want: true},
		{name: "legacy linked person id", candidate: scriptpkg.SegmentAssetCandidate{EntityID: "person:belen-rodriguez"}, want: false},
		{name: "legacy scene entity", candidate: scriptpkg.SegmentAssetCandidate{EntityID: "entity:a-mountain"}, want: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := sceneImageCandidateAllowed(tc.candidate); got != tc.want {
				t.Fatalf("sceneImageCandidateAllowed() = %v, want %v", got, tc.want)
			}
		})
	}
}
