package media

import (
	"testing"

	youtubetypes "github.com/Marcuss-ops/PipelineGen/internal/capabilities/youtube/dto"
	kernelmedia "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
)

// TestBuildYouTubeCommitRequestCarriesTheMeasuredVideoFacts pins the one hop
// that connects the commit-time ffprobe to the row: the facts measured on the
// artifact must land in metadata_json, otherwise every consumer keeps
// re-probing the file (or treating a known defect as unknown) and the audit at
// ingest buys nothing.
func TestBuildYouTubeCommitRequestCarriesTheMeasuredVideoFacts(t *testing.T) {
	clip := youtubetypes.ClipAsset{
		ID:            "clip-facts-1",
		VideoID:       "iHaK0M-207o",
		LocalPath:     "/tmp/clip.mp4",
		ContentSHA256: kernelmedia.CanonicalVideoExtradataSHA256,
		PolicyVersion: "v1",
		Metadata: youtubetypes.CanonicalClipMetadata{
			Category:         "sport",
			Summary:          "measured facts travel with the row",
			SourceURL:        "https://www.youtube.com/watch?v=iHaK0M-207o",
			SourceProvider:   "youtube",
			VideoID:          "iHaK0M-207o",
			ClipStartSec:     60,
			ClipEndSec:       70,
			ClipDurationSec:  10,
			PolicyVersion:    "v1",
			SourceVersion:    "policy-v1",
			OriginalLanguage: "it",
		},
		VideoFacts: map[string]string{
			"video_probe":            "ffprobe",
			"video_extradata_sha256": kernelmedia.CanonicalVideoExtradataSHA256,
			"video_sar":              "1:1",
			"video_time_base":        "1/90000",
			// A typed field the metadata bag already owns: Extra must not win.
			"summary": "smuggled",
		},
	}

	req, err := buildYouTubeCommitRequest(clip.ID, clip)
	if err != nil {
		t.Fatalf("buildYouTubeCommitRequest: %v", err)
	}
	metadata := req.Metadata.ToMap()
	for key, want := range map[string]any{
		"video_probe":            "ffprobe",
		"video_extradata_sha256": kernelmedia.CanonicalVideoExtradataSHA256,
		"video_sar":              "1:1",
		"video_time_base":        "1/90000",
	} {
		if got := metadata[key]; got != want {
			t.Fatalf("metadata_json[%q] = %v, want %v (measured facts must reach the row)", key, got, want)
		}
	}
	if got := metadata["summary"]; got == "smuggled" {
		t.Fatalf("summary = %v: a source-specific extra must not override a typed field", got)
	}
}

// TestVideoFactsExtraOfAnUnmeasuredClipIsAbsent pins the "unknown, not empty"
// contract: a clip whose probe failed carries no facts at all, so the consumer
// sees a row WITHOUT video_probe (UNKNOWN) instead of one claiming zero values.
func TestVideoFactsExtraOfAnUnmeasuredClipIsAbsent(t *testing.T) {
	if extra := videoFactsExtra(nil); extra != nil {
		t.Fatalf("videoFactsExtra(nil) = %v, want nil", extra)
	}
	if extra := videoFactsExtra(map[string]string{" ": "x"}); len(extra) != 0 {
		t.Fatalf("videoFactsExtra(blank key) = %v, want empty", extra)
	}
}
