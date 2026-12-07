package finalizer

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/finalization"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset"
)

// TestBuildCommitRequest_ObjectStoreUsesCanonicalLocationKind pins the P0
// regression of 2026-12-07: the intermediate artifact policy names the provider
// "objectstore", while asset_locations.location_kind only accepts
// "object_storage". Copying the provider into the kind made every entity image
// fail its commit with SQLSTATE 23514 — and the job still reported SUCCEEDED.
func TestBuildCommitRequest_ObjectStoreUsesCanonicalLocationKind(t *testing.T) {
	artifact := finalization.PublishedArtifact{
		ArtifactID: "entity-image-objectstore",
		Kind:       finalization.KindImage,
		Filename:   "corrado-augias.jpg",
		MIMEType:   "image/jpeg",
		SizeBytes:  2048,
		SHA256:     taxonomyTestSHA,
		Source:     "internet_images",
		Location: finalization.AssetLocation{
			Provider: "objectstore",
			FileID:   taxonomyTestSHA,
			Action:   finalization.PublishCreated,
		},
	}

	req := NewAssetTxFinalizer(nil, nil).buildCommitRequest(artifact)

	require.Len(t, req.Locations, 1)
	require.Equal(t, string(asset.LocationKindObjectStorage), req.Locations[0].Kind,
		"the kind is the physical category the schema accepts, not the provider label")
	require.Equal(t, "objectstore", req.Locations[0].Provider,
		"the provider stays the provenance: only the kind is canonicalised")
	require.NotEqual(t, "objectstore", req.Locations[0].Kind,
		"objectstore is not a value asset_locations_location_kind_check accepts")
}
