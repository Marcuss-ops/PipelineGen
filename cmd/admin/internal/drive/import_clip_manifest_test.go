package drive

import (
	"encoding/json"
	"testing"

	platformdrive "github.com/Marcuss-ops/PipelineGen/internal/platform/drive"
)

func TestExternalManifestCandidatesMapsLiveDriveFilesAndMetadata(t *testing.T) {
	manifest := externalClipManifest{
		VideoID: "7BVZlFKYz3k", VideoTitle: "Saviano",
		Clips: []externalManifestClip{{
			ClipID: "7BVZlFKYz3k_main_03_part02", Filename: "7BVZlFKYz3k_main_03_part02_03m06-03m39.mp4",
			Topic: "Topic", Summary: "Summary", SourceTime: sourceTime{Start: "03:06", End: "03:39", DurationSeconds: 33},
			Transcription: json.RawMessage(`{"language":"it","text":"Transcript"}`),
		}},
	}
	files := []platformdrive.DriveFileInfo{{ID: "drive-file", Name: manifest.Clips[0].Filename, MimeType: "video/mp4", Size: 1234}}

	candidates, err := externalManifestCandidates(manifest, files)
	if err != nil {
		t.Fatal(err)
	}
	if len(candidates) != 1 {
		t.Fatalf("candidate count = %d, want 1", len(candidates))
	}
	candidate := candidates[0]
	if candidate.ClipID != manifest.Clips[0].ClipID || candidate.DriveFileID != "drive-file" || candidate.SizeBytes != 1234 {
		t.Fatalf("candidate identity = %+v", candidate)
	}
	if candidate.StartMs != 186_000 || candidate.EndMs != 219_000 {
		t.Fatalf("source span = %d..%dms, want 186000..219000", candidate.StartMs, candidate.EndMs)
	}
	if candidate.ExtraMetadata["topic"] != "Topic" || candidate.ExtraMetadata["transcript_text"] != "Transcript" {
		t.Fatalf("manifest metadata = %+v", candidate.ExtraMetadata)
	}
}

func TestExternalManifestCandidatesFailsIfAnyDriveFileIsMissing(t *testing.T) {
	manifest := externalClipManifest{VideoID: "7BVZlFKYz3k", Clips: []externalManifestClip{{
		ClipID: "7BVZlFKYz3k_main_03_part02", Filename: "clip.mp4",
		SourceTime: sourceTime{Start: "03:06", End: "03:39"},
	}}}
	if _, err := externalManifestCandidates(manifest, nil); err == nil {
		t.Fatal("expected a missing Drive file error")
	}
}

func TestParseManifestTimestamp(t *testing.T) {
	for value, want := range map[string]int64{"03:06": 186_000, "1:02:03": 3_723_000} {
		got, err := parseManifestTimestamp(value)
		if err != nil || got != want {
			t.Fatalf("parseManifestTimestamp(%q) = %d, %v; want %d", value, got, err, want)
		}
	}
}
