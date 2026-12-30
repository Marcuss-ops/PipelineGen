package overlayplan

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func TestSceneImageCandidatesAppliesGateToExplicitPins(t *testing.T) {
	data := []byte("curated local bytes")
	sum := sha256.Sum256(data)
	digest := hex.EncodeToString(sum[:])
	path := filepath.Join(t.TempDir(), "curated.png")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	pin := func(id string) scriptpkg.OverlayImageAsset {
		return scriptpkg.OverlayImageAsset{SceneID: "scene-1", AssetID: id, LocalPath: path, SHA256: digest, MIMEType: "image/png"}
	}
	result := &contract.GenerateResult{OverlayImages: []scriptpkg.OverlayImageAsset{pin("alamy-preview"), pin("curated-image")}}
	got := SceneImageCandidates(result, "scene-1", 0, nil, 20_000_000, 4)
	if len(got) != 1 {
		t.Fatalf("only the admitted pin may be planned, got %d candidates: %+v", len(got), got)
	}
	if strings.EqualFold(got[0].AssetID, "alamy-preview") {
		t.Fatal("watermarked pin bypassed the admission gate")
	}
	if got[0].SHA256 != digest || !got[0].Pinned {
		t.Fatalf("the admitted pin lost its content identity: %+v", got[0])
	}
}

func TestSceneImageCandidatesPreserveCalibratedScore(t *testing.T) {
	candidate := func(id string, score float64) scriptpkg.SegmentAssetCandidate {
		return scriptpkg.SegmentAssetCandidate{
			SegmentID: "scene-1", AssetID: id,
			Provider: "searxng", Purpose: scriptpkg.ImagePurposeContextual,
			AcquisitionStatus:  scriptpkg.VidRushStatusAcquired,
			VerificationStatus: scriptpkg.VidRushStatusVerified,
			PersistenceStatus:  scriptpkg.VidRushStatusPersisted,
			ContentSHA256:      fmt.Sprintf("%064x", len(id)+100),
			SourceURL:          "https://assets.example/" + id + ".jpg",
			MIMEType:           "image/jpeg",
			SemanticScore:      score,
			SourceStartMs:      1200,
		}
	}
	result := &contract.GenerateResult{Segments: []scriptpkg.VidRushSegmentResult{{
		SegmentID: "scene-1", SceneID: "scene-1",
		Assets: scriptpkg.SegmentAssetSelection{Candidates: []scriptpkg.SegmentAssetCandidate{
			candidate("low-relevance", 0.31),
			candidate("high-relevance", 0.92),
		}},
	}}}
	got := SceneImageCandidates(result, "scene-1", 0, nil, 30_000_000, 2)
	if len(got) != 2 {
		t.Fatalf("expected two admitted images, got %d", len(got))
	}
	if got[0].Score <= got[1].Score || got[0].Score >= 1 {
		t.Fatalf("scores must be calibrated and ranked, got %.2f then %.2f", got[0].Score, got[1].Score)
	}
	if got[0].RequestedAnchorUS != 0 {
		t.Fatalf("asset source offset was misused as a scene anchor: %d", got[0].RequestedAnchorUS)
	}
	if got[0].StartUS != 5_000_000 || got[1].StartUS != 10_000_000 {
		t.Fatalf("unanchored stills must keep the bounded sequential scene schedule: %+v", got)
	}
}
