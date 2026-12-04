package artifacts

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	job "github.com/Marcuss-ops/PipelineGen/internal/kernel/job"
	script "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	filesystem "github.com/Marcuss-ops/PipelineGen/internal/platform/filesystem"
)

func TestPersistGeneratedArtifactsAddsRemoteFinalVideo(t *testing.T) {
	jobID := "final-video-persistence-test"
	tempRoot := t.TempDir()
	source := filepath.Join(t.TempDir(), "master.mp4")
	payload := []byte("certified-final-video")
	if err := os.WriteFile(source, payload, 0o644); err != nil {
		t.Fatal(err)
	}
	videoSHA, err := job.ComputeSHA256(filesystem.NewOS(), source)
	if err != nil {
		t.Fatal(err)
	}
	result := &script.GenerationResult{
		Title:    "Obama: venti minuti",
		Language: "it",
		RemoteFinalVideo: &script.RemoteFinalVideoArtifact{
			JobID:         "job_remote",
			Path:          source,
			SHA256:        videoSHA,
			SizeBytes:     int64(len(payload)),
			ArtifactURL:   "https://master.example/artifacts/final.mp4",
			DriveFolderID: "folder-1",
		},
	}

	artifacts, err := PersistGeneratedArtifacts(context.Background(), tempRoot, jobID, result, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(artifacts) != 2 {
		t.Fatalf("artifacts=%d, want script_json plus final_video", len(artifacts))
	}
	var final job.Artifact
	for _, artifact := range artifacts {
		if artifact.Kind == job.ArtifactKindFinalVideo {
			final = artifact
		}
	}
	if final.Kind != job.ArtifactKindFinalVideo || final.Required != true {
		t.Fatalf("final video artifact was not emitted as required: %+v", final)
	}
	if final.Path != source || final.SHA256 != videoSHA || final.SizeBytes != int64(len(payload)) {
		t.Fatalf("final video identity was not preserved: %+v", final)
	}
	if final.MIMEType != "video/mp4" || final.Filename != "Obama- venti minuti.mp4" {
		t.Fatalf("final video presentation is wrong: %+v", final)
	}
	if got := final.ArtifactMetadata["resolved_folder_id"]; got != "folder-1" {
		t.Fatalf("resolved_folder_id=%v, want folder-1", got)
	}
	if got := final.ArtifactMetadata["drive_publication"]; got != "deferred" {
		t.Fatalf("drive_publication=%v, want deferred", got)
	}

	scriptJSON, err := os.ReadFile(filepath.Join(workspaceOutputDir(tempRoot, jobID), "script.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(scriptJSON), source) {
		t.Fatalf("script.json leaked the local final video path: %s", scriptJSON)
	}
	if !strings.Contains(string(scriptJSON), `"job_id": "job_remote"`) {
		t.Fatalf("script.json lost the remote final video receipt: %s", scriptJSON)
	}
}

func TestPersistGeneratedArtifactsKeepsVerifiedDriveReferenceWithoutBytes(t *testing.T) {
	jobID := "final-video-drive-reference"
	const fileID = "drive-file-verified"
	const driveURL = "https://drive.google.com/file/d/drive-file-verified/view"
	videoSHA := strings.Repeat("a", 64)
	result := &script.GenerationResult{
		Title: "Remote final", Language: "it",
		RemoteFinalVideo: &script.RemoteFinalVideoArtifact{
			JobID: "job_remote", SHA256: videoSHA, SizeBytes: 1234,
			ArtifactURL: driveURL, DeliveryStatus: "SUCCEEDED", DriveFileID: fileID,
		},
	}
	artifacts, err := PersistGeneratedArtifacts(context.Background(), t.TempDir(), jobID, result, nil)
	if err != nil {
		t.Fatalf("PersistGeneratedArtifacts: %v", err)
	}
	var final job.Artifact
	for _, artifact := range artifacts {
		if artifact.Kind == job.ArtifactKindFinalVideo {
			final = artifact
		}
	}
	if final.Kind != job.ArtifactKindFinalVideo {
		t.Fatalf("prepublished final video missing: %+v", artifacts)
	}
	if final.Required || final.Path != "" || final.DriveFileID != fileID || final.RemoteFileID != fileID || final.RemoteWebViewLink != driveURL {
		t.Fatalf("prepublished Drive reference = %+v", final)
	}
	if final.SHA256 != videoSHA || final.SizeBytes != 1234 || final.ArtifactMetadata["drive_publication"] != "published" {
		t.Fatalf("prepublished artifact identity = %+v", final)
	}
}

// TestPersistGeneratedArtifactsKeepsPublishedDriveReferenceWithoutArtifactURL is
// the direct-delivery contract: a Master that published the composite reports a
// Drive identity, not necessarily an HTTPS artifact locator. Requiring the URL
// silently dropped the deliverable from the manifest right after a successful
// direct delivery, so the run finalized without its video.
func TestPersistGeneratedArtifactsKeepsPublishedDriveReferenceWithoutArtifactURL(t *testing.T) {
	const fileID = "drive-file-direct"
	videoSHA := strings.Repeat("b", 64)
	wantLink := "https://drive.google.com/file/d/" + fileID
	result := &script.GenerationResult{
		Title: "Remote final", Language: "it",
		RemoteFinalVideo: &script.RemoteFinalVideoArtifact{
			JobID: "job_remote", SHA256: videoSHA, SizeBytes: 4321,
			ArtifactURL: "velox-drive://" + fileID, DeliveryStatus: "SUCCEEDED", DriveFileID: fileID,
		},
	}
	artifacts, err := PersistGeneratedArtifacts(context.Background(), t.TempDir(), "final-video-direct", result, nil)
	if err != nil {
		t.Fatalf("PersistGeneratedArtifacts: %v", err)
	}
	var final job.Artifact
	for _, artifact := range artifacts {
		if artifact.Kind == job.ArtifactKindFinalVideo {
			final = artifact
		}
	}
	if final.Kind != job.ArtifactKindFinalVideo {
		t.Fatalf("directly delivered final video missing: %+v", artifacts)
	}
	if final.Required || final.Path != "" || final.DriveFileID != fileID || final.DriveLink != wantLink {
		t.Fatalf("direct Delivery reference = %+v", final)
	}
	if final.RemoteWebViewLink != wantLink || final.ArtifactMetadata["drive_link"] != wantLink {
		t.Fatalf("direct Delivery link = %+v / %v", final.RemoteWebViewLink, final.ArtifactMetadata["drive_link"])
	}
	if final.ArtifactMetadata["drive_publication"] != "published" {
		t.Fatalf("drive_publication = %v, want published", final.ArtifactMetadata["drive_publication"])
	}
}

// TestPersistGeneratedArtifactsRejectsIncompleteDirectDelivery keeps the bypass
// fail-closed: a delivery claim without a certified size or sha256 is not a
// published artifact, so no Drive identity is registered from it.
func TestPersistGeneratedArtifactsRejectsIncompleteDirectDelivery(t *testing.T) {
	result := &script.GenerationResult{
		Title: "Remote final", Language: "it",
		RemoteFinalVideo: &script.RemoteFinalVideoArtifact{
			JobID: "job_remote", SizeBytes: 4321, DeliveryStatus: "SUCCEEDED", DriveFileID: "drive-file-direct",
		},
	}
	artifacts, err := PersistGeneratedArtifacts(context.Background(), t.TempDir(), "final-video-incomplete", result, nil)
	if err != nil {
		t.Fatalf("PersistGeneratedArtifacts: %v", err)
	}
	for _, artifact := range artifacts {
		if artifact.Kind == job.ArtifactKindFinalVideo {
			t.Fatalf("uncertified direct delivery was registered: %+v", artifact)
		}
	}
}
