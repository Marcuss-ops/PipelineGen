package local

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	assetfinalizer "github.com/Marcuss-ops/PipelineGen/internal/capabilities/assets/finalizer"
	appjobs "github.com/Marcuss-ops/PipelineGen/internal/capabilities/jobs"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/remote"
	artifactstore "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/adapters/processor/artifacts"
	job "github.com/Marcuss-ops/PipelineGen/internal/kernel/job"
	script "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	"go.uber.org/zap"
)

// writeCertifiedFile writes payload and returns its path, size and sha256.
func writeCertifiedFile(t *testing.T, dir, name, payload string) (string, int64, string) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(payload), 0o644); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(payload))
	return path, int64(len(payload)), hex.EncodeToString(sum[:])
}

// TestZeroRuntimeDriveBudget is Ticket 07's architectural guard: a complete
// standard script.generate job (script.json + final_audio + final_video, none
// of them explicitly asking for Drive) goes through the FINALIZE spine with
// ZERO calls to the Drive publisher. Any future producer that reintroduces an
// unconditional upload fails here instead of in production.
func TestZeroRuntimeDriveBudget(t *testing.T) {
	dir := t.TempDir()
	tempRoot := t.TempDir()
	jobID := "job-zero-drive"

	audioPath, audioSize, audioSHA := writeCertifiedFile(t, dir, "source.m4a", "certified-audio")
	videoPath, videoSize, videoSHA := writeCertifiedFile(t, dir, "master.mp4", "final-video")

	result := &script.GenerationResult{
		Title: "Zero Drive", AudioMode: "COMBINED_TIMELINE",
		FinalAudio: &script.FinalAudioArtifact{
			AssetID: "audio-1", Path: audioPath, SizeBytes: audioSize,
			AudioContractVersion: "canonical-audio.v1", AudioPlanVersion: "compiled-audio-plan.v1",
			AudioPlanSHA256: "plan", FinalAudioSHA256: audioSHA,
			Codec: "aac", Profile: "LC", SampleRate: 48000, Channels: 2, ChannelLayout: "stereo",
			Bitrate: 128000, DurationMS: 1000, FinalMix: true, CopyEligible: true,
		},
		RemoteFinalVideo: &script.RemoteFinalVideoArtifact{
			JobID: "remote-1", Path: videoPath, SizeBytes: videoSize, SHA256: videoSHA,
			ArtifactURL: "https://master.example/artifact.mp4",
		},
	}
	// Resolve the options exactly like every generation handler does: an
	// omitted legacy skip flag means script.json stays local.
	persisted, err := artifactstore.PersistGeneratedArtifactsWithOptions(context.Background(), tempRoot, jobID, result,
		artifactstore.PersistOptionsFromFlags(nil, false, false, script.DeliverySpec{}), nil)
	if err != nil {
		t.Fatalf("persist artifacts: %v", err)
	}
	if len(persisted) != 3 {
		t.Fatalf("artifacts = %d, want script_json + final_audio + final_video", len(persisted))
	}

	staged := make(remote.StagedArtifacts, 0, len(persisted))
	for _, artifact := range persisted {
		destination := "script"
		switch artifact.Kind {
		case job.ArtifactKindFinalAudio:
			destination = "voiceover"
		case job.ArtifactKindFinalVideo:
			destination = "youtube_clip"
		}
		staged = append(staged, &remote.StagedArtifactReference{
			ArtifactID: artifact.ID, Destination: destination,
			SHA256: artifact.SHA256, Path: artifact.Path, Filename: artifact.Filename,
			MIMEType: artifact.MIMEType, SizeBytes: artifact.SizeBytes, Required: artifact.Required,
			DriveGroup: jobID, DriveLanguage: artifact.DriveLanguage,
			ArtifactMetadata: artifact.ArtifactMetadata,
		})
	}
	stagedBytes, err := json.Marshal(staged)
	if err != nil {
		t.Fatal(err)
	}

	publisher := &failPublisher{failOn: 1}
	fin := &stubJobFinalizer{}
	broker := &Broker{
		jobs: &stubJobStore{job: &job.Job{
			ID: jobID, Type: job.TypeScriptGenerate, WorkerID: "w-1", LeaseID: "lease-1",
			Revision: 1, RetryCount: 0,
		}},
		finalizer:   fin,
		preparation: assetfinalizer.NewArtifactPreparation(publisher, nil),
		log:         zap.NewNop(),
	}
	if _, err := broker.CompleteWithArtifacts(context.Background(), appjobs.CompleteWithArtifactsCommand{
		WorkerID: "w-1", LeaseID: "lease-1", JobID: jobID, ExpectedRevision: 1,
		StagedArtifacts: stagedBytes,
	}); err != nil {
		t.Fatalf("CompleteWithArtifacts: %v", err)
	}
	if got := publisher.callCount(); got != 0 {
		t.Fatalf("Drive publication calls = %d, want 0 (Zero Runtime Drive Budget)", got)
	}
	if fin.calls != 1 {
		t.Fatalf("finalize calls = %d, want 1", fin.calls)
	}
	for _, artifact := range fin.lastArtifacts {
		if artifact.ArtifactMetadata["delivery_status"] != "local_only" {
			t.Fatalf("artifact %s delivery_status = %v, want local_only", artifact.ArtifactID, artifact.ArtifactMetadata["delivery_status"])
		}
	}
	// Sanity: the persisted script.json still exists locally for /full and the
	// artifact manifest (we never deleted a required artifact).
	if _, err := os.Stat(filepath.Join(workspaceOutputDirForTest(tempRoot, jobID), "script.json")); err != nil {
		t.Fatalf("script.json must stay local: %v", err)
	}
}

func workspaceOutputDirForTest(tempRoot, jobID string) string {
	return filepath.Join(tempRoot, "pipelinegen", "jobs", jobID, "output")
}
