package vidrush

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/images/entitycatalog"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func semanticGateCandidate(assetID string) scriptpkg.SegmentAssetCandidate {
	return scriptpkg.SegmentAssetCandidate{
		AssetID: assetID, Provider: scriptpkg.VidRushProviderInternetImages,
		SourceURL: "https://images.example/" + assetID + ".jpg",
	}
}

func TestApplyInternetImageSemanticGateFailOpenAndThreshold(t *testing.T) {
	unknown := semanticGateCandidate("unknown")
	accepted := semanticGateCandidate("accepted")
	accepted.SemanticStatus = entitycatalog.CandidateSemanticAccepted
	accepted.SemanticScore = 0.9
	atFloor := semanticGateCandidate("at-floor")
	atFloor.SemanticScore = MinInternetImageSemanticScore
	rejected := semanticGateCandidate("rejected")
	rejected.SemanticStatus = entitycatalog.CandidateSemanticRejected
	belowFloor := semanticGateCandidate("below-floor")
	belowFloor.SemanticScore = 0.1

	out := applyInternetImageSemanticGate([]scriptpkg.SegmentAssetCandidate{unknown, accepted, atFloor, rejected, belowFloor})
	got := make([]string, 0, len(out))
	for _, candidate := range out {
		got = append(got, candidate.AssetID)
	}
	want := []string{"unknown", "accepted", "at-floor"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("gate kept %v, want %v", got, want)
	}
}

func TestFilterInternetImageCandidatesAppliesSemanticGate(t *testing.T) {
	rejected := semanticGateCandidate("rejected")
	rejected.SemanticStatus = entitycatalog.CandidateSemanticRejected
	kept := semanticGateCandidate("kept")
	out := filterInternetImageCandidates([]scriptpkg.SegmentAssetCandidate{rejected, kept})
	if len(out) != 1 || out[0].AssetID != "kept" {
		t.Fatalf("filterInternetImageCandidates = %+v, want only the unrejected candidate", out)
	}
}

func TestFilterContextImageCandidatesUsesSceneAndSourceTextWithoutVLM(t *testing.T) {
	good := semanticGateCandidate("good")
	good.Query = "C'è posta per te"
	good.SourceURL = "https://images.example/ce-posta-per-te-alessia-quarto.jpg"
	noise := semanticGateCandidate("noise")
	noise.Query = good.Query
	noise.SourceURL = "https://images.example/panate-1200x800.jpg"
	document := semanticGateCandidate("document")
	document.Query = good.Query
	document.SourceURL = "https://thumb.wikimedia.org/file.pdf/page1-960px-file.pdf.jpg"

	got := filterContextImageCandidates([]scriptpkg.SegmentAssetCandidate{good, noise, document}, "La storia di C'è posta per te.")
	if len(got) != 1 || got[0].AssetID != "good" {
		t.Fatalf("context filter kept %+v; want only the source tied to the scene query", got)
	}
}

func TestFilterInternetImageCandidatesRejectsDocumentThumbnailEverywhere(t *testing.T) {
	candidate := semanticGateCandidate("document")
	candidate.SourceURL = "https://thumb.wikimedia.org/file.pdf/page1-960px-file.pdf.jpg"
	if got := filterInternetImageCandidates([]scriptpkg.SegmentAssetCandidate{candidate}); len(got) != 0 {
		t.Fatalf("document thumbnail survived the shared image filter: %+v", got)
	}
}

type erroringSemanticScorer struct{}

func (erroringSemanticScorer) ScoreImageCandidates(context.Context, string, []scriptpkg.SegmentAssetCandidate) ([]scriptpkg.SegmentAssetCandidate, error) {
	return nil, errors.New("sidecar unavailable")
}

type rejectingSemanticScorer struct{}

func (rejectingSemanticScorer) ScoreImageCandidates(_ context.Context, _ string, in []scriptpkg.SegmentAssetCandidate) ([]scriptpkg.SegmentAssetCandidate, error) {
	out := make([]scriptpkg.SegmentAssetCandidate, 0, len(in))
	for _, candidate := range in {
		if candidate.AssetID == "score-reject" {
			candidate.SemanticStatus = entitycatalog.CandidateSemanticRejected
			candidate.SemanticScore = 0
		} else {
			candidate.SemanticStatus = entitycatalog.CandidateSemanticAccepted
			candidate.SemanticScore = 0.8
		}
		out = append(out, candidate)
	}
	return out, nil
}

func TestScoreInternetImageCandidatesFailOpen(t *testing.T) {
	in := []scriptpkg.SegmentAssetCandidate{semanticGateCandidate("a")}
	if out, err := scoreInternetImageCandidates(context.Background(), nil, "q", in); err != nil || len(out) != 1 {
		t.Fatalf("nil scorer = (%v, %v), want passthrough", out, err)
	}
	out, err := scoreInternetImageCandidates(context.Background(), erroringSemanticScorer{}, "q", in)
	if err == nil {
		t.Fatalf("erroring scorer returned no error")
	}
	if len(out) != 1 || out[0].AssetID != "a" {
		t.Fatalf("erroring scorer did not return the unscored candidates: %+v", out)
	}
	scored, err := scoreInternetImageCandidates(context.Background(), rejectingSemanticScorer{}, "q", in)
	if err != nil || scored[0].SemanticStatus != entitycatalog.CandidateSemanticAccepted {
		t.Fatalf("scoring scorer = (%+v, %v)", scored, err)
	}
}

type countingSemanticScorer struct{ calls int }

func (s *countingSemanticScorer) ScoreImageCandidates(_ context.Context, _ string, in []scriptpkg.SegmentAssetCandidate) ([]scriptpkg.SegmentAssetCandidate, error) {
	s.calls++
	return in, nil
}

func TestScoreInternetImageCandidatesSkipsDefinitiveVerdicts(t *testing.T) {
	accepted := semanticGateCandidate("accepted")
	accepted.SemanticStatus = entitycatalog.CandidateSemanticAccepted
	accepted.SemanticScore = 0.92
	accepted.QualityReason = "Ollama visual identity verification confirmed the requested person and one dominant subject"
	rejected := semanticGateCandidate("rejected")
	rejected.SemanticStatus = entitycatalog.CandidateSemanticRejected
	rejected.QualityReason = "Ollama visual verification detected a split panel or collage"
	scorer := &countingSemanticScorer{}

	out, err := scoreInternetImageCandidates(context.Background(), scorer, "q", []scriptpkg.SegmentAssetCandidate{accepted, rejected})
	if err != nil {
		t.Fatal(err)
	}
	if scorer.calls != 0 {
		t.Fatalf("scorer calls = %d, want 0 when every candidate already carries a verdict", scorer.calls)
	}
	if len(out) != 2 || out[0].SemanticStatus != entitycatalog.CandidateSemanticAccepted || out[1].SemanticStatus != entitycatalog.CandidateSemanticRejected {
		t.Fatalf("cached verdicts were rewritten: %+v", out)
	}
}

func TestScoreInternetImageCandidatesRetriesTransientRejection(t *testing.T) {
	transient := semanticGateCandidate("transient")
	transient.SemanticStatus = entitycatalog.CandidateSemanticRejected
	transient.QualityReason = "visual verification failed: context deadline exceeded"
	scorer := &countingSemanticScorer{}

	if _, err := scoreInternetImageCandidates(context.Background(), scorer, "q", []scriptpkg.SegmentAssetCandidate{transient}); err != nil {
		t.Fatal(err)
	}
	if scorer.calls != 1 {
		t.Fatalf("scorer calls = %d, want 1 for a transient rejection", scorer.calls)
	}
}

type fixedInternetImageSearcher struct {
	candidates []scriptpkg.SegmentAssetCandidate
}

func (s fixedInternetImageSearcher) SearchImages(context.Context, InternetImageSearchRequest) ([]scriptpkg.SegmentAssetCandidate, error) {
	return s.candidates, nil
}

func TestCapSemanticVerificationCandidatesKeepsProviderRankOrder(t *testing.T) {
	in := make([]scriptpkg.SegmentAssetCandidate, 0, MaxSemanticVerificationCandidates+3)
	for i := 0; i < MaxSemanticVerificationCandidates+3; i++ {
		in = append(in, semanticGateCandidate(fmt.Sprintf("cand-%02d", i)))
	}
	out := capSemanticVerificationCandidates(in, MaxSemanticVerificationCandidates)
	if len(out) != MaxSemanticVerificationCandidates {
		t.Fatalf("capped candidates = %d, want %d", len(out), MaxSemanticVerificationCandidates)
	}
	for i, candidate := range out {
		want := fmt.Sprintf("cand-%02d", i)
		if candidate.AssetID != want {
			t.Fatalf("candidate[%d] = %q, want %q (provider order must be preserved)", i, candidate.AssetID, want)
		}
	}
	if got := capSemanticVerificationCandidates(in[:3], MaxSemanticVerificationCandidates); len(got) != 3 {
		t.Fatalf("short input was truncated to %d", len(got))
	}
}

func semanticStageInput() ProcessInput {
	return ProcessInput{VidRushSegments: []scriptpkg.VidRushSegmentResult{{
		SegmentID: "semantic-stage", TextHash: "semantic-stage-hash",
		Insights: scriptpkg.SegmentInsights{ImageQueries: []string{"great barrier reef"}},
	}}}
}

func semanticStagePlan() *scriptpkg.ResolvedGenerationPlan {
	return &scriptpkg.ResolvedGenerationPlan{
		ForceRefresh: true,
		MediaPlan: media.MediaPlanSpec{
			ForceRefreshAssets: true,
			ProviderPolicy:     media.MediaProviderPolicy{InternetImages: media.MediaToggleEnabled},
		},
	}
}

func TestMediaResolverImageStageSemanticScorerDropsRejectedCandidates(t *testing.T) {
	searcher := fixedInternetImageSearcher{candidates: []scriptpkg.SegmentAssetCandidate{
		semanticGateCandidate("score-keep"),
		semanticGateCandidate("score-reject"),
	}}
	processor := NewMediaResolverImageStageWithCatalog(searcher, nil, nil).WithSemanticScorer(rejectingSemanticScorer{})

	result, err := processor.Process(context.Background(), semanticStagePlan(), semanticStageInput())
	if err != nil {
		t.Fatalf("Process: %v", err)
	}
	if len(result.VidRushSegments) != 1 {
		t.Fatalf("segments = %d, want 1", len(result.VidRushSegments))
	}
	candidates := result.VidRushSegments[0].Assets.Candidates
	if len(candidates) != 1 || candidates[0].AssetID != "score-keep" {
		t.Fatalf("candidates = %+v, want only score-keep", candidates)
	}
	if candidates[0].SemanticStatus != entitycatalog.CandidateSemanticAccepted {
		t.Fatalf("semantic status = %q, want accepted", candidates[0].SemanticStatus)
	}
}

func TestMediaResolverImageStageSemanticScorerErrorKeepsDiscovery(t *testing.T) {
	searcher := fixedInternetImageSearcher{candidates: []scriptpkg.SegmentAssetCandidate{
		semanticGateCandidate("score-keep"),
		semanticGateCandidate("score-reject"),
	}}
	processor := NewMediaResolverImageStageWithCatalog(searcher, nil, nil).WithSemanticScorer(erroringSemanticScorer{})

	result, err := processor.Process(context.Background(), semanticStagePlan(), semanticStageInput())
	if err != nil {
		t.Fatalf("Process: %v", err)
	}
	if got := len(result.VidRushSegments[0].Assets.Candidates); got != 2 {
		t.Fatalf("candidates = %d, want both kept when scoring is unavailable", got)
	}
	found := false
	for _, warning := range result.Warnings {
		if strings.Contains(warning, "semantic scoring unavailable") {
			found = true
		}
	}
	if !found {
		t.Fatalf("warnings = %v, want a semantic-scoring warning", result.Warnings)
	}
}
