package asset

import (
	"encoding/json"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
)

// ── Typed accessors (domain-level properties stored in Metadata) ────

func (m *Asset) ExternalURL() string      { return m.SourceURL }
func (m *Asset) SetExternalURL(v string)  { m.SourceURL = v }
func (m *Asset) DriveFileID() string      { return m.GetMetadataString("drive_file_id") }
func (m *Asset) SetDriveFileID(v string)  { m.SetMetadataString("drive_file_id", v) }
func (m *Asset) DriveLink() string        { return m.GetMetadataString("drive_link") }
func (m *Asset) SetDriveLink(v string)    { m.SetMetadataString("drive_link", v) }
func (m *Asset) DownloadLink() string     { return m.GetMetadataString("download_link") }
func (m *Asset) SetDownloadLink(v string) { m.SetMetadataString("download_link", v) }
func (m *Asset) LocalPath() string        { return m.GetMetadataString("local_path") }
func (m *Asset) SetLocalPath(v string)    { m.SetMetadataString("local_path", v) }

// ── Video contract provenance accessors ─────────────────────────────────
// cliprender writes these bare keys on a certified rendition; consumers read
// them through this typed surface so the key alphabet has one owner
// (internal/kernel/asset) and no caller re-declares the literal.
func (m *Asset) Origin() string              { return m.GetMetadataString("origin") }
func (m *Asset) SetOrigin(v string)          { m.SetMetadataString("origin", v) }
func (m *Asset) VideoContractID() string     { return m.GetMetadataString("video_contract_id") }
func (m *Asset) SetVideoContractID(v string) { m.SetMetadataString("video_contract_id", v) }
func (m *Asset) VideoProbe() string          { return m.GetMetadataString("video_probe") }
func (m *Asset) SetVideoProbe(v string)      { m.SetMetadataString("video_probe", v) }

// ── Delivery/index state accessors ──────────────────────────────────────
// The YouTube delivery barrier reads these two bare keys; the typed surface
// keeps the key alphabet owned by internal/kernel/asset.
func (m *Asset) DeliveryStatus() string     { return m.GetMetadataString("delivery_status") }
func (m *Asset) SetDeliveryStatus(v string) { m.SetMetadataString("delivery_status", v) }
func (m *Asset) IndexState() string         { return m.GetMetadataString("index_state") }
func (m *Asset) SetIndexState(v string)     { m.SetMetadataString("index_state", v) }

// DEMOLISHED 2026-10-24 (contract phase of migration 229/281): the
// `content_sha256` compatibility bucket is gone. It held a mix of MD5
// digests and SHA-256 digests and was "never a decision input"; every
// surviving caller was cut to the typed accessors below:
//
//	ContentHash()     → canonical content_sha256 (byte identity, always SHA-256)
//	BinarySHA256()    → binary_sha256 projection of content_sha256
//	DriveMD5()        → google_drive_md5 (Drive provider receipt only, NOT identity)
//
// The metadata key "legacy_file_md5" is unreadable by design; migration 281
// moved every valid value to "content_hash" and removed the rest.

// ContentHash returns the canonical content SHA-256 identity (key "content_hash"
// and/or "content_sha256"). This is the primary byte-identity hash: two
// logical assets with identical bytes share ONE content hash (CAS invariant).
func (m *Asset) ContentHash() string     { return m.GetMetadataString("content_hash") }
func (m *Asset) SetContentHash(v string) { m.SetMetadataString("content_hash", v) }

// BinarySHA256 returns the binary SHA-256 projection of the content identity.
// It reads the dedicated "binary_sha256" key first; if absent, it falls back
// to ContentHash() (which is always SHA-256 when known). This is the accessor
// callers should use when they need canonical byte identity.
func (m *Asset) BinarySHA256() string {
	if v := m.GetMetadataString("binary_sha256"); v != "" {
		return v
	}
	// Fall back to content_hash (canonical content_sha256), which is always
	// a 64-hex SHA-256 when known.
	return m.ContentHash()
}

// DriveMD5 returns the Google Drive provider MD5 checksum (key
// "google_drive_md5"). This is a provider receipt ONLY — never used for
// identity or deduplication. Empty when the asset was not uploaded via
// Google Drive or when the receipt was not recorded.
func (m *Asset) DriveMD5() string { return m.GetMetadataString("google_drive_md5") }

// SetDriveMD5 records the Google Drive provider MD5 receipt (key
// "google_drive_md5"). Provider receipts belong here, never in the content
// hash slot: the media-identity gate exists because a Drive receipt and a
// byte identity once disagreed inside one field.
func (m *Asset) SetDriveMD5(v string) { m.SetMetadataString("google_drive_md5", v) }

// ── Content address resolution (media-identity SSOT) ─────────────────────

// ResolveContentAddress returns the first candidate that IS a canonical
// content address (a 64-hex SHA-256), lower-cased, or "" when none is.
//
// This is the string-level half of [Asset.ContentAddress], and it exists so a
// caller holding loose fields (a DTO, a projection row, a legacy record)
// resolves them by the SAME rule instead of hand-rolling an
// `if hash != "" { ... }` seam — six hand-rolled copies of one comparison is
// how "the content address" drifts into "whatever digest was in scope".
//
// Candidates must be passed in canonical precedence order; a legacy digest
// belongs LAST so it stays a migration-window fallback rather than a source of
// truth. A candidate that is not 64-hex (an MD5, an asset id, a URL) is
// skipped — never promoted, never truncated, never re-hashed.
//
// Case handling: the persisted content columns are compared
// case-insensitively by the media registry's own validator
// (mediaregistry.IsSHA256Hex / ValidateContentSHA256, which use hex decoding),
// so an upper-case digest read back from storage is the same address and is
// normalised to lower case here — the same normalisation asset.Ref.Canonical
// applies, for the same reason (one digest must not travel as two addresses).
// This is deliberately NOT the same question as digest.IsCanonicalSHA256, which
// answers the stricter boundary question "is this caller-supplied string in the
// exact wire form this tree writes?" and REJECTS rather than normalises.
func ResolveContentAddress(candidates ...string) string {
	for _, candidate := range candidates {
		trimmed := strings.TrimSpace(candidate)
		if digest.IsSHA256(trimmed) {
			return strings.ToLower(trimmed)
		}
	}
	return ""
}

// ContentAddress returns the canonical content address (the 64-hex SHA-256 of
// the bytes) of this asset, or "" when it is UNKNOWN.
//
// Precedence follows the canonical meaning of each hash surface, owned by
// capabilities/mediaregistry/hashes.go and applied here to the asset's own
// fields:
//
//	binary_sha256   — the dedicated byte-identity projection (always SHA-256)
//	content_hash    — the canonical metadata spelling of the content address
//
// The demolished "legacy_file_md5" bucket is gone (contract phase, migration
// 281): its valid values were promoted into "content_hash" and the rest were
// removed. An MD5-shaped value is NEVER promoted. An MD5 is not a content
// address, so admitting one makes two different payloads look identical — the
// exact conflation that asset_id-is-what / sha256-is-which-bytes /
// md5-decides-nothing exists to remove. No location field is consulted
// either: an address must never be derived from a Drive file id, a URL, or a
// path.
func (m *Asset) ContentAddress() string {
	if m == nil {
		return ""
	}
	return ResolveContentAddress(
		m.GetMetadataString("binary_sha256"),
		m.GetMetadataString("content_hash"),
	)
}

func (m *Asset) FolderID() string           { return m.GetMetadataString("folder_id") }
func (m *Asset) SetFolderID(v string)       { m.SetMetadataString("folder_id", v) }
func (m *Asset) FolderPath() string         { return m.GetMetadataString("folder_path") }
func (m *Asset) SetFolderPath(v string)     { m.SetMetadataString("folder_path", v) }
func (m *Asset) ParentFolderID() string     { return m.GetMetadataString("parent_folder_id") }
func (m *Asset) SetParentFolderID(v string) { m.SetMetadataString("parent_folder_id", v) }
func (m *Asset) Depth() int                 { return m.GetMetadataInt("depth") }
func (m *Asset) SetDepth(v int)             { m.SetMetadataInt("depth", v) }

func (m *Asset) IsFolder() bool {
	if m.Metadata == nil {
		return false
	}
	v, ok := m.Metadata["is_folder"]
	if !ok {
		return false
	}
	b, _ := v.(bool)
	return b
}

func (m *Asset) SetIsFolder(v bool) {
	if m.Metadata == nil {
		m.Metadata = make(map[string]any)
	}
	m.Metadata["is_folder"] = v
}

func (m *Asset) ChildCount() int       { return m.GetMetadataInt("child_count") }
func (m *Asset) SceneType() string     { return m.GetMetadataString("scene_type") }
func (m *Asset) SetSceneType(v string) { m.SetMetadataString("scene_type", v) }

func (m *Asset) QualityScore() float64 {
	if m.Metadata == nil {
		return 0
	}
	v, ok := m.Metadata["quality_score"]
	if !ok {
		return 0
	}
	switch val := v.(type) {
	case float64:
		return val
	case json.Number:
		f, _ := val.Float64()
		return f
	default:
		return 0
	}
}

func (m *Asset) SetQualityScore(v float64) {
	if m.Metadata == nil {
		m.Metadata = make(map[string]any)
	}
	m.Metadata["quality_score"] = v
}

func (m *Asset) ReuseCount() int        { return m.GetMetadataInt("reuse_count") }
func (m *Asset) SetReuseCount(v int)    { m.SetMetadataInt("reuse_count", v) }
func (m *Asset) LastUsedAt() string     { return m.GetMetadataString("last_used_at") }
func (m *Asset) SetLastUsedAt(v string) { m.SetMetadataString("last_used_at", v) }

func (m *Asset) PHash() string                   { return m.GetMetadataString("phash") }
func (m *Asset) SetPHash(v string)               { m.SetMetadataString("phash", v) }
func (m *Asset) EmbeddingJSON() string           { return m.GetMetadataString("embedding_json") }
func (m *Asset) SetEmbeddingJSON(v string)       { m.SetMetadataString("embedding_json", v) }
func (m *Asset) VisualEmbedding() string         { return m.GetMetadataString("visual_embedding") }
func (m *Asset) SetVisualEmbedding(v string)     { m.SetMetadataString("visual_embedding", v) }
func (m *Asset) TranscriptEmbedding() string     { return m.GetMetadataString("transcript_embedding") }
func (m *Asset) SetTranscriptEmbedding(v string) { m.SetMetadataString("transcript_embedding", v) }
func (m *Asset) VisualEmbeddingJSON() string     { return m.GetMetadataString("visual_embedding_json") }
func (m *Asset) SetVisualEmbeddingJSON(v string) { m.SetMetadataString("visual_embedding_json", v) } // setMetadataSlice/setMetadataBool/setMetadataFloat are nil-safe
// setters shared by the typed accessors below. Setters assign the raw
// typed value so the storage key alphabet is unchanged (godlike/07
// migration-window discipline: no data backfill required).
func setMetadataSlice(m *Asset, key string, v []string) {
	if m.Metadata == nil {
		m.Metadata = make(map[string]any)
	}
	m.Metadata[key] = v
}

func setMetadataBool(m *Asset, key string, v bool) {
	if m.Metadata == nil {
		m.Metadata = make(map[string]any)
	}
	m.Metadata[key] = v
}

func setMetadataFloat(m *Asset, key string, v float64) {
	if m.Metadata == nil {
		m.Metadata = make(map[string]any)
	}
	m.Metadata[key] = v
}

// ── YouTube metadata accessors ───────────────────────────────────────────
// Bare-key migration window (godlike/07): youtube-layer call sites MUST use
// these typed accessors instead of GetMetadataString("youtube_*") literals
// so the archcheck percheck_metadata_registry bare-key-residue bucket stays
// empty for the youtube/autotag surface. Storage keys are unchanged.

func (m *Asset) YouTubeTitle() string           { return m.GetMetadataString("youtube_title") }
func (m *Asset) SetYouTubeTitle(v string)       { m.SetMetadataString("youtube_title", v) }
func (m *Asset) YouTubeDescription() string     { return m.GetMetadataString("youtube_description") }
func (m *Asset) SetYouTubeDescription(v string) { m.SetMetadataString("youtube_description", v) }
func (m *Asset) YouTubeLanguage() string        { return m.GetMetadataString("youtube_language") }
func (m *Asset) SetYouTubeLanguage(v string)    { m.SetMetadataString("youtube_language", v) }
func (m *Asset) YouTubeUploader() string        { return m.GetMetadataString("youtube_uploader") }
func (m *Asset) SetYouTubeUploader(v string)    { m.SetMetadataString("youtube_uploader", v) }
func (m *Asset) YouTubeUploadDate() string      { return m.GetMetadataString("youtube_upload_date") }
func (m *Asset) SetYouTubeUploadDate(v string)  { m.SetMetadataString("youtube_upload_date", v) }
func (m *Asset) YouTubeViewCount() string       { return m.GetMetadataString("youtube_view_count") }
func (m *Asset) SetYouTubeViewCount(v string)   { m.SetMetadataString("youtube_view_count", v) }
func (m *Asset) YouTubeDuration() string        { return m.GetMetadataString("youtube_duration") }
func (m *Asset) SetYouTubeDuration(v string)    { m.SetMetadataString("youtube_duration", v) }
func (m *Asset) YouTubeVideoID() string         { return m.GetMetadataString("youtube_video_id") }
func (m *Asset) SetYouTubeVideoID(v string)     { m.SetMetadataString("youtube_video_id", v) }
func (m *Asset) YouTubeURL() string             { return m.GetMetadataString("youtube_url") }
func (m *Asset) SetYouTubeURL(v string)         { m.SetMetadataString("youtube_url", v) }
func (m *Asset) YouTubeCategories() string      { return m.GetMetadataString("youtube_categories") }
func (m *Asset) SetYouTubeCategories(v string)  { m.SetMetadataString("youtube_categories", v) }
func (m *Asset) YouTubeTags() []string          { return MetadataStringSlice(m.Metadata, "youtube_tags") }
func (m *Asset) SetYouTubeTags(v []string)      { setMetadataSlice(m, "youtube_tags", v) }
func (m *Asset) YouTubeChapters() string        { return m.GetMetadataString("youtube_chapters") }
func (m *Asset) SetYouTubeChapters(v string)    { m.SetMetadataString("youtube_chapters", v) }
func (m *Asset) YouTubeThumbnail() string       { return m.GetMetadataString("youtube_thumbnail") }
func (m *Asset) SetYouTubeThumbnail(v string)   { m.SetMetadataString("youtube_thumbnail", v) }

// ── Semantic enrichment accessors ────────────────────────────────────────

func (m *Asset) ClipSummary() string          { return m.GetMetadataString("clip_summary") }
func (m *Asset) SetClipSummary(v string)      { m.SetMetadataString("clip_summary", v) }
func (m *Asset) Hook() string                 { return m.GetMetadataString("hook") }
func (m *Asset) SetHook(v string)             { m.SetMetadataString("hook", v) }
func (m *Asset) CleanTitle() string           { return m.GetMetadataString("clean_title") }
func (m *Asset) SetCleanTitle(v string)       { m.SetMetadataString("clean_title", v) }
func (m *Asset) ShortTitle() string           { return m.GetMetadataString("short_title") }
func (m *Asset) SetShortTitle(v string)       { m.SetMetadataString("short_title", v) }
func (m *Asset) EmbeddingText() string        { return m.GetMetadataString("embedding_text") }
func (m *Asset) SetEmbeddingText(v string)    { m.SetMetadataString("embedding_text", v) }
func (m *Asset) CleanTranscript() string      { return m.GetMetadataString("clean_transcript") }
func (m *Asset) SetCleanTranscript(v string)  { m.SetMetadataString("clean_transcript", v) }
func (m *Asset) RawTranscript() string        { return m.GetMetadataString("raw_transcript") }
func (m *Asset) SetRawTranscript(v string)    { m.SetMetadataString("raw_transcript", v) }
func (m *Asset) SearchVisibility() string     { return m.GetMetadataString("search_visibility") }
func (m *Asset) SetSearchVisibility(v string) { m.SetMetadataString("search_visibility", v) }
func (m *Asset) QualityTier() string          { return m.GetMetadataString("quality_tier") }
func (m *Asset) SetQualityTier(v string)      { m.SetMetadataString("quality_tier", v) }
func (m *Asset) Language() string             { return m.GetMetadataString("language") }
func (m *Asset) SetLanguage(v string)         { m.SetMetadataString("language", v) }
func (m *Asset) OriginalLanguage() string     { return m.GetMetadataString("original_language") }
func (m *Asset) SetOriginalLanguage(v string) { m.SetMetadataString("original_language", v) }
func (m *Asset) Topics() []string             { return MetadataStringSlice(m.Metadata, "topics") }
func (m *Asset) SetTopics(v []string)         { setMetadataSlice(m, "topics", v) }
func (m *Asset) Speakers() []string           { return MetadataStringSlice(m.Metadata, "speakers") }
func (m *Asset) SetSpeakers(v []string)       { setMetadataSlice(m, "speakers", v) }
func (m *Asset) MentionedPeople() []string {
	return MetadataStringSlice(m.Metadata, "mentioned_people")
}
func (m *Asset) SetMentionedPeople(v []string) { setMetadataSlice(m, "mentioned_people", v) }
func (m *Asset) People() []string              { return MetadataStringSlice(m.Metadata, "people") }
func (m *Asset) SetPeople(v []string)          { setMetadataSlice(m, "people", v) }
func (m *Asset) SourceTags() []string          { return MetadataStringSlice(m.Metadata, "source_tags") }
func (m *Asset) SetSourceTags(v []string)      { setMetadataSlice(m, "source_tags", v) }
func (m *Asset) ClipTags() []string            { return MetadataStringSlice(m.Metadata, "clip_tags") }
func (m *Asset) SetClipTags(v []string)        { setMetadataSlice(m, "clip_tags", v) }
func (m *Asset) SearchKeywords() []string      { return MetadataStringSlice(m.Metadata, "search_keywords") }
func (m *Asset) SetSearchKeywords(v []string)  { setMetadataSlice(m, "search_keywords", v) }
func (m *Asset) SemanticTags() []string        { return MetadataStringSlice(m.Metadata, "semantic_tags") }
func (m *Asset) SetSemanticTags(v []string)    { setMetadataSlice(m, "semantic_tags", v) }
func (m *Asset) IsSponsorSegment() bool        { return MetadataBool(m.Metadata, "is_sponsor_segment") }
func (m *Asset) SetIsSponsorSegment(v bool)    { setMetadataBool(m, "is_sponsor_segment", v) }
func (m *Asset) SponsorConfidence() string     { return m.GetMetadataString("sponsor_confidence") }
func (m *Asset) SetSponsorConfidence(v string) { m.SetMetadataString("sponsor_confidence", v) }

// ── Duplicate/topic-cluster accessors ────────────────────────────────────

func (m *Asset) DuplicateGroupID() string      { return m.GetMetadataString("duplicate_group_id") }
func (m *Asset) SetDuplicateGroupID(v string)  { m.SetMetadataString("duplicate_group_id", v) }
func (m *Asset) DuplicateOf() string           { return m.GetMetadataString("duplicate_of") }
func (m *Asset) SetDuplicateOf(v string)       { m.SetMetadataString("duplicate_of", v) }
func (m *Asset) IsDuplicate() bool             { return MetadataBool(m.Metadata, "is_duplicate") }
func (m *Asset) SetIsDuplicate(v bool)         { setMetadataBool(m, "is_duplicate", v) }
func (m *Asset) IsBestVersion() bool           { return MetadataBool(m.Metadata, "is_best_version") }
func (m *Asset) SetIsBestVersion(v bool)       { setMetadataBool(m, "is_best_version", v) }
func (m *Asset) DuplicateReason() string       { return m.GetMetadataString("duplicate_reason") }
func (m *Asset) SetDuplicateReason(v string)   { m.SetMetadataString("duplicate_reason", v) }
func (m *Asset) DuplicateScore() float64       { return MetadataFloat(m.Metadata, "duplicate_score") }
func (m *Asset) SetDuplicateScore(v float64)   { setMetadataFloat(m, "duplicate_score", v) }
func (m *Asset) TopicClusterID() string        { return m.GetMetadataString("topic_cluster_id") }
func (m *Asset) SetTopicClusterID(v string)    { m.SetMetadataString("topic_cluster_id", v) }
func (m *Asset) TopicClusterLabel() string     { return m.GetMetadataString("topic_cluster_label") }
func (m *Asset) SetTopicClusterLabel(v string) { m.SetMetadataString("topic_cluster_label", v) }
func (m *Asset) TopicClusterSize() int         { return MetadataInt(m.Metadata, "topic_cluster_size") }
func (m *Asset) SetTopicClusterSize(v int)     { m.SetMetadataInt("topic_cluster_size", v) }
func (m *Asset) TopicClusterRank() int         { return MetadataInt(m.Metadata, "topic_cluster_rank") }
func (m *Asset) SetTopicClusterRank(v int)     { m.SetMetadataInt("topic_cluster_rank", v) }

// ── VLM autotag accessors ────────────────────────────────────────────────

func (m *Asset) VLMTagged() string           { return m.GetMetadataString("vlm_tagged") }
func (m *Asset) SetVLMTagged(v string)       { m.SetMetadataString("vlm_tagged", v) }
func (m *Asset) VLMTagError() string         { return m.GetMetadataString("vlm_tag_error") }
func (m *Asset) SetVLMTagError(v string)     { m.SetMetadataString("vlm_tag_error", v) }
func (m *Asset) VLMModel() string            { return m.GetMetadataString("vlm_model") }
func (m *Asset) SetVLMModel(v string)        { m.SetMetadataString("vlm_model", v) }
func (m *Asset) VLMModelVersion() string     { return m.GetMetadataString("vlm_model_version") }
func (m *Asset) SetVLMModelVersion(v string) { m.SetMetadataString("vlm_model_version", v) }
func (m *Asset) VLMAnalysisDurationMs() int {
	return MetadataInt(m.Metadata, "vlm_analysis_duration_ms")
}
func (m *Asset) SetVLMAnalysisDurationMs(v int) { m.SetMetadataInt("vlm_analysis_duration_ms", v) }
func (m *Asset) VLMFramesAnalyzed() int         { return MetadataInt(m.Metadata, "vlm_frames_analyzed") }
func (m *Asset) SetVLMFramesAnalyzed(v int)     { m.SetMetadataInt("vlm_frames_analyzed", v) }
func (m *Asset) VLMSceneTypes() string          { return m.GetMetadataString("vlm_scene_types") }
func (m *Asset) SetVLMSceneTypes(v string)      { m.SetMetadataString("vlm_scene_types", v) }
func (m *Asset) VLMMoods() string               { return m.GetMetadataString("vlm_moods") }
func (m *Asset) SetVLMMoods(v string)           { m.SetMetadataString("vlm_moods", v) }
func (m *Asset) VLMVisualObjects() string       { return m.GetMetadataString("vlm_visual_objects") }
func (m *Asset) SetVLMVisualObjects(v string)   { m.SetMetadataString("vlm_visual_objects", v) }
func (m *Asset) VLMOCRText() string             { return m.GetMetadataString("vlm_ocr_text") }
func (m *Asset) SetVLMOCRText(v string)         { m.SetMetadataString("vlm_ocr_text", v) }
func (m *Asset) VLMAggregateDescription() string {
	return m.GetMetadataString("vlm_aggregate_description")
}
func (m *Asset) SetVLMAggregateDescription(v string) {
	m.SetMetadataString("vlm_aggregate_description", v)
}
func (m *Asset) TextOnScreen() string       { return m.GetMetadataString("text_on_screen") }
func (m *Asset) SetTextOnScreen(v string)   { m.SetMetadataString("text_on_screen", v) }
func (m *Asset) Lighting() string           { return m.GetMetadataString("lighting") }
func (m *Asset) SetLighting(v string)       { m.SetMetadataString("lighting", v) }
func (m *Asset) Composition() string        { return m.GetMetadataString("composition") }
func (m *Asset) SetComposition(v string)    { m.SetMetadataString("composition", v) }
func (m *Asset) DominantColors() string     { return m.GetMetadataString("dominant_colors") }
func (m *Asset) SetDominantColors(v string) { m.SetMetadataString("dominant_colors", v) }

// ── Source provenance accessors (source_url convergence) ───────────────
// The typed field Asset.SourceURL (column url) is the canonical owner of
// the source URL (godlike/06). The legacy metadata key "source_url" is a
// provenance mirror: readers MUST prefer the field and fall back to this
// key only for legacy rows that predate the url column. Go forbids a
// method named after the struct field, so the metadata-key accessor
// carries the Metadata prefix. Storage key is unchanged ("source_url").
func (m *Asset) MetadataSourceURL() string      { return m.GetMetadataString("source_url") }
func (m *Asset) SetMetadataSourceURL(v string)  { m.SetMetadataString("source_url", v) }
func (m *Asset) MetadataSourceProvider() string { return m.GetMetadataString("source_provider") }
func (m *Asset) SetMetadataSourceProvider(v string) {
	m.SetMetadataString("source_provider", v)
}
func (m *Asset) MetadataSourceVideoID() string { return m.GetMetadataString("source_video_id") }
func (m *Asset) SetMetadataSourceVideoID(v string) {
	m.SetMetadataString("source_video_id", v)
}
func (m *Asset) StartSec() float64 { return MetadataFloat(m.Metadata, "start_sec") }
func (m *Asset) SetStartSec(v float64) {
	setMetadataFloat(m, "start_sec", v)
}
func (m *Asset) EndSec() float64 { return MetadataFloat(m.Metadata, "end_sec") }
func (m *Asset) SetEndSec(v float64) {
	setMetadataFloat(m, "end_sec", v)
}

// ── Clip/content accessors shared by stockpipeline + admin backfills ──
func (m *Asset) Title() string       { return m.GetMetadataString("title") }
func (m *Asset) SetTitle(v string)   { m.SetMetadataString("title", v) }
func (m *Asset) Description() string { return m.GetMetadataString("description") }
func (m *Asset) SetDescription(v string) {
	m.SetMetadataString("description", v)
}
func (m *Asset) Round() int         { return MetadataInt(m.Metadata, "round") }
func (m *Asset) SetRound(v int)     { m.SetMetadataInt("round", v) }
func (m *Asset) Slug() string       { return m.GetMetadataString("slug") }
func (m *Asset) SetSlug(v string)   { m.SetMetadataString("slug", v) }
func (m *Asset) Sha256() string     { return m.GetMetadataString("sha256") }
func (m *Asset) SetSha256(v string) { m.SetMetadataString("sha256", v) }

// SizeBytes is the verified byte size of the asset's content as recorded by
// the ingest that copied it. Zero means UNKNOWN, never "empty file": callers
// use it to skip a provider metadata round-trip only when it is positive.
//
// The strict int64 reader accepts both a numeric row (the canonical write) and
// a historical decimal string ("763877"); a fractional, negative or malformed
// value is UNKNOWN. It never truncates a large size through int.
func (m *Asset) SizeBytes() int64 {
	if m == nil {
		return 0
	}
	value, ok := MetadataInt64(m.Metadata, "size_bytes")
	if !ok || value < 0 {
		return 0
	}
	return value
}

// SetSizeBytes records a verified byte size as a number. Ingest must use this
// setter instead of formatting the value into a string: the metadata contract
// is numeric, and only this writer owns the key.
func (m *Asset) SetSizeBytes(value int64) {
	m.SetMetadataInt64("size_bytes", value)
}
