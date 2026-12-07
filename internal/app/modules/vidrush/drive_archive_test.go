package vidrush

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	finalization "github.com/Marcuss-ops/PipelineGen/internal/capabilities/finalization"
	imagesapp "github.com/Marcuss-ops/PipelineGen/internal/capabilities/images"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func archiveTestHash(i int) string {
	return fmt.Sprintf("%064x", i+1)
}

func archiveTestInput(i int, hash string) imageArchiveInput {
	return imageArchiveInput{
		Candidate: scriptpkg.SegmentAssetCandidate{
			AssetID:       fmt.Sprintf("entity-image-%d", i),
			Provider:      scriptpkg.VidRushProviderInternetImages,
			Entity:        fmt.Sprintf("Entity %d", i),
			ContentSHA256: hash,
		},
		LocalPath:  "/data/cas/ab/cd/" + hash,
		Filename:   fmt.Sprintf("entity-image-%d.jpg", i),
		ImagesRoot: testImagesRoot,
	}
}

// TestBuildImageArchiveEventQueuesOneIntentPerContentAddress is the 80-image
// contract of ticket 01: every finalized entity image queues an asynchronous
// Drive intent, but identical bytes queue ONCE. The outbox collapses intents by
// event key, so a run that re-acquires the same photograph for several scenes
// (or a retried finalize) must reuse the same key — otherwise the archive
// uploads the same bytes N times and the library grows duplicate files.
func TestBuildImageArchiveEventQueuesOneIntentPerContentAddress(t *testing.T) {
	const (
		finalized = 80
		unique    = 60
	)
	keys := make(map[string]bool, unique)
	queued := 0
	for i := 0; i < finalized; i++ {
		hashIndex := i % unique
		hash := archiveTestHash(hashIndex)
		in := archiveTestInput(i, hash)
		// The archive identity is (content address, library folder): the same
		// photograph reused for several scenes of the same entity is ONE
		// archive, which is the dedup the outbox key provides.
		in.Candidate.Entity = fmt.Sprintf("Entity %d", hashIndex)
		event, ok, err := buildImageArchiveEvent(in)
		if err != nil {
			t.Fatalf("image %d: %v", i, err)
		}
		if !ok {
			t.Fatalf("image %d: a fresh entity image must queue an archive intent", i)
		}
		queued++
		keys[event.EventKey] = true

		var payload imagesapp.ImageDriveDeliveryPayload
		if err := json.Unmarshal([]byte(event.PayloadJSON), &payload); err != nil {
			t.Fatalf("image %d: payload is not the image delivery contract: %v", i, err)
		}
		if payload.ContentHash != hash {
			t.Fatalf("image %d: content hash = %q, want %q", i, payload.ContentHash, hash)
		}
		if payload.LocalPath != "/data/cas/ab/cd/"+hash {
			t.Fatalf("image %d: local path = %q, want the CAS object", i, payload.LocalPath)
		}
		if payload.DestinationFolderID != testImagesRoot {
			t.Fatalf("image %d: folder = %q, want the canonical images root", i, payload.DestinationFolderID)
		}
		if len(payload.DestinationSubpath) != 1 || payload.DestinationSubpath[0] == "" {
			t.Fatalf("image %d: subpath = %#v, want the canonical entity folder", i, payload.DestinationSubpath)
		}
		if event.EventType != imagesapp.EventTypeImageDriveDeliveryRequested {
			t.Fatalf("image %d: event type = %q", i, event.EventType)
		}
		if event.AggregateID != fmt.Sprintf("entity-image-%d", i) {
			t.Fatalf("image %d: aggregate = %q", i, event.AggregateID)
		}
	}
	if queued != finalized {
		t.Fatalf("queued intents = %d, want %d", queued, finalized)
	}
	if len(keys) != unique {
		t.Fatalf("distinct event keys = %d, want %d (identical bytes must collapse)", len(keys), unique)
	}
}

// TestBuildImageArchiveEventDeclinesWhenNoArchiveIsNeeded pins the four
// legitimate opt-outs. Each one would otherwise produce a useless (or
// harmful) Drive upload: a duplicate of an artifact that already went to
// Drive, a non-image artifact, bytes with no content identity, or an image
// with no canonical library folder.
func TestBuildImageArchiveEventDeclinesWhenNoArchiveIsNeeded(t *testing.T) {
	hash := archiveTestHash(0)
	cases := []struct {
		name   string
		mutate func(*imageArchiveInput)
	}{
		{name: "already uploaded synchronously", mutate: func(in *imageArchiveInput) { in.PublishedTo = "drive" }},
		{name: "not an entity image family", mutate: func(in *imageArchiveInput) {
			in.Candidate.Provider = scriptpkg.VidRushProviderYouTube
		}},
		{name: "digest is not a canonical sha256", mutate: func(in *imageArchiveInput) {
			in.Candidate.ContentSHA256 = "d41d8cd98f00b204e9800998ecf8427e"
		}},
		{name: "no local bytes", mutate: func(in *imageArchiveInput) { in.LocalPath = "" }},
		{name: "no canonical images root", mutate: func(in *imageArchiveInput) { in.ImagesRoot = "" }},
		{name: "no canonical entity identity", mutate: func(in *imageArchiveInput) {
			in.Candidate.Entity, in.Candidate.EntityID = "", ""
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := archiveTestInput(0, hash)
			tc.mutate(&in)
			event, ok, err := buildImageArchiveEvent(in)
			if err != nil {
				t.Fatalf("declined intent must not error: %v", err)
			}
			if ok {
				t.Fatalf("expected no archive intent, got %#v", event)
			}
		})
	}
}

// TestImageDriveArchiveEventKeyIsContentAddressed pins the dedup identity: the
// hash in any accepted spelling and the destination child path decide the key.
// A restart, a replay or a second run over the same photo must collide.
func TestImageDriveArchiveEventKeyIsContentAddressed(t *testing.T) {
	hash := archiveTestHash(7)
	want := "image-drive-archive:" + hash + ":michael-jordan"
	for _, raw := range []string{
		hash,
		"sha256:" + hash,
		"SHA256:" + strings.ToUpper(hash),
		"  " + hash + "  ",
	} {
		if got := imagesapp.ImageDriveArchiveEventKey(raw, []string{"michael-jordan"}); got != want {
			t.Fatalf("key(%q) = %q, want %q", raw, got, want)
		}
	}
	if got := imagesapp.ImageDriveArchiveEventKey(hash, []string{" ", "michael-jordan", ""}); got != want {
		t.Fatalf("blank path segments must not change the key: %q", got)
	}
	if other := imagesapp.ImageDriveArchiveEventKey(hash, []string{"another-entity"}); other == want {
		t.Fatal("different entity folders must be different archives")
	}
}

// TestArchiveIntentSkipsAnArtifactAlreadyCarryingADriveLocation guards the
// reverse transition of the rollback switch: with
// PIPELINE_ARTIFACT_DRIVE_POLICY=all the preparation already published the
// image, and queueing an archive on top would upload it a second time.
func TestArchiveIntentSkipsAnArtifactAlreadyCarryingADriveLocation(t *testing.T) {
	hash := archiveTestHash(1)
	in := archiveTestInput(1, hash)
	in.PublishedTo = "drive"
	if _, ok, err := buildImageArchiveEvent(in); err != nil || ok {
		t.Fatalf("already-published image must not queue an archive (ok=%v err=%v)", ok, err)
	}
	published := finalization.PublishedArtifact{Location: finalization.AssetLocation{Provider: "drive", FileID: "drive-file-1"}}
	if published.Location.Provider != "drive" {
		t.Fatal("fixture must describe a Drive location")
	}
}
