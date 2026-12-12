package vidrush

import (
	"context"
	"testing"
	"time"

	scriptports "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/ports"
	mediadomain "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	"github.com/Marcuss-ops/PipelineGen/pkg/cacheutil"
)

const asyncDriveLink = "https://drive.google.com/file/d/async-drive/view"

type asyncDriveFinalizerStub struct {
	waited bool
}

func (f *asyncDriveFinalizerStub) Finalize(_ context.Context, artifact scriptports.VerifiedArtifact) (scriptpkg.SegmentAssetCandidate, error) {
	candidate := artifact.Candidate
	candidate.ContentSHA256 = artifact.ContentSHA256
	candidate.Width = artifact.Width
	candidate.Height = artifact.Height
	candidate.PersistenceStatus = scriptpkg.VidRushStatusPersisted
	candidate.IndexStatus = scriptpkg.VidRushStatusIndexed
	// The archive is still queued: the finalizer has no link yet.
	candidate.DriveLink = ""
	return candidate, nil
}

func (f *asyncDriveFinalizerStub) AwaitDriveLink(context.Context, string, time.Duration) (string, error) {
	f.waited = true
	return asyncDriveLink, nil
}

func TestVidRushMaterializationWaitsForAsyncDriveLink(t *testing.T) {
	vidrushMaterializedCache = cacheutil.NewLRU(vidrushMaterializedL1Capacity)
	registry := NewVidRushAssetProviderRegistry()
	if err := registry.Register(internetImageMaterializationProviderStub{}); err != nil {
		t.Fatal(err)
	}
	registry.Freeze()
	finalizer := &asyncDriveFinalizerStub{}
	processor := newTestMaterializationProcessor(registry, finalizer)
	processor.catalog = newIntegrationEntityImageCatalog()

	plan := &scriptpkg.ResolvedGenerationPlan{
		Language: "en",
		MediaPlan: mediadomain.MediaPlanSpec{
			ProviderPolicy: mediadomain.MediaProviderPolicy{InternetImages: mediadomain.MediaToggleEnabled},
			Extraction: mediadomain.MediaExtractionPolicy{EntityImages: mediadomain.EntityImagePolicy{
				Enabled: true, EntityTypes: []string{"PERSON"}, UploadToDrive: true,
			}},
		},
	}
	input := ProcessInput{
		SpecScene: scriptpkg.SpecSceneOutput{Version: 1, Scenes: []scriptpkg.SpecScene{{
			ID: "scene-async", SegmentID: "scene-async", Index: 0,
			Annotations: &scriptpkg.SceneAnnotations{PrimaryEntities: []scriptpkg.AnnotatedEntity{{
				CanonicalName: "Dwayne Johnson", Text: "Dwayne Johnson", Type: "PERSON",
			}}},
		}}},
		VidRushSegments: []scriptpkg.VidRushSegmentResult{{
			SegmentID: "scene-async", SceneID: "scene-async", Position: 0,
			Text:     "Dwayne Johnson trained in Los Angeles.",
			TextHash: "async-drive-hash",
			Assets: scriptpkg.SegmentAssetSelection{Candidates: []scriptpkg.SegmentAssetCandidate{{
				AssetID:        "asset-dwayne-async",
				Provider:       scriptpkg.VidRushProviderInternetImages,
				Entity:         "Dwayne Johnson",
				Query:          "Dwayne Johnson",
				SourceURL:      "https://images.example/dwayne.jpg",
				RightsStatus:   "unknown",
				SemanticStatus: "accepted",
			}}},
		}},
	}

	result, err := processor.Process(context.Background(), plan, input)
	if err != nil {
		t.Fatal(err)
	}
	if !finalizer.waited {
		t.Fatal("explicit upload_to_drive must wait for the asynchronous Drive projection")
	}
	candidates := result.VidRushSegments[0].Assets.Candidates
	if len(candidates) != 1 || candidates[0].DriveLink != asyncDriveLink {
		t.Fatalf("materialized candidates = %+v, want drive link %q", candidates, asyncDriveLink)
	}
	img := result.UpdatedSpecScene.Scenes[0].Annotations.PrimaryEntities[0].Image
	if img == nil || img.DriveLink != asyncDriveLink {
		t.Fatalf("entity image binding = %+v, want async Drive link", img)
	}
}
