package imagegate

import (
	"testing"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func acceptedCandidate() scriptpkg.SegmentAssetCandidate {
	return scriptpkg.SegmentAssetCandidate{
		SemanticStatus: scriptpkg.CandidateSemanticAccepted,
		SourceURL:      "https://example.com/photo.jpg",
	}
}

func TestCandidateEligibleForSlotRejectsWatermarkVerdict(t *testing.T) {
	candidate := acceptedCandidate()
	candidate.HasWatermark = true
	if CandidateEligibleForSlot(candidate, false) {
		t.Fatal("a candidate with an explicit watermark verdict must never fill a slot")
	}
}

func TestCandidateEligibleForSlotRejectsWatermarkedStockPreview(t *testing.T) {
	for _, source := range []string{
		"https://media.gettyimages.com/id/123/photo.jpg",
		"https://www.shutterstock.com/image-photo/watermarked-preview.jpg",
		"https://example.com/watermark/photo.jpg",
		"https://example.com/comp/photo.jpg",
	} {
		candidate := acceptedCandidate()
		candidate.SourceURL = source
		if CandidateEligibleForSlot(candidate, false) {
			t.Fatalf("watermarked source %q must be rejected", source)
		}
	}
}

func TestCandidateEligibleForSlotKeepsCleanAcceptedCandidate(t *testing.T) {
	if !CandidateEligibleForSlot(acceptedCandidate(), false) {
		t.Fatal("a clean accepted candidate must still fill a scene slot")
	}
}

func TestReusablePersonImageVerdictAcceptsDeterministicRuntimeVerdict(t *testing.T) {
	// The serving path has no vision model: the deterministic identity check
	// (name/source agreement, noisy-source rejection, video-thumbnail veto) is
	// the runtime verdict and must be reusable across scenes and the warm run.
	candidate := acceptedCandidate()
	candidate.QualityReason = "deterministic identity verification confirmed (vlm disabled)"
	if !ReusablePersonImageVerdict(candidate) {
		t.Fatal("the runtime deterministic verdict must be reusable without a VLM")
	}
	candidate.QualityReason = "ollama visual identity verification confirmed the requested person and one dominant subject"
	if !ReusablePersonImageVerdict(candidate) {
		t.Fatal("a real visual verdict must stay reusable")
	}
}

func TestCandidateEligibleForSlotRejectsVideoThumbnailForPerson(t *testing.T) {
	candidate := acceptedCandidate()
	candidate.QualityReason = "ollama visual identity verification confirmed the requested person and one dominant subject"
	candidate.SourceURL = "https://i.ytimg.com/vi/abc/maxresdefault.jpg"
	if CandidateEligibleForSlot(candidate, true) {
		t.Fatal("a video thumbnail with baked-in title text must not fill a person portrait slot")
	}
	if !CandidateEligibleForSlot(candidate, false) {
		t.Fatal("the same image may stay a contextual scene candidate")
	}
}
