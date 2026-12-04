package localization

import "time"

// artifact.go owns LocalizedClipArtifact — the certified per-language output
// of a localized render. It is the single shape the render boundary returns
// (never a bare path like "/tmp/es.mp4") and that the Drive uploader and the
// run-result projection consume.
//
// godlike/06 SSOT (one canonical owner per fact): the artifact is the ONE
// object that carries a localized clip's identity, provenance (plan
// fingerprint), bytes (sha256 / size / duration), codecs, Drive location, and
// lifecycle status. Consumers receive this object verbatim instead of
// inferring "which link belongs to which language" from ad-hoc strings.
//
// godlike/07 no-fake-availability: DriveFileID / DriveLink / LocalPath are
// omitempty — they are present ONLY once the corresponding step actually ran
// (upload / materialization). A not-yet-uploaded artifact carries Status
// below LocalizedClipUploaded and no fabricated Drive link.

// LocalizedClipArtifactVersion is the canonical version of the
// localized-clip artifact contract.
const LocalizedClipArtifactVersion = "localized-clip-artifact.v1"

// LocalizedClipStatus is the lifecycle of a localized clip artifact, from
// PENDING through the terminal UPLOADED (success) or FAILED states.
type LocalizedClipStatus string

const (
	// LocalizedClipPending is the initial state: the artifact does not exist
	// yet and no work has been recorded.
	LocalizedClipPending LocalizedClipStatus = "PENDING"
	// LocalizedClipReady means the localized inputs are resolved (transcript
	// + translated text tracks) and the plan can legally be built/enqueued.
	LocalizedClipReady LocalizedClipStatus = "READY"
	// LocalizedClipQueued means the plan is enqueued, waiting for a render
	// worker slot.
	LocalizedClipQueued LocalizedClipStatus = "QUEUED"
	// LocalizedClipRendering means the RenderingGen → Chronon3D boundary is executing
	// the plan.
	LocalizedClipRendering LocalizedClipStatus = "RENDERING"
	// LocalizedClipRendered means the local bytes are produced and validated
	// against the output contract.
	LocalizedClipRendered LocalizedClipStatus = "RENDERED"
	// LocalizedClipUploaded is the terminal success state: the validated
	// bytes are uploaded to Drive and DriveFileID / DriveLink are set.
	LocalizedClipUploaded LocalizedClipStatus = "UPLOADED"
	// LocalizedClipFailed is the terminal failure state: the artifact will
	// never reach UPLOADED without a corrected re-run.
	LocalizedClipFailed LocalizedClipStatus = "FAILED"
)

// LocalizedClipArtifact is the canonical certified output of one localized
// render. Every field is a fact observed by the pipeline — the renderer
// reports codecs/duration/size from ffprobe, the uploader reports the Drive
// id/link, and the fingerprint links the artifact back to the exact
// LocalizedClipPlan that produced it.
type LocalizedClipArtifact struct {
	// Version pins the contract shape. Always LocalizedClipArtifactVersion.
	Version string `json:"version"`

	// ── Identity ─────────────────────────────────────────────────
	// JobID correlates the artifact to its enclosing Master job.
	JobID string `json:"job_id"`
	// SceneID is the editorial scene the clip belongs to (may be empty
	// for standalone clips).
	SceneID string `json:"scene_id"`
	// ClipID is the canonical clip identity that was localized.
	ClipID string `json:"clip_id"`

	// ── Language + provenance ────────────────────────────────────
	// Language is the BCP-47 language this artifact renders into (e.g.
	// "es"). It is the key consumers use to associate a link to a language.
	Language string `json:"language"`
	// PlanFingerprint is the canonical LocalizedClipPlan.Fingerprint of the
	// plan that produced this artifact — provenance, not recomputed here.
	PlanFingerprint string `json:"plan_fingerprint"`
	// PlanRevision is the sealed render plan's revision identity
	// (`<clip>:<language>:overlay-v6:<fingerprint16>`, see localizedRevision).
	// It doubles as the RenderingGen queue job id, so the separators are `:`
	// (never `/`): the id must survive as one workspace filename component.
	// It is the id of the render that produced these bytes, projected so a
	// consumer can correlate a produced clip with the render job directly
	// instead of scraping `plan_revision` out of the master log.
	PlanRevision string `json:"plan_revision,omitempty"`

	// ── Asset identity ───────────────────────────────────────────
	// AssetID is the canonical derived-asset id assigned once the artifact
	// is committed to the asset registry.
	AssetID string `json:"asset_id"`

	// ── Bytes ────────────────────────────────────────────────────
	// LocalPath is the local filesystem path of the rendered file. Omitted
	// once the bytes are no longer staged locally (already uploaded).
	LocalPath        string `json:"local_path,omitempty"`
	SubtitlePath     string `json:"subtitle_path,omitempty"`
	SubtitleSHA256   string `json:"subtitle_sha256,omitempty"`
	SubtitleFolderID string `json:"subtitle_folder_id,omitempty"`
	// SHA256 is the content hash of the rendered bytes.
	SHA256 string `json:"sha256"`
	// SizeBytes is the rendered file size in bytes.
	SizeBytes int64 `json:"size_bytes"`
	// StorageKey is the immutable object-store key (the SHA-256 content
	// address) when the render boundary retained the bytes remotely. It lets a
	// consumer hand the artifact to another machine without the Producer
	// materializing it first.
	StorageKey string `json:"storage_key,omitempty"`
	// ArtifactURL is the worker-fetchable URL of those certified bytes.
	ArtifactURL string `json:"artifact_url,omitempty"`
	// ContentType is the certified container MIME type (for example video/mp4).
	ContentType string `json:"content_type,omitempty"`
	// DurationMS is the rendered clip duration in milliseconds.
	DurationMS int64 `json:"duration_ms"`
	// FrameCount / DurationUS are the certified frame count and exact duration
	// of the rendered bytes (not a re-derivation from DurationMS).
	FrameCount int64 `json:"frame_count,omitempty"`
	DurationUS int64 `json:"duration_us,omitempty"`
	// ProfileID / CopyEligible / FirstFrameKeyframe / ClosedGOP are the
	// renderer's copy-readiness certificate. A final-job handoff reuses an
	// artifact whose window matches the scene only when this certificate says
	// the bytes are assembly-compatible.
	ProfileID          string `json:"profile_id,omitempty"`
	CopyEligible       bool   `json:"copy_eligible,omitempty"`
	FirstFrameKeyframe bool   `json:"first_frame_keyframe,omitempty"`
	ClosedGOP          bool   `json:"closed_gop,omitempty"`
	// ExtradataSHA256 is the avcC (SPS/PPS) identity of the rendered stream.
	ExtradataSHA256 string `json:"extradata_sha256,omitempty"`

	// ── Media facts (from ffprobe) ───────────────────────────────
	// VideoCodec is the video codec of the rendered stream (e.g. "h264").
	VideoCodec string `json:"video_codec"`
	// AudioCodec is the audio codec of the rendered stream (e.g. "aac").
	AudioCodec string `json:"audio_codec"`
	// Backend is the certified renderer identity.
	Backend string `json:"backend"`
	// MetricsJSON is the numeric projection of Chronon's timing sidecar. It is
	// JSON text so this artifact value remains comparable for state checks.
	MetricsJSON string `json:"metrics,omitempty"`

	// ── Drive location ───────────────────────────────────────────
	// DriveFolderID is the resolved Drive leaf folder used for publication.
	// It is populated only after the canonical destination resolver runs.
	DriveFolderID string `json:"drive_folder_id,omitempty"`
	// DriveFileID is the uploaded Drive file id. Omitted until upload.
	DriveFileID string `json:"drive_file_id,omitempty"`
	// DriveLink is the uploaded Drive web-view link. Omitted until upload.
	DriveLink string `json:"drive_link,omitempty"`

	// ── Lifecycle ────────────────────────────────────────────────
	// Status is the artifact lifecycle state (LocalizedClipPending …
	// LocalizedClipUploaded / LocalizedClipFailed).
	Status LocalizedClipStatus `json:"status"`

	// Reused reports that these bytes were NOT rendered by this call: the
	// deterministic render cache held a certified artifact for the same plan
	// fingerprint and its bytes re-hashed to the certified digest. It is an
	// explicit fact (and RenderSource names the origin) so an operator can tell
	// "0 s of GPU because it was cached" from "the worker returned no timing
	// metrics", which previously looked identical.
	Reused bool `json:"reused,omitempty"`
	// RenderSource is "fresh_gpu" for a render this process executed and
	// "deterministic_render_cache" for a verified cache hit
	// (localization.RenderSourceFreshGPU / RenderSourceDeterministicCache).
	RenderSource string `json:"render_source,omitempty"`

	// ── Timing ───────────────────────────────────────────────────
	// AdmittedAt is when the Localize call acquired a render slot; FinishedAt
	// is when publication returned. AdmittedAt→FinishedAt is the unit's own
	// work window. The wait BEFORE AdmittedAt is QueueWaitMS, reported
	// separately instead of being folded into the work span: the previous
	// shape measured "call start → return", so the last clip of a 25-render
	// lane carried the whole lane's admission wait as its own wall time
	// (2026-11-22 Augias r39: sum of per-render wall = 1 965 s for 25 cache
	// hits that published 598 MB).
	// These are IN-PROCESS facts: the artifact's wire contract stays the
	// certified identity (see TestLocalizedClipArtifact_JSONRoundTrip), and the
	// run result is where the timing is published (LocalizedRenderResult).
	AdmittedAt time.Time `json:"-"`
	FinishedAt time.Time `json:"-"`
	// QueueWaitMS is call start → render-slot admission, in milliseconds.
	QueueWaitMS int64 `json:"-"`
}
