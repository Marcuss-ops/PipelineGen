package artifacts

// artifacts_persistence_delivery_test.go — the delivery contract decides what
// the final-video artifact promises. `none` must beat a folder that exists for
// the run's other artifacts, `optional` must queue the copy on the deferred
// publisher, and the normalized `drive_delivery` word must say where the
// deliverable actually is.

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	job "github.com/Marcuss-ops/PipelineGen/internal/kernel/job"
	script "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func remoteVideoResult(t *testing.T, folderID string) *script.GenerationResult {
	t.Helper()
	source := filepath.Join(t.TempDir(), "master.mp4")
	if err := os.WriteFile(source, []byte("remote-video"), 0o644); err != nil {
		t.Fatal(err)
	}
	return &script.GenerationResult{
		Title: "Contratto di consegna",
		RemoteFinalVideo: &script.RemoteFinalVideoArtifact{
			JobID: "job_remote", Path: source, SizeBytes: 12, DriveFolderID: folderID,
		},
	}
}

// TestRemoteFinalVideoNoneNeverPublishesEvenWithAFolder is the point of
// delivery.drive=none: the resolved folder routes the run's other artifacts, it
// must not resurrect a Drive copy the payload explicitly refused.
func TestRemoteFinalVideoNoneNeverPublishesEvenWithAFolder(t *testing.T) {
	result := remoteVideoResult(t, "job-folder-1")
	artifacts, err := PersistGeneratedArtifactsWithOptions(context.Background(), t.TempDir(), "video-none", result,
		PersistOptions{PublishFinalVideoToDrive: true, Delivery: script.DeliverySpec{Drive: script.DriveDeliveryNone}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	video, ok := findArtifact(artifacts, job.ArtifactKindFinalVideo)
	if !ok {
		t.Fatal("final video missing")
	}
	if got := video.ArtifactMetadata["drive_publication"]; got != "disabled" {
		t.Fatalf("drive_publication=%v, want disabled under delivery.drive=none", got)
	}
	if got := video.ArtifactMetadata["drive_delivery"]; got != "not_required" {
		t.Fatalf("drive_delivery=%v, want not_required", got)
	}
}

// TestRemoteFinalVideoOptionalQueuesTheCopy verifies the best-effort branch: the
// copy leaves the run's critical path but is still queued, so the result says
// pending instead of hiding the publication.
func TestRemoteFinalVideoOptionalQueuesTheCopy(t *testing.T) {
	result := remoteVideoResult(t, "job-folder-1")
	artifacts, err := PersistGeneratedArtifactsWithOptions(context.Background(), t.TempDir(), "video-optional", result,
		PersistOptions{Delivery: script.DeliverySpec{Drive: script.DriveDeliveryOptional}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	video, ok := findArtifact(artifacts, job.ArtifactKindFinalVideo)
	if !ok {
		t.Fatal("final video missing")
	}
	if got := video.ArtifactMetadata["drive_publication"]; got != "deferred" {
		t.Fatalf("drive_publication=%v, want deferred so the outbox delivers it", got)
	}
	if got := video.ArtifactMetadata["drive_delivery"]; got != "pending" {
		t.Fatalf("drive_delivery=%v, want pending", got)
	}
}

// TestRemoteFinalVideoOptionalWithoutARequestStaysLocal keeps the opt-in honest:
// optional means "do not wait", not "publish anyway".
func TestRemoteFinalVideoOptionalWithoutARequestStaysLocal(t *testing.T) {
	artifacts, err := PersistGeneratedArtifactsWithOptions(context.Background(), t.TempDir(), "video-optional-local", remoteVideoResult(t, ""),
		PersistOptions{Delivery: script.DeliverySpec{Drive: script.DriveDeliveryOptional}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	video, ok := findArtifact(artifacts, job.ArtifactKindFinalVideo)
	if !ok {
		t.Fatal("final video missing")
	}
	if got := video.ArtifactMetadata["drive_publication"]; got != "disabled" {
		t.Fatalf("drive_publication=%v, want disabled without a request", got)
	}
	if got := video.ArtifactMetadata["drive_delivery"]; got != "not_required" {
		t.Fatalf("drive_delivery=%v, want not_required", got)
	}
}

// TestRemoteFinalVideoRequiredKeepsTheHistoricalDeferral is the unchanged path:
// the zero-value contract still defers a folder-bound composite so the broker
// publishes it exactly as before.
func TestRemoteFinalVideoRequiredKeepsTheHistoricalDeferral(t *testing.T) {
	artifacts, err := PersistGeneratedArtifactsWithOptions(context.Background(), t.TempDir(), "video-required", remoteVideoResult(t, "job-folder-1"),
		PersistOptions{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	video, ok := findArtifact(artifacts, job.ArtifactKindFinalVideo)
	if !ok {
		t.Fatal("final video missing")
	}
	if got := video.ArtifactMetadata["drive_publication"]; got != "deferred" {
		t.Fatalf("drive_publication=%v, want deferred", got)
	}
	if got := video.ArtifactMetadata["drive_folder_id"]; got != "job-folder-1" {
		t.Fatalf("drive_folder_id=%v, want the resolved folder", got)
	}
}

// TestRemoteFinalVideoDirectDeliveryIsDelivered is the positive terminal state:
// the Master published these exact bytes, so no publication intent is queued
// and the normalized word says delivered.
func TestRemoteFinalVideoDirectDeliveryIsDelivered(t *testing.T) {
	result := &script.GenerationResult{
		Title: "Consegnato",
		RemoteFinalVideo: &script.RemoteFinalVideoArtifact{
			JobID:          "job_remote",
			ArtifactURL:    "https://drive.google.com/file/d/drive-file-1/view",
			DeliveryStatus: "SUCCEEDED",
			DriveFileID:    "drive-file-1",
			SHA256:         "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
			SizeBytes:      12,
		},
	}
	artifacts, err := PersistGeneratedArtifactsWithOptions(context.Background(), t.TempDir(), "video-direct", result,
		PersistOptions{Delivery: script.DeliverySpec{Drive: script.DriveDeliveryRequired}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	video, ok := findArtifact(artifacts, job.ArtifactKindFinalVideo)
	if !ok {
		t.Fatal("final video missing")
	}
	if got := video.ArtifactMetadata["drive_publication"]; got != "published" {
		t.Fatalf("drive_publication=%v, want published", got)
	}
	if got := video.ArtifactMetadata["drive_delivery"]; got != "delivered" {
		t.Fatalf("drive_delivery=%v, want delivered", got)
	}
}
