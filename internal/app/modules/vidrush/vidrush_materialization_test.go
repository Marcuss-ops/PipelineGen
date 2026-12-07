package vidrush

import (
	"reflect"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/finalization"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/config"
)

const testImagesRoot = "1-jaglYikruz_OkXlg_L07ZcU-ii5fiRy"

// TestIntermediateArtifactMetadata pins the role classification the single
// ArtifactDrivePolicy reads: an explicit upload_to_drive request keeps the
// artifact a deliverable, and every other VidRush artifact is an intermediate
// whose durable location is the local content address (so Drive
// policy=deliverables skips it with zero HTTP calls to Google).
func TestIntermediateArtifactMetadata(t *testing.T) {
	if metadata := intermediateArtifactMetadata(true); metadata != nil {
		t.Fatalf("explicit Drive request must stay a deliverable, got %#v", metadata)
	}
	metadata := intermediateArtifactMetadata(false)
	if got := metadata[finalization.MetadataArtifactRole]; got != string(finalization.RoleIntermediate) {
		t.Fatalf("artifact_role = %v, want %q", got, finalization.RoleIntermediate)
	}
	intermediate := finalization.VerifiedArtifact{ArtifactMetadata: metadata}
	if (finalization.DrivePolicy{Mode: finalization.DrivePolicyDeliverables}).RequiresDrive(intermediate) {
		t.Fatal("CAS-only entity image must not require a Drive publication")
	}
	if !finalization.DefaultDrivePolicy().RequiresDrive(intermediate) {
		t.Fatal("the historical policy must keep publishing entity images (rollback switch)")
	}
}

// TestArtifactRequireDriveHonoursFamilyAndDeploymentPolicy pins the resolution
// of a payload's explicit Drive request.
//
// Ticket 01 (2026-12-07): under the deliverables policy an entity image is an
// intermediate even when the recorded payload still says upload_to_drive: true
// — its reader is local, so the flag could only re-arm 401 uploads / 806 s. With
// PIPELINE_ARTIFACT_DRIVE_POLICY=all the flag keeps its historical meaning, and
// that mode is the documented rollback.
//
// Ticket 04 (2026-12-07): other VidRush families keep honouring the explicit
// request, so a provider that needs a Drive copy by contract is unaffected.
func TestArtifactRequireDriveHonoursFamilyAndDeploymentPolicy(t *testing.T) {
	image := scriptpkg.SegmentAssetCandidate{AssetID: "entity-image-1", Provider: scriptpkg.VidRushProviderInternetImages}
	generated := scriptpkg.SegmentAssetCandidate{AssetID: "generated-1", Provider: scriptpkg.VidRushProviderImageGeneration}
	clip := scriptpkg.SegmentAssetCandidate{AssetID: "provider-clip-1", Provider: scriptpkg.VidRushProviderYouTube}
	cases := []struct {
		name       string
		candidate  scriptpkg.SegmentAssetCandidate
		requested  bool
		historical bool
		want       bool
	}{
		{name: "image request under historical policy", candidate: image, requested: true, historical: true, want: true},
		{name: "generated image request under historical policy", candidate: generated, requested: true, historical: true, want: true},
		{name: "image request under deliverables policy", candidate: image, requested: true, historical: false, want: false},
		{name: "generated image request under deliverables policy", candidate: generated, requested: true, historical: false, want: false},
		{name: "image without request", candidate: image, requested: false, historical: true, want: false},
		{name: "clip request under deliverables policy", candidate: clip, requested: true, historical: false, want: true},
		{name: "clip without request", candidate: clip, requested: false, historical: false, want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := artifactRequireDrive(tc.candidate, tc.requested, tc.historical); got != tc.want {
				t.Fatalf("artifactRequireDrive = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestIntermediateArtifactMetadataClassifiesNonImageFamilies pins ticket 04:
// a provider clip that was not explicitly requested reaches Prepare as an
// intermediate, so the deliverables policy returns an object-store location
// instead of publishing bytes no reader consumes.
func TestIntermediateArtifactMetadataClassifiesNonImageFamilies(t *testing.T) {
	metadata := intermediateArtifactMetadata(false)
	clipArtifact := finalization.VerifiedArtifact{
		Kind:             finalization.KindVideo,
		SHA256:           "2c5be396a34aa6559d2a9a3c9d1e6fe7f0f8b7e6d5c4b3a29180716253443526",
		ArtifactMetadata: metadata,
	}
	policy := finalization.DrivePolicy{Mode: finalization.DrivePolicyDeliverables}
	if policy.RequiresDrive(clipArtifact) {
		t.Fatal("a non-requested VidRush clip must not require a Drive publication")
	}
	location := finalization.ObjectStoreLocation(clipArtifact)
	if location.Provider != "objectstore" || location.FileID != clipArtifact.SHA256 {
		t.Fatalf("location = %+v, want the content address on the object store", location)
	}
}

// TestEntityImageLibraryDestinationPinsCanonicalSlugUnderTheImagesRoot pins the
// library layout an entity image must land in:
//
//	<ImagesRootFolder>/<canonical-entity-slug>/<file>
//
// i.e. the images root as the resolved folder and EXACTLY ONE subpath segment,
// the canonical entity slug — never <Title>/<Language>/images, and never the
// duplicated <slug>/<slug> nesting that produced
// Immagini/scottie-pippen/scottie-pippen/scottie-pippen.jpg.
func TestEntityImageLibraryDestinationPinsCanonicalSlugUnderTheImagesRoot(t *testing.T) {
	candidate := scriptpkg.SegmentAssetCandidate{
		AssetID:  "entity-image-7",
		Provider: scriptpkg.VidRushProviderInternetImages,
		Entity:   "Michael Jordan",
	}
	root, subpath, ok := entityImageLibraryDestination(candidate, testImagesRoot)
	if !ok {
		t.Fatal("entity image must resolve to a library destination")
	}
	if root != testImagesRoot {
		t.Fatalf("library root = %q, want %q", root, testImagesRoot)
	}
	if !reflect.DeepEqual(subpath, []string{"michael-jordan"}) {
		t.Fatalf("library subpath = %#v, want [michael-jordan]", subpath)
	}
	if len(subpath) != 1 {
		t.Fatalf("the per-image layout is ONE folder level below the root, got %d levels: %#v", len(subpath), subpath)
	}
}

// TestEntityImageLibraryDestinationIsIdentityNotRunScoped pins the reuse
// contract: two different runs requesting the same person resolve to the SAME
// folder, and the plan title/language cannot influence it (the function has no
// plan input by construction, so this test documents the invariant the call site
// must keep).
func TestEntityImageLibraryDestinationIsIdentityNotRunScoped(t *testing.T) {
	variants := []string{"Michael Jordan", "MICHAEL JORDAN", "  Michael   Jordan  ", "Michael Jordan's"}
	for _, variant := range variants {
		root, subpath, ok := entityImageLibraryDestination(scriptpkg.SegmentAssetCandidate{
			AssetID: "entity-image-8", Provider: scriptpkg.VidRushProviderImageGeneration, Entity: variant,
		}, testImagesRoot)
		if !ok || root != testImagesRoot || !reflect.DeepEqual(subpath, []string{"michael-jordan"}) {
			t.Fatalf("variant %q = (%q, %#v, %v), want (%q, [michael-jordan], true)", variant, root, subpath, ok, testImagesRoot)
		}
	}
}

// TestEntityImageLibraryDestinationDeclinesWhenUndeterminable proves the
// fail-soft half: a caller with no images root, a non-entity image, or an entity
// name that yields no canonical identity keeps the generic per-image destination
// instead of inventing a library folder.
func TestEntityImageLibraryDestinationDeclinesWhenUndeterminable(t *testing.T) {
	entityImage := scriptpkg.SegmentAssetCandidate{
		AssetID: "entity-image-9", Provider: scriptpkg.VidRushProviderInternetImages, Entity: "Michael Jordan",
	}
	cases := []struct {
		name      string
		candidate scriptpkg.SegmentAssetCandidate
		root      string
	}{
		{name: "no images root", candidate: entityImage, root: "   "},
		{name: "entity-less image", candidate: scriptpkg.SegmentAssetCandidate{AssetID: "scene-image", Provider: scriptpkg.VidRushProviderInternetImages}, root: testImagesRoot},
		{name: "clip provider", candidate: scriptpkg.SegmentAssetCandidate{AssetID: "yt_clip", Provider: scriptpkg.VidRushProviderYouTube, Entity: "Michael Jordan"}, root: testImagesRoot},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root, subpath, ok := entityImageLibraryDestination(tc.candidate, tc.root)
			if ok || root != "" || subpath != nil {
				t.Fatalf("expected the generic destination to stay in charge, got (%q, %#v, %v)", root, subpath, ok)
			}
		})
	}
}

// TestSafeArtifactFilenameDoesNotDoubleTheExtension pins the file name an image
// receives inside its per-image folder. A web-image asset id commonly carries
// the source file name (or a URL ending in ".jpg"), and appending the extension
// unconditionally published `…jpg.jpg` into the library — visible in the real
// Drive tree as the folder `File_Scottie Pippen 5-2-22_jpg_jpg`.
func TestSafeArtifactFilenameDoesNotDoubleTheExtension(t *testing.T) {
	cases := []struct{ assetID, ext, want string }{
		// The doubled-extension regression, in both spellings.
		{"File_Scottie Pippen 5-2-22.jpg", ".jpg", "File_Scottie Pippen 5-2-22.jpg"},
		{"File_Scottie Pippen 5-2-22.JPG", ".jpg", "File_Scottie Pippen 5-2-22.JPG"},
		{"https://cdn.example/images/michael-jordan.jpg", ".jpg", "michael-jordan.jpg"},
		// A distinct extension must still be appended (the id is not the name).
		{"entity-image-9073", ".jpg", "entity-image-9073.jpg"},
		{"2c5be396a34aa655", ".png", "2c5be396a34aa655.png"},
		// A dot inside the stem is not an extension.
		{"Michael B. Jordan", ".jpg", "Michael B. Jordan.jpg"},
		// Degenerate ids keep a usable name instead of producing a bare ".jpg".
		{"", ".jpg", "vidrush-asset.jpg"},
		{".", ".jpg", "vidrush-asset.jpg"},
		// A trailing slash resolves to the last path segment, not to ".jpg".
		{"https://cdn.example/images/", ".jpg", "images.jpg"},
	}
	for _, tc := range cases {
		if got := safeArtifactFilename(tc.assetID, tc.ext); got != tc.want {
			t.Errorf("safeArtifactFilename(%q, %q) = %q, want %q", tc.assetID, tc.ext, got, tc.want)
		}
	}
}

// TestCanonicalImagesRootIsTheDefaultImagesRoot pins the operator-facing half of
// the contract: the library root the finalizer pins is the canonical
// DefaultImagesRootFolderID when the local config does not override it, so the
// per-image layout is the same on every node even with an empty/ignored
// config.yaml.
func TestCanonicalImagesRootIsTheDefaultImagesRoot(t *testing.T) {
	if got := (config.DriveConfig{}).ImagesFolder(); got != config.DefaultImagesRootFolderID {
		t.Fatalf("DriveConfig{}.ImagesFolder() = %q, want %q", got, config.DefaultImagesRootFolderID)
	}
	if root, _, ok := entityImageLibraryDestination(scriptpkg.SegmentAssetCandidate{
		AssetID: "entity-image-10", Provider: scriptpkg.VidRushProviderInternetImages, Entity: "Scottie Pippen",
	}, (config.DriveConfig{}).ImagesFolder()); !ok || root != config.DefaultImagesRootFolderID {
		t.Fatalf("library root = %q (ok=%v), want %q", root, ok, config.DefaultImagesRootFolderID)
	}
}
