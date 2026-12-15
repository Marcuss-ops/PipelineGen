package artifacts

import (
	"testing"

	job "github.com/Marcuss-ops/PipelineGen/internal/kernel/job"
	script "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func TestAttachDeliveryPlacementManifestUsesDeliveredVideoSHA(t *testing.T) {
	artifacts := []job.Artifact{
		{ID: "job:script_json", Kind: job.ArtifactKindScriptJSON},
		{ID: "job:final_audio", Kind: job.ArtifactKindFinalAudio},
		{ID: "job:final_video", Kind: job.ArtifactKindFinalVideo, SHA256: "abc123"},
	}
	result := &script.GenerationResult{DeliveryManifest: map[string]any{
		"schema_version": "v1", "final_video_sha256": "old",
	}}
	got := attachDeliveryPlacementManifest(artifacts, result)
	for _, artifact := range got {
		switch artifact.Kind {
		case job.ArtifactKindFinalVideo, job.ArtifactKindScriptJSON:
			manifest, ok := artifact.ArtifactMetadata["delivery_manifest"].(map[string]any)
			if !ok || manifest["final_video_sha256"] != "abc123" {
				t.Fatalf("%s delivery_manifest = %#v, want final_video_sha256=abc123", artifact.Kind, artifact.ArtifactMetadata)
			}
		default:
			if _, exists := artifact.ArtifactMetadata["delivery_manifest"]; exists {
				t.Fatalf("%s must not carry the delivery manifest", artifact.Kind)
			}
		}
	}
}
