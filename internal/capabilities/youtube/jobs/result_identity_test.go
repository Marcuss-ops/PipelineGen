package jobs

import (
	"errors"
	"testing"

	youtubetypes "github.com/Marcuss-ops/PipelineGen/internal/capabilities/youtube/dto"
)

func TestDedupeExtractItemsCollapsesRetryArtifacts(t *testing.T) {
	resp := &youtubetypes.ExtractResponse{
		VideoID: "VID123",
		Items: []youtubetypes.ExtractItem{
			{ID: "yt_VID123_10_24_v1", Status: "processed", ContentSHA256: "sha", StartSeconds: 10, EndSeconds: 24},
			{ID: "yt_VID123_10_24_v1", Status: "processed", ContentSHA256: "sha", StartSeconds: 10, EndSeconds: 24, DriveFileID: "drive-1", DeliveryStatus: "uploaded"},
			{ID: "yt_VID123_30_44_v1", Status: "processed", ContentSHA256: "sha2", StartSeconds: 30, EndSeconds: 44},
		},
	}
	got, err := dedupeExtractItems(resp)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("len=%d, want 2: %#v", len(got), got)
	}
	if got[0].DriveFileID != "drive-1" {
		t.Fatalf("richer duplicate did not win: %#v", got[0])
	}
}

func TestDedupeExtractItemsRejectsConflictingSHA(t *testing.T) {
	resp := &youtubetypes.ExtractResponse{
		VideoID: "VID123",
		Items: []youtubetypes.ExtractItem{
			{ID: "yt_VID123_10_24_v1", ContentSHA256: "sha1", StartSeconds: 10, EndSeconds: 24},
			{ID: "yt_VID123_10_24_v1", ContentSHA256: "sha2", StartSeconds: 10, EndSeconds: 24},
		},
	}
	_, err := dedupeExtractItems(resp)
	if !errors.Is(err, ErrConflictingResultSHA) {
		t.Fatalf("err=%v, want ErrConflictingResultSHA", err)
	}
}

func TestCanonicalResultKeyUsesVerifierIdentity(t *testing.T) {
	item := youtubetypes.ExtractItem{StartSeconds: 320, EndSeconds: 334}
	got := canonicalResultKey("LJetayjy8y4", item)
	want := "yt_LJetayjy8y4_320_334_v1"
	if got != want {
		t.Fatalf("key=%q, want %q", got, want)
	}
}

func TestBuildResultMapReportsDedupedCount(t *testing.T) {
	h := &JobHandler{}
	resp := &youtubetypes.ExtractResponse{
		OK:      true,
		VideoID: "VID123",
		Items: []youtubetypes.ExtractItem{
			{ID: "yt_VID123_10_24_v1", Status: "processed", ContentSHA256: "sha", StartSeconds: 10, EndSeconds: 24},
			{ID: "yt_VID123_10_24_v1", Status: "processed", ContentSHA256: "sha", StartSeconds: 10, EndSeconds: 24},
		},
	}
	result, err := h.buildResultMap(resp, "done")
	if err != nil {
		t.Fatal(err)
	}
	if result["result_item_count"] != 1 {
		t.Fatalf("count=%v, want 1", result["result_item_count"])
	}
	items, ok := result["items"].([]youtubetypes.ExtractItem)
	if !ok || len(items) != 1 {
		t.Fatalf("items=%#v", result["items"])
	}
}
