package media

import (
	"errors"
	"strings"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/assets/persistence"
	youtubetypes "github.com/Marcuss-ops/PipelineGen/internal/capabilities/youtube/dto"
	youtubeports "github.com/Marcuss-ops/PipelineGen/internal/capabilities/youtube/ports"
)

func deliveredClipState(contentHash string) *clipDeliveryState {
	return &clipDeliveryState{
		contentHash:  contentHash,
		driveFileID:  "drive-file-1",
		driveLink:    "https://drive.example/file/drive-file-1/view",
		downloadURL:  "https://drive.example/download/drive-file-1",
		driveMime:    "video/mp4",
		driveSize:    123456,
		driveSHA:     contentHash,
		drivePrimary: true,
		metadata: map[string]any{
			"delivery_status": "completed",
			"drive_file_id":   "drive-file-1",
			"drive_link":      "https://drive.example/file/drive-file-1/view",
		},
	}
}

func localOnlyClipRequest(contentHash string) persistence.CommitRequest {
	return persistence.CommitRequest{
		AssetID:     "yt_VID_0_10_v1",
		Source:      "youtube",
		ContentHash: contentHash,
		Locations: []persistence.LocationCommit{{
			Kind:          "local",
			Provider:      "local",
			URI:           "/data/clips/yt_VID_0_10_v1.mp4",
			MimeType:      "video/mp4",
			FileSizeBytes: 123456,
			ContentSHA256: contentHash,
			IsPrimary:     true,
		}},
		Metadata: persistence.TypedMetadata{Extra: map[string]any{"video_probe": "ffprobe"}},
	}
}

func TestDecideClipDeliveryRecommitPreservesSameContentDelivery(t *testing.T) {
	hash := strings.Repeat("a", 64)
	state := deliveredClipState(hash)

	for _, status := range []string{"completed", "superseded", ""} {
		decision := decideClipDeliveryRecommit(state, hash, "", status)
		if !decision.Preserve || decision.Rekey {
			t.Fatalf("status=%q: decision=%+v, want Preserve only", status, decision)
		}
	}
}

func TestDecideClipDeliveryRecommitRekeysTerminalRowWithoutDeliveredIdentity(t *testing.T) {
	hash := strings.Repeat("a", 64)
	undelivered := &clipDeliveryState{contentHash: hash}
	staleLocation := deliveredClipState(hash)
	staleLocation.driveSHA = strings.Repeat("b", 64)

	for name, state := range map[string]*clipDeliveryState{
		"no_drive":        undelivered,
		"stale_drive_sha": staleLocation,
	} {
		for _, status := range []string{"completed", "superseded", "dead_letter", "dead"} {
			decision := decideClipDeliveryRecommit(state, hash, "", status)
			if decision.Preserve || !decision.Rekey {
				t.Fatalf("%s status=%q: decision=%+v, want Rekey only", name, status, decision)
			}
		}
	}
}

func TestDecideClipDeliveryRecommitIgnoresIncomingDriveAndDifferentContent(t *testing.T) {
	hash := strings.Repeat("a", 64)
	state := deliveredClipState(hash)
	if got := decideClipDeliveryRecommit(state, hash, "fresh-drive-id", "completed"); got.Preserve || got.Rekey {
		t.Fatalf("incoming drive identity: decision=%+v, want no-op", got)
	}
	if got := decideClipDeliveryRecommit(state, strings.Repeat("c", 64), "", ""); got.Preserve || got.Rekey {
		t.Fatalf("different content with no canonical event: decision=%+v, want no-op", got)
	}
	if got := decideClipDeliveryRecommit(nil, hash, "", "completed"); !got.Rekey {
		t.Fatalf("missing existing row must rekey a terminal canonical key, got %+v", got)
	}
}

func TestApplyClipDeliveryPreservationRestoresLocationAndMetadata(t *testing.T) {
	hash := strings.Repeat("a", 64)
	req := localOnlyClipRequest(hash)
	state := deliveredClipState(hash)

	applyClipDeliveryPreservation(&req, state, "completed")

	if got := primaryDriveFileID(req.Locations); got != "drive-file-1" {
		t.Fatalf("primaryDriveFileID = %q, want drive-file-1", got)
	}
	var drive *persistence.LocationCommit
	for i := range req.Locations {
		if req.Locations[i].Kind == "drive" {
			drive = &req.Locations[i]
			break
		}
	}
	if drive == nil {
		t.Fatal("drive location not restored")
	}
	if drive.URI != "drive://drive-file-1" ||
		drive.WebViewLink != "https://drive.example/file/drive-file-1/view" ||
		drive.DownloadURL != "https://drive.example/download/drive-file-1" ||
		drive.FileSizeBytes != 123456 ||
		drive.ContentSHA256 != hash ||
		!drive.IsPrimary {
		t.Fatalf("restored drive location mismatch: %+v", *drive)
	}

	meta := req.Metadata.ToMap()
	if meta["delivery_status"] != youtubetypes.DeliveryStatusCompleted {
		t.Fatalf("delivery_status = %v, want completed", meta["delivery_status"])
	}
	if meta["drive_file_id"] != "drive-file-1" {
		t.Fatalf("metadata drive_file_id = %v, want drive-file-1", meta["drive_file_id"])
	}
	if meta["drive_link"] != "https://drive.example/file/drive-file-1/view" {
		t.Fatalf("metadata drive_link = %v", meta["drive_link"])
	}
	if meta["video_probe"] != "ffprobe" {
		t.Fatalf("existing metadata extra lost: %v", meta["video_probe"])
	}
}

func TestApplyClipDeliveryPreservationSynthesizesCompletedStatus(t *testing.T) {
	hash := strings.Repeat("a", 64)
	req := localOnlyClipRequest(hash)
	state := deliveredClipState(hash)
	state.metadata = map[string]any{}

	applyClipDeliveryPreservation(&req, state, "completed")

	if got := req.Metadata.ToMap()["delivery_status"]; got != youtubetypes.DeliveryStatusCompleted {
		t.Fatalf("delivery_status = %v, want synthesized completed", got)
	}
}

func TestFreshClipDeliveryEventKeyIsUniqueAndScoped(t *testing.T) {
	base := BuildClipDriveDeliveryEventKey("yt_VID_0_10_v1", "sha", `{"folder_id":"f"}`)
	one := freshClipDeliveryEventKey(base)
	two := freshClipDeliveryEventKey(base)
	if !strings.HasPrefix(one, base+":redeliver:") {
		t.Fatalf("fresh key = %q, want prefix %q", one, base+":redeliver:")
	}
	if one == two {
		t.Fatalf("fresh keys collided: %q", one)
	}
}

func TestCheckOutboxTerminalAfterCommitOnlyFailsOnFailedTerminals(t *testing.T) {
	for _, status := range []string{"completed", "superseded", "pending", "processing", ""} {
		if err := checkOutboxTerminalAfterCommitPG(nil, false, "clip", "key", status); err != nil {
			t.Fatalf("status=%q: unexpected error %v", status, err)
		}
	}
	for _, status := range []string{"dead_letter", "dead"} {
		err := checkOutboxTerminalAfterCommitPG(nil, false, "clip", "key", status)
		if !errors.Is(err, youtubeports.ErrOutboxTerminalConflict) {
			t.Fatalf("status=%q: err=%v, want ErrOutboxTerminalConflict", status, err)
		}
	}
}
