package contract

import (
	"encoding/json"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
)

// DeliveryPlacementManifestSchemaVersion versions the per-placement block the
// delivery manifest carries beside the final video. It makes the manifest
// self-describing and keeps future field additions backward compatible.
const DeliveryPlacementManifestSchemaVersion = "pipelinegen.delivery-placements.v1"

// FinalVideoSHA256 returns the certified digest of the delivered final video
// when the capability result already carries it (remote receipt or local join).
// The artifact persister overwrites it with the hash it computes on the bytes.
func (r *GenerateResult) FinalVideoSHA256() string {
	if r == nil {
		return ""
	}
	if r.RemoteFinalJob != nil {
		if sha := strings.ToLower(strings.TrimSpace(r.RemoteFinalJob.SHA256)); sha != "" {
			return sha
		}
	}
	if r.LocalFinalVideo != nil {
		return strings.ToLower(strings.TrimSpace(r.LocalFinalVideo.SHA256))
	}
	return ""
}

// DeliveryPlacementManifest builds the per-placement certification block for
// the final-job delivery manifest. Narrated placements bind the resolved voice
// profile and TTS bytes; render placements bind the source asset to the exact
// render variant (asset id + SHA-256) and source window. finalVideoSHA256 is
// filled by the artifact persister when it knows the delivered bytes; an empty
// value here keeps the manifest honest about a not-yet-computed digest.
func (r *GenerateResult) DeliveryPlacementManifest(finalVideoSHA256 string) map[string]any {
	if r == nil {
		return nil
	}
	planSHA, masterSHA := "", ""
	if r.FinalAudio != nil {
		planSHA = strings.TrimSpace(r.FinalAudio.PlanSHA256)
		masterSHA = strings.TrimSpace(r.FinalAudio.FinalAudioSHA256)
	}
	videoSHA := strings.ToLower(strings.TrimSpace(finalVideoSHA256))

	narrated := make([]map[string]any, 0)
	for _, scene := range r.Scenes {
		if len(scene.Voiceover) == 0 {
			continue
		}
		segmentID := strings.TrimSpace(scene.ID)
		if scene.VidRush != nil && strings.TrimSpace(scene.VidRush.SegmentID) != "" {
			segmentID = strings.TrimSpace(scene.VidRush.SegmentID)
		}
		languages := make([]string, 0, len(scene.Voiceover))
		for lang := range scene.Voiceover {
			languages = append(languages, string(lang))
		}
		sort.Strings(languages)
		for _, lang := range languages {
			ref := scene.Voiceover[Language(lang)]
			durationMS := int64(0)
			if ref.Duration > 0 {
				durationMS = int64(ref.Duration*1000 + 0.5)
			}
			narrated = append(narrated, map[string]any{
				"language":              lang,
				"scene_id":              scene.ID,
				"segment_id":            segmentID,
				"asset_id":              strings.TrimSpace(ref.ID),
				"provider":              strings.TrimSpace(ref.Provider),
				"voice":                 strings.TrimSpace(ref.Voice),
				"pitch":                 strings.TrimSpace(ref.Pitch),
				"rate":                  strings.TrimSpace(ref.Rate),
				"synthesis_fingerprint": strings.TrimSpace(ref.SynthesisFingerprint),
				"artifact_sha256":       strings.ToLower(strings.TrimSpace(ref.ArtifactSHA256)),
				"duration_ms":           durationMS,
				"plan_sha256":           planSHA,
				"master_audio_sha256":   masterSHA,
				"final_video_sha256":    videoSHA,
			})
		}
	}

	sourceAssets := sourceAssetIDsByScene(r.Scenes)
	renders := make([]map[string]any, 0, len(r.LocalizedRenders))
	for _, rendered := range r.LocalizedRenders {
		placementID := strings.TrimSpace(rendered.VariantKey)
		if placementID == "" {
			placementID = placementIdent(rendered)
		}
		sourceAssetID := sourceAssets[rendered.SceneID+"\x00"+rendered.ClipID]
		if sourceAssetID == "" {
			sourceAssetID = strings.TrimSpace(rendered.ClipID)
		}
		renders = append(renders, map[string]any{
			"placement_id":       placementID,
			"scene_id":           rendered.SceneID,
			"clip_id":            rendered.ClipID,
			"placement_index":    rendered.PlacementIndex,
			"language":           string(rendered.Language),
			"source_asset_id":    sourceAssetID,
			"source_in_ms":       rendered.SourceInUS / 1000,
			"source_out_ms":      rendered.SourceOutUS / 1000,
			"source_in_us":       rendered.SourceInUS,
			"source_out_us":      rendered.SourceOutUS,
			"render_job_id":      strings.TrimSpace(rendered.RenderJobID),
			"render_artifact_id": strings.TrimSpace(rendered.AssetID),
			"render_asset_id":    strings.TrimSpace(rendered.AssetID),
			"render_sha256":      strings.ToLower(strings.TrimSpace(rendered.SHA256)),
			"render_duration_ms": rendered.DurationMS,
			"render_variant_key": strings.TrimSpace(rendered.VariantKey),
		})
	}

	uniqueProfiles := uniqueNarratedVoiceProfiles(narrated)
	audioSeconds := float64(r.finalAudioDurationUS()) / 1_000_000
	videoSeconds := float64(r.finalVideoDurationUS()) / 1_000_000
	fps := 24.0
	if r.LocalFinalVideo != nil && r.LocalFinalVideo.FPS > 0 {
		fps = float64(r.LocalFinalVideo.FPS)
	}
	avDeltaFrames := int64(math.Round((videoSeconds - audioSeconds) * fps))
	originalClipsSeconds := 0.0
	for _, rendered := range r.LocalizedRenders {
		if rendered.SourceOutUS > rendered.SourceInUS {
			originalClipsSeconds += float64(rendered.SourceOutUS-rendered.SourceInUS) / 1_000_000
		}
	}
	epilogueTTSPath := 0.0
	for _, placement := range narrated {
		segmentID, _ := placement["segment_id"].(string)
		sceneID, _ := placement["scene_id"].(string)
		lower := strings.ToLower(segmentID + " " + sceneID)
		if !strings.Contains(lower, "epilog") && !strings.Contains(lower, "epilogue") && !strings.Contains(lower, "outro") {
			continue
		}
		switch duration := placement["duration_ms"].(type) {
		case int64:
			epilogueTTSPath += float64(duration) / 1000
		case int:
			epilogueTTSPath += float64(duration) / 1000
		case float64:
			epilogueTTSPath += duration / 1000
		}
	}
	manifest := map[string]any{
		"schema_version":             DeliveryPlacementManifestSchemaVersion,
		"audio_plan_sha256":          planSHA,
		"master_audio_sha256":        masterSHA,
		"final_video_sha256":         videoSHA,
		"final_mp4_sha256":           videoSHA,
		"narrated_placements":        narrated,
		"render_placements":          renders,
		"duration_video_s":           math.Round(videoSeconds*1000) / 1000,
		"duration_audio_s":           math.Round(audioSeconds*1000) / 1000,
		"av_delta_frames":            avDeltaFrames,
		"original_clips_s":           math.Round(originalClipsSeconds*1000) / 1000,
		"epilogue_tts_s":             math.Round(epilogueTTSPath*1000) / 1000,
		"unique_voice_profiles":      uniqueProfiles,
		"unique_voice_profile_count": len(uniqueProfiles),
	}
	SealDeliveryPlacementManifest(manifest)
	return manifest
}

// SealDeliveryPlacementManifest binds the manifest bytes with a deterministic
// digest over canonical JSON without the manifest_sha256 key itself.
func SealDeliveryPlacementManifest(manifest map[string]any) string {
	if manifest == nil {
		return ""
	}
	delete(manifest, "manifest_sha256")
	raw, err := json.Marshal(manifest)
	if err != nil {
		return ""
	}
	sum := digest.SHA256String(string(raw))
	manifest["manifest_sha256"] = sum
	return sum
}

func (r *GenerateResult) SealDeliveryManifest(manifest map[string]any) string {
	return SealDeliveryPlacementManifest(manifest)
}

func (r *GenerateResult) finalAudioDurationUS() int64 {
	if r == nil || r.FinalAudio == nil {
		return 0
	}
	if r.FinalAudio.DurationUS > 0 {
		return r.FinalAudio.DurationUS
	}
	return r.FinalAudio.DurationMS * 1000
}

func (r *GenerateResult) finalVideoDurationUS() int64 {
	if r == nil {
		return 0
	}
	if r.LocalFinalVideo != nil && r.LocalFinalVideo.DurationUS > 0 {
		return r.LocalFinalVideo.DurationUS
	}
	if r.CanonicalTimeline != nil && r.CanonicalTimeline.DurationUS > 0 {
		return r.CanonicalTimeline.DurationUS
	}
	return r.finalAudioDurationUS()
}

func uniqueNarratedVoiceProfiles(narrated []map[string]any) []string {
	seen := map[string]struct{}{}
	profiles := make([]string, 0, 1)
	for _, placement := range narrated {
		parts := make([]string, 0, 4)
		for _, key := range []string{"provider", "voice", "pitch", "rate"} {
			value, _ := placement[key].(string)
			parts = append(parts, strings.TrimSpace(value))
		}
		if strings.TrimSpace(strings.Join(parts, "")) == "" {
			if fp, _ := placement["synthesis_fingerprint"].(string); strings.TrimSpace(fp) != "" {
				parts = []string{strings.TrimSpace(fp)}
			}
		}
		profile := strings.Join(parts, "|")
		if profile == "||||" || strings.Trim(profile, "|") == "" {
			continue
		}
		if _, ok := seen[profile]; ok {
			continue
		}
		seen[profile] = struct{}{}
		profiles = append(profiles, profile)
	}
	sort.Strings(profiles)
	return profiles
}

func placementIdent(rendered LocalizedRenderResult) string {
	return strings.Join([]string{
		strings.TrimSpace(rendered.SceneID),
		strings.TrimSpace(rendered.ClipID),
		strconv.Itoa(rendered.PlacementIndex),
		strconv.FormatInt(rendered.SourceInUS, 10),
		strconv.FormatInt(rendered.SourceOutUS, 10),
		string(rendered.Language),
	}, "/")
}

// sourceAssetIDsByScene maps (scene_id, clip_id) to the source catalog asset
// identity (SourceID when present, otherwise the clip's own id).
func sourceAssetIDsByScene(scenes []Scene) map[string]string {
	out := make(map[string]string)
	for _, scene := range scenes {
		clips := scene.Clips
		if len(clips) == 0 && scene.Clip != nil {
			clips = []*ClipReference{scene.Clip}
		}
		for _, clip := range clips {
			if clip == nil {
				continue
			}
			source := strings.TrimSpace(clip.SourceID)
			if source == "" {
				source = strings.TrimSpace(clip.ID)
			}
			if source != "" {
				out[scene.ID+"\x00"+clip.ID] = source
			}
		}
	}
	return out
}
