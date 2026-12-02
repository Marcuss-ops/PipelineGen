package artifacts

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	job "github.com/Marcuss-ops/PipelineGen/internal/kernel/job"
	script "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	filesystem "github.com/Marcuss-ops/PipelineGen/internal/platform/filesystem"
)

// certifiedAudioResult builds a valid certified master so the persistence
// boundary accepts it.
func certifiedAudioResult(t *testing.T) *script.GenerationResult {
	t.Helper()
	source := filepath.Join(t.TempDir(), "source.m4a")
	if err := os.WriteFile(source, []byte("certified-audio"), 0o644); err != nil {
		t.Fatal(err)
	}
	sourceSHA, err := job.ComputeSHA256(filesystem.NewOS(), source)
	if err != nil {
		t.Fatal(err)
	}
	return &script.GenerationResult{
		AudioMode: "COMBINED_TIMELINE",
		FinalAudio: &script.FinalAudioArtifact{
			AssetID: "audio-1", Path: source, AudioContractVersion: "canonical-audio.v1",
			AudioPlanVersion: "compiled-audio-plan.v1", AudioPlanSHA256: "plan", FinalAudioSHA256: sourceSHA,
			Codec: "aac", Profile: "LC", SampleRate: 48000, Channels: 2, ChannelLayout: "stereo",
			Bitrate: 128000, DurationMS: 1000, FinalMix: true, CopyEligible: true,
		},
	}
}

func findArtifact(artifacts []job.Artifact, kind string) (job.Artifact, bool) {
	for _, artifact := range artifacts {
		if artifact.Kind == kind {
			return artifact, true
		}
	}
	return job.Artifact{}, false
}

// TestFinalAudioDrivePublicationIsOptOutByDefault is Ticket 02's contract: a
// standard script.generate does NOT publish final_audio.m4a to Drive. The
// broker reads this metadata key natively and records the artifact as
// delivery_status=local_only, so no 40 MB staging copy and no outbox event are
// produced either.
func TestFinalAudioDrivePublicationIsOptOutByDefault(t *testing.T) {
	result := certifiedAudioResult(t)
	artifacts, err := PersistGeneratedArtifacts(context.Background(), t.TempDir(), "audio-default-local", result, nil)
	if err != nil {
		t.Fatal(err)
	}
	audio, ok := findArtifact(artifacts, job.ArtifactKindFinalAudio)
	if !ok {
		t.Fatal("final audio artifact missing")
	}
	if got := audio.ArtifactMetadata["drive_publication"]; got != "disabled" {
		t.Fatalf("drive_publication=%v, want disabled (default local-only)", got)
	}
	if audio.Path == "" || audio.SHA256 == "" {
		t.Fatalf("the local artifact must stay fully certified: %+v", audio)
	}
}

// TestFinalAudioDrivePublicationExplicitOptIn keeps the supported escape hatch:
// publish_final_audio_to_drive:true publishes exactly like before.
func TestFinalAudioDrivePublicationExplicitOptIn(t *testing.T) {
	result := certifiedAudioResult(t)
	artifacts, err := PersistGeneratedArtifactsWithOptions(context.Background(), t.TempDir(), "audio-opt-in", result,
		PersistOptions{PublishFinalAudioToDrive: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	audio, ok := findArtifact(artifacts, job.ArtifactKindFinalAudio)
	if !ok {
		t.Fatal("final audio artifact missing")
	}
	if got, stated := audio.ArtifactMetadata["drive_publication"]; stated {
		t.Fatalf("drive_publication=%v, want unset so the historical deferral applies", got)
	}
}

// TestLocalFinalVideoIsLocalOnlyWithoutADriveRequest is Ticket 04's half: a
// joined video with no delivery request is disabled, and no fallback folder is
// invented for it.
func TestLocalFinalVideoIsLocalOnlyWithoutADriveRequest(t *testing.T) {
	source := filepath.Join(t.TempDir(), "final.mp4")
	if err := os.WriteFile(source, []byte("joined-video"), 0o644); err != nil {
		t.Fatal(err)
	}
	result := &script.GenerationResult{Title: "Local only", LocalFinalVideo: &script.LocalFinalVideoArtifact{Path: source, SizeBytes: 12}}
	artifacts, err := PersistGeneratedArtifacts(context.Background(), t.TempDir(), "local-video-disabled", result, nil)
	if err != nil {
		t.Fatal(err)
	}
	video, ok := findArtifact(artifacts, job.ArtifactKindFinalVideo)
	if !ok {
		t.Fatal("final video missing")
	}
	if got := video.ArtifactMetadata["drive_publication"]; got != "disabled" {
		t.Fatalf("drive_publication=%v, want disabled", got)
	}
	if _, hasFolder := video.ArtifactMetadata["resolved_folder_id"]; hasFolder {
		t.Fatalf("a local-only video must not pin a delivery folder: %+v", video.ArtifactMetadata)
	}
}

// TestRemoteFinalVideoWithoutFolderIsNeverDeferredToYoutubeClip is the silent
// fallback regression: the final video must not be deferred into the
// youtube_clip catalog folder when the plan resolved no destination.
func TestRemoteFinalVideoWithoutFolderIsNeverDeferredToYoutubeClip(t *testing.T) {
	source := filepath.Join(t.TempDir(), "master.mp4")
	if err := os.WriteFile(source, []byte("remote-video"), 0o644); err != nil {
		t.Fatal(err)
	}
	result := &script.GenerationResult{
		Title: "No folder",
		RemoteFinalVideo: &script.RemoteFinalVideoArtifact{
			JobID: "job_remote", Path: source, SizeBytes: 12,
		},
	}
	artifacts, err := PersistGeneratedArtifacts(context.Background(), t.TempDir(), "remote-video-disabled", result, nil)
	if err != nil {
		t.Fatal(err)
	}
	video, ok := findArtifact(artifacts, job.ArtifactKindFinalVideo)
	if !ok {
		t.Fatal("final video missing")
	}
	if got := video.ArtifactMetadata["drive_publication"]; got != "disabled" {
		t.Fatalf("drive_publication=%v, want disabled", got)
	}
	if _, hasFolder := video.ArtifactMetadata["resolved_folder_id"]; hasFolder {
		t.Fatalf("no fallback destination may be pinned: %+v", video.ArtifactMetadata)
	}
}

// TestRemoteFinalVideoExplicitOptInStillDefers verifies the escape hatch.
func TestRemoteFinalVideoExplicitOptInStillDefers(t *testing.T) {
	source := filepath.Join(t.TempDir(), "master.mp4")
	if err := os.WriteFile(source, []byte("remote-video"), 0o644); err != nil {
		t.Fatal(err)
	}
	result := &script.GenerationResult{
		Title:            "Opt in",
		RemoteFinalVideo: &script.RemoteFinalVideoArtifact{JobID: "job_remote", Path: source, SizeBytes: 12},
	}
	artifacts, err := PersistGeneratedArtifactsWithOptions(context.Background(), t.TempDir(), "remote-video-opt-in", result,
		PersistOptions{PublishFinalVideoToDrive: true}, nil)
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
}
