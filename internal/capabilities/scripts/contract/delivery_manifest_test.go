package contract

import (
	"testing"
)

func TestDeliveryPlacementManifestBindsNarrationAndRenderVariants(t *testing.T) {
	result := &GenerateResult{
		AudioOutput: AudioOutput{FinalAudio: &FinalAudioReference{PlanSHA256: "plan-sha", FinalAudioSHA256: "master-sha"}},
		Scenes: []Scene{{
			ID:   "scene-1",
			Clip: &ClipReference{ID: "clip-1", SourceID: "yt_source"},
			Voiceover: map[Language]AudioReference{
				"it": {
					ID: "tts-1", Duration: 2.5,
					SynthesisFingerprint: "fp", ArtifactSHA256: "tts-sha",
					Provider: "edge-tts", Voice: "it-IT-GiuseppeMultilingualNeural",
					Pitch: "-12Hz", Rate: "+10%",
				},
			},
		}},
		LocalizedRenders: []LocalizedRenderResult{{
			SceneID: "scene-1", Language: "it", ClipID: "clip-1",
			PlacementIndex: 1, SourceInUS: 10_000_000, SourceOutUS: 55_000_000,
			AssetID: "render-b", SHA256: "render-sha", DurationMS: 45_000,
			VariantKey: "scene/1/clip/1/in/10000/out/55000",
		}},
	}
	manifest := result.DeliveryPlacementManifest("video-sha")
	if manifest["schema_version"] != DeliveryPlacementManifestSchemaVersion {
		t.Fatalf("schema_version = %v", manifest["schema_version"])
	}
	narrated, ok := manifest["narrated_placements"].([]map[string]any)
	if !ok || len(narrated) != 1 {
		t.Fatalf("narrated_placements = %#v", manifest["narrated_placements"])
	}
	entry := narrated[0]
	for key, want := range map[string]any{
		"scene_id": "scene-1", "segment_id": "scene-1", "asset_id": "tts-1",
		"provider": "edge-tts", "voice": "it-IT-GiuseppeMultilingualNeural",
		"pitch": "-12Hz", "rate": "+10%", "synthesis_fingerprint": "fp",
		"artifact_sha256": "tts-sha", "duration_ms": int64(2500),
		"plan_sha256": "plan-sha", "master_audio_sha256": "master-sha",
		"final_video_sha256": "video-sha",
	} {
		if entry[key] != want {
			t.Fatalf("narrated[%s] = %v, want %v", key, entry[key], want)
		}
	}
	renders, ok := manifest["render_placements"].([]map[string]any)
	if !ok || len(renders) != 1 {
		t.Fatalf("render_placements = %#v", manifest["render_placements"])
	}
	render := renders[0]
	for key, want := range map[string]any{
		"source_asset_id": "yt_source", "render_artifact_id": "render-b",
		"render_sha256": "render-sha", "placement_index": 1,
		"source_in_us": int64(10_000_000), "source_out_us": int64(55_000_000),
		"language": "it",
	} {
		if render[key] != want {
			t.Fatalf("render[%s] = %v, want %v", key, render[key], want)
		}
	}
}
