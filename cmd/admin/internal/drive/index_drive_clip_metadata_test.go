package drive

import "testing"

// Ticket asset-semantic-hardening/02: the manifest is editorial, not an
// authority for byte identity, size, duration or video facts. A reserved key
// must be skipped so the value just measured by the ingest survives.
func TestIsReservedAssetMetadataProtectsMeasuredFacts(t *testing.T) {
	reserved := []string{
		"size_bytes", "drive_bytes", "content_hash", "binary_sha256", "sha256",
		"duration_ms", "duration_us", "duration_source", "video_duration_mismatch",
		"mime_type", "drive_file_id", "local_path",
		"video_codec", "video_profile", "video_extradata_sha256",
		"SIZE_BYTES", " Video_Codec ",
	}
	for _, key := range reserved {
		if !isReservedAssetMetadata(key) {
			t.Errorf("key %q must be reserved", key)
		}
	}
	editorial := []string{
		"title", "description", "subject", "visual_summary",
		"timeline_json", "hook", "audio_policy", "sound_design_plan",
		"content_type",
	}
	for _, key := range editorial {
		if isReservedAssetMetadata(key) {
			t.Errorf("editorial key %q must remain writable", key)
		}
	}
	if !isReservedAssetMetadata("  ") {
		t.Error("an empty key must be reserved")
	}
}
