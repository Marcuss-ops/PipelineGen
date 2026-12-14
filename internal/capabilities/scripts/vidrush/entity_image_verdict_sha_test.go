package vidrush

import (
	"context"
	"strings"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/images/entitycatalog"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// hydrateVerdictRepo answers ListCandidates with a fixed row set, ignoring the
// entity id: the fixture identity is not what the test asserts.
type hydrateVerdictRepo struct {
	entitycatalog.Repository
	rows  []entitycatalog.Candidate
	calls int
}

func (r *hydrateVerdictRepo) ListCandidates(context.Context, string, int) ([]entitycatalog.Candidate, error) {
	r.calls++
	return r.rows, nil
}

func acceptedVerdictRow(sha string) entitycatalog.Candidate {
	return entitycatalog.Candidate{
		CanonicalEntityID: "person:silvio-berlusconi",
		Provider:          "internet_images",
		SourceURL:         "https://example.invalid/berlusconi-portrait.jpg",
		ContentSHA256:     sha,
		SemanticStatus:    scriptpkg.CandidateSemanticAccepted,
		SemanticScore:     0.93,
		QualityReason:     "deterministic identity verification confirmed",
		VerifierVersion:   entitycatalog.CandidateVerifierVersion,
	}
}

// A reused catalog candidate carries its immutable content digest but no
// source URL. Matching verdicts on the URL alone left every warm candidate
// unverified, so a warm rerun produced zero images while the same payload cold
// produced seven verified portraits. The digest is the stable key.
func TestHydratePersonImageVerdictsMatchesByContentDigest(t *testing.T) {
	sha := strings.Repeat("a", 64)
	repo := &hydrateVerdictRepo{rows: []entitycatalog.Candidate{acceptedVerdictRow(sha)}}
	candidates := []scriptpkg.SegmentAssetCandidate{{
		Provider:      "internet_images",
		Entity:        "Silvio Berlusconi",
		ContentSHA256: sha,
	}}

	hydratePersonImageVisualVerdicts(context.Background(), repo, nil, candidates)

	if candidates[0].SemanticStatus != scriptpkg.CandidateSemanticAccepted {
		t.Fatalf("semantic status = %q, want %q: the digest verdict was not stamped", candidates[0].SemanticStatus, scriptpkg.CandidateSemanticAccepted)
	}
	if candidates[0].SemanticScore == 0 {
		t.Fatal("semantic score was not copied with the verdict")
	}
}

// An unknown digest must not borrow somebody else's verdict.
func TestHydratePersonImageVerdictsIgnoresUnknownContentDigest(t *testing.T) {
	repo := &hydrateVerdictRepo{rows: []entitycatalog.Candidate{acceptedVerdictRow(strings.Repeat("a", 64))}}
	candidates := []scriptpkg.SegmentAssetCandidate{{
		Provider:      "internet_images",
		Entity:        "Silvio Berlusconi",
		ContentSHA256: strings.Repeat("b", 64),
	}}

	hydratePersonImageVisualVerdicts(context.Background(), repo, nil, candidates)

	if candidates[0].SemanticStatus != "" {
		t.Fatalf("semantic status = %q, want empty: an unknown digest must stay unverified", candidates[0].SemanticStatus)
	}
}
