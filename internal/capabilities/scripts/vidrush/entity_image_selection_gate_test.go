package vidrush

import (
	"testing"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func TestFilterEntityImageSelectionCandidatesFailsClosedForOrg(t *testing.T) {
	segment := scriptpkg.VidRushSegmentResult{
		SegmentID: "org-scene",
		Insights: scriptpkg.SegmentInsights{
			Entities: []scriptpkg.ExtractedEntity{{Value: "FBI", Type: "ORG", Confidence: 0.9}},
		},
	}
	candidate := scriptpkg.SegmentAssetCandidate{
		AssetID:   "fbi",
		Provider:  scriptpkg.VidRushProviderInternetImages,
		Entity:    "FBI",
		SourceURL: "https://images.example/fbi.jpg",
	}
	if got := filterEntityImageSelectionCandidates([]scriptpkg.SegmentAssetCandidate{candidate}, segment, []string{"ORG"}); len(got) != 0 {
		t.Fatalf("unscored ORG candidate was selectable: %+v", got)
	}
	candidate.SemanticStatus = "accepted"
	candidate.SemanticScore = 0.9
	if got := filterEntityImageSelectionCandidates([]scriptpkg.SegmentAssetCandidate{candidate}, segment, []string{"ORG"}); len(got) != 1 {
		t.Fatalf("accepted ORG candidate was dropped: %+v", got)
	}
}

func TestFilterEntityImageSelectionCandidatesTagsPersonPortrait(t *testing.T) {
	segment := scriptpkg.VidRushSegmentResult{
		SegmentID: "person-scene",
		Insights: scriptpkg.SegmentInsights{
			Entities: []scriptpkg.ExtractedEntity{{Value: "Francesco Totti", Type: "PERSON", Confidence: 0.9}},
		},
	}
	candidate := scriptpkg.SegmentAssetCandidate{
		AssetID: "totti", Provider: scriptpkg.VidRushProviderInternetImages,
		Entity: "Francesco Totti", SourceURL: "https://images.example/totti.jpg",
		SemanticStatus: "accepted", SemanticScore: 0.95,
	}
	got := filterEntityImageSelectionCandidates([]scriptpkg.SegmentAssetCandidate{candidate}, segment, []string{"PERSON"})
	if len(got) != 1 || got[0].Purpose != scriptpkg.ImagePurposePortrait {
		t.Fatalf("person candidate = %+v, want one portrait candidate", got)
	}
}
