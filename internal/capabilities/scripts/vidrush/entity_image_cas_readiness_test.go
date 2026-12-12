package vidrush

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/images/entitycatalog"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// casOnlyImage is a fully persisted entity image whose ONLY durable location is
// the local content-addressed store — the shape every image has once
// PIPELINE_ARTIFACT_DRIVE_POLICY=deliverables marks it intermediate.
func casOnlyImage() scriptpkg.SegmentAssetCandidate {
	return scriptpkg.SegmentAssetCandidate{
		AssetID:            "entity-image-1",
		Provider:           scriptpkg.VidRushProviderInternetImages,
		Entity:             "Michael Jordan",
		SourceURL:          "https://cdn.example/michael-jordan.jpg",
		ContentSHA256:      "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
		LocalPath:          "/var/lib/velox/cas/01/0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
		RightsStatus:       "unknown_allowed",
		AcquisitionStatus:  scriptpkg.VidRushStatusAcquired,
		VerificationStatus: scriptpkg.VidRushStatusVerified,
		PersistenceStatus:  scriptpkg.VidRushStatusPersisted,
		IndexStatus:        "pending",
	}
}

// TestInternetImageCandidateReady_AcceptsCASOnlyLocation locks the CAS-first
// half of Ticket 01: a persisted image with a content address and matching
// local CAS bytes is ready for binding even though it was never uploaded to Drive.
func TestInternetImageCandidateReady_AcceptsCASOnlyLocation(t *testing.T) {
	path, sha := writeCASFixture(t)
	candidate := casOnlyImage()
	candidate.LocalPath, candidate.ContentSHA256 = path, sha
	require.True(t, internetImageCandidateReady(candidate, false))
	require.True(t, readyVidRushCandidate(candidate))

	// The catalog also serves jobs that only ever saw the Drive copy: the
	// content address plus the Drive locator are the durable location, so the
	// hit is ready without a local download. Requiring local bytes here was the
	// reason a Drive-only catalog hit re-acquired every image (ticket 08).
	driveOnly := candidate
	driveOnly.LocalPath = ""
	driveOnly.DriveLink = "https://drive.example/file"
	require.True(t, internetImageCandidateReady(driveOnly, false))

	// Without either location the bytes are unproven: stay fail-closed.
	nowhere := candidate
	nowhere.LocalPath = ""
	require.False(t, internetImageCandidateReady(nowhere, false))
}

// TestInternetImageCandidateReady_StillRequiresADurableLocation keeps the
// fail-closed half: neither a Drive copy nor the CAS object means the bytes
// have no verified local bytes, so the candidate is not bindable.
func TestInternetImageCandidateReady_StillRequiresADurableLocation(t *testing.T) {
	path, sha := writeCASFixture(t)
	orphan := casOnlyImage()
	orphan.LocalPath, orphan.ContentSHA256 = path, sha
	orphan.LocalPath = ""
	require.False(t, internetImageCandidateReady(orphan, false))

	noAddress := casOnlyImage()
	noAddress.LocalPath, noAddress.ContentSHA256 = path, sha
	noAddress.ContentSHA256 = ""
	require.False(t, internetImageCandidateReady(noAddress, false))
}

// TestHasDurableImageLocation pins the one durability predicate every reuse
// path now shares.
func TestHasDurableImageLocation(t *testing.T) {
	require.True(t, hasDurableImageLocation(casOnlyImage()))

	driveOnly := casOnlyImage()
	driveOnly.DriveLink = "https://drive.example/file"
	driveOnly.LocalPath = ""
	require.True(t, hasDurableImageLocation(driveOnly))

	noAddress := casOnlyImage()
	noAddress.ContentSHA256 = "legacy-md5"
	require.False(t, hasDurableImageLocation(noAddress))

	nowhere := casOnlyImage()
	nowhere.LocalPath, nowhere.DriveLink = "", ""
	require.False(t, hasDurableImageLocation(nowhere))
}

// TestApplyEntityImageCatalogMaterialization_AcceptsCASOnlyRow proves the
// catalog read path no longer discards a materialization just because it has no
// Drive link: the CAS object is the durable locator.
func TestApplyEntityImageCatalogMaterialization_AcceptsCASOnlyRow(t *testing.T) {
	path, sha := writeCASFixture(t)
	materialization := &entitycatalog.Materialization{
		Status:        entitycatalog.MaterializationStatusMaterialized,
		AssetID:       "entity-image-1",
		ContentSHA256: sha,
	}
	candidate, ok := applyEntityImageCatalogMaterialization(
		scriptpkg.SegmentAssetCandidate{AssetID: "entity-image-1", Provider: scriptpkg.VidRushProviderInternetImages},
		materialization,
		fakeContentStore{sha: path},
	)
	require.True(t, ok)
	require.Equal(t, path, candidate.LocalPath)
	require.Empty(t, candidate.DriveLink)
	require.True(t, readyVidRushCandidate(candidate))

	// A row whose bytes are NOT on this host and which has no Drive copy is not
	// a reusable materialization.
	_, ok = applyEntityImageCatalogMaterialization(
		scriptpkg.SegmentAssetCandidate{AssetID: "entity-image-1"},
		materialization,
		fakeContentStore{},
	)
	require.False(t, ok)
}

// TestApplyEntityImageCatalogMaterialization_KeepsDriveMaterialization guards
// the historical shape: a Drive-backed row still resolves exactly as before.
func TestApplyEntityImageCatalogMaterialization_KeepsDriveMaterialization(t *testing.T) {
	candidate, ok := applyEntityImageCatalogMaterialization(
		scriptpkg.SegmentAssetCandidate{AssetID: "entity-image-1"},
		&entitycatalog.Materialization{
			Status:        entitycatalog.MaterializationStatusMaterialized,
			AssetID:       "entity-image-1",
			ContentSHA256: "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
			DriveLink:     "https://drive.example/file",
		},
		nil,
	)
	require.True(t, ok)
	require.Equal(t, "https://drive.example/file", candidate.DriveLink)
}
