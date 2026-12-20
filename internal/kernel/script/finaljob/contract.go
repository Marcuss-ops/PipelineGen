package finaljob

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
)

// BuildEnvelope decodes the producer's PREPARE and FINALIZE payloads into the
// versioned contract, parses the certified render plan and validates that all
// three representations describe the same handoff.
func BuildEnvelope(runID string, preparePayload, finalizePayload any) (EnvelopeV1, error) {
	var prepare PrepareV1
	if err := DecodeDTO(preparePayload, &prepare); err != nil {
		return EnvelopeV1{}, fmt.Errorf("final_job PREPARE DTO: %w", err)
	}
	var finalize FinalizeV1
	if err := DecodeDTO(finalizePayload, &finalize); err != nil {
		return EnvelopeV1{}, fmt.Errorf("final_job FINALIZE DTO: %w", err)
	}
	var plan CompiledPlanV2
	decoder := json.NewDecoder(strings.NewReader(prepare.CompiledRenderPlanJSON))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&plan); err != nil {
		return EnvelopeV1{}, fmt.Errorf("final_job compiled plan DTO: %w", err)
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return EnvelopeV1{}, fmt.Errorf("final_job compiled plan DTO: trailing JSON data")
	}
	envelope := EnvelopeV1{
		SchemaVersion: EnvelopeSchemaV1,
		RunID:         runID,
		Prepare:       prepare,
		Finalize:      finalize,
		Plan:          plan,
	}
	if err := envelope.Validate(); err != nil {
		return EnvelopeV1{}, err
	}
	return envelope, nil
}

// EnvelopeV1 is PipelineGen's typed model of one remote final-job
// handoff. SchemaVersion versions the producer contract; it is not emitted as
// a Master field because the deployed Master has separate PREPARE/FINALIZE
// request schemas.
type EnvelopeV1 struct {
	SchemaVersion string
	RunID         string
	Prepare       PrepareV1
	Finalize      FinalizeV1
	Plan          CompiledPlanV2
}

const EnvelopeSchemaV1 = "pipelinegen.final-job.v1"

type PrepareV1 struct {
	IdempotencyKey           string                `json:"idempotency_key"`
	JobType                  string                `json:"job_type"`
	RenderOnly               bool                  `json:"render_only"`
	VideoName                string                `json:"video_name"`
	ScriptText               string                `json:"script_text"`
	CompiledRenderPlanJSON   string                `json:"compiled_render_plan_json"`
	CompiledRenderPlanSHA256 string                `json:"compiled_render_plan_sha256"`
	PlacementPinWorkerID     string                `json:"placement_pin_worker_id,omitempty"`
	DeliveryPlan             []DeliveryPlanEntryV1 `json:"delivery_plan,omitempty"`
}

// DeliveryPlanEntryV1 routes the completed Master artifact to one server-side
// destination. It contains only the destination identity; provider credentials
// remain in the Master delivery provider.
type DeliveryPlanEntryV1 struct {
	DestinationID string `json:"destination_id"`
	Priority      int    `json:"priority,omitempty"`
	RetryBudget   *int   `json:"retry_budget,omitempty"`
	// FolderID pins the per-job Drive folder the Master must upload into. The
	// destination alone is a global provider identity: without this the direct
	// delivery lands in the destination root instead of the project folder the
	// Producer's own publisher resolves, and the Producer has to fall back to
	// downloading and re-uploading the composite (the double hop).
	FolderID string `json:"folder_id,omitempty"`
	// SubfolderName pins the per-job child folder under FolderID. The job's
	// publisher creates exactly this child; naming it here keeps the direct
	// delivery byte-for-byte equivalent to the deferred publication.
	SubfolderName string `json:"subfolder_name,omitempty"`
	// Filename pins the delivered file name so the Master publishes EXACTLY the
	// name the certified artifact manifest declares. Empty lets the Master name
	// the file itself.
	Filename string `json:"filename,omitempty"`
	// Metadata is the provider-facing publication metadata (title, description,
	// privacy_status, tags) for THIS destination. The Master persists it as the
	// destination's immutable snapshot and hands it to the delivery provider, so
	// the field name and shape are the Master's, not a local alias: a rename
	// here would silently drop the title from every social delivery.
	Metadata map[string]any `json:"metadata,omitempty"`
}

type FinalizeV1 struct {
	IdempotencyKey string           `json:"idempotency_key"`
	RuntimeAssets  []RuntimeAssetV1 `json:"runtime_assets"`
	RuntimePayload RuntimePayloadV1 `json:"runtime_payload"`
}

// FinalizeEnvelopeV1 is the typed FINALIZE document the Producer builds.
// Runtime assets preserve Master-forward-compatible fields through
// RuntimeAssetV1.Additional; overlay rows and manifests use versioned DTOs.
type FinalizeEnvelopeV1 struct {
	IdempotencyKey string           `json:"idempotency_key"`
	RuntimeAssets  []RuntimeAssetV1 `json:"runtime_assets"`
	RuntimePayload RuntimePayloadV1 `json:"runtime_payload"`
}

// MasterPayloadsOf adapts typed producer envelopes to the deployed Master map
// contract. It is the ONE serialization boundary for stable PREPARE/FINALIZE
// fields; only this adapter creates transport maps. Validation stays in
// BuildEnvelope, so a split FINALIZE can be adapted after its overlay
// supplement is final.
func MasterPayloadsOf(prepare PrepareV1, finalize FinalizeEnvelopeV1) (map[string]any, map[string]any, error) {
	prepareRaw, err := json.Marshal(prepare)
	if err != nil {
		return nil, nil, fmt.Errorf("encode final_job PREPARE: %w", err)
	}
	prepareMap, err := decodeMasterPayload(prepareRaw)
	if err != nil {
		return nil, nil, err
	}
	// Runtime assets and overlay documents stay typed until this transport edge.
	// Convert overlay DTOs into the deployed map/list shapes only here.
	assets := make([]any, 0, len(finalize.RuntimeAssets))
	for i, asset := range finalize.RuntimeAssets {
		mapped, err := asset.Map()
		if err != nil {
			return nil, nil, fmt.Errorf("encode final_job runtime asset %d: %w", i, err)
		}
		assets = append(assets, mapped)
	}
	overlays, err := decodeMasterValue(finalize.RuntimePayload.Overlays)
	if err != nil {
		return nil, nil, fmt.Errorf("encode final_job overlays: %w", err)
	}
	runtimePayload := map[string]any{
		"video_name":  finalize.RuntimePayload.VideoName,
		"script_text": finalize.RuntimePayload.ScriptText,
		"overlays":    overlays,
	}
	if finalize.RuntimePayload.OverlayManifest != nil {
		manifest, err := decodeMasterValue(finalize.RuntimePayload.OverlayManifest)
		if err != nil {
			return nil, nil, fmt.Errorf("encode final_job overlay manifest: %w", err)
		}
		runtimePayload["overlay_manifest"] = manifest
	}
	if audio := finalize.RuntimePayload.RuntimeAudio; audio != nil {
		runtimePayload["runtime_audio"] = map[string]any{
			"voiceover_asset_id":         audio.VoiceoverAssetID,
			"voiceover_volume":           audio.VoiceoverVolume,
			"voiceover_duration_seconds": audio.VoiceoverDurationSeconds,
		}
	}
	finalizeMap := map[string]any{
		"idempotency_key": finalize.IdempotencyKey,
		"runtime_assets":  assets,
		"runtime_payload": runtimePayload,
	}
	// PREPARE is decoded from JSON, so restore the Go number shapes the
	// transport has always carried (integral numbers as int64, fractions as
	// float64): a downstream reader must not start seeing json.Number because
	// the construction became typed. Normalize the overlay values for the same
	// concrete numeric types the legacy map builder returned.
	normalizeMasterPayloadNumbers(prepareMap)
	normalizeMasterPayloadNumbers(runtimePayload)
	normalizeOverlayPayloadNumberKinds(runtimePayload)
	return prepareMap, finalizeMap, nil
}

// normalizeMasterPayloadNumbers walks the decoded map and replaces every
// json.Number with the concrete int64/float64 the legacy builder produced.
func normalizeMasterPayloadNumbers(value any) any {
	switch typed := value.(type) {
	case json.Number:
		if i, err := typed.Int64(); err == nil {
			return i
		}
		if f, err := typed.Float64(); err == nil {
			return f
		}
		return typed
	case map[string]any:
		for key, item := range typed {
			typed[key] = normalizeMasterPayloadNumbers(item)
		}
		return typed
	case []any:
		for i, item := range typed {
			typed[i] = normalizeMasterPayloadNumbers(item)
		}
		return typed
	default:
		return value
	}
}

// These fields were Go ints in the legacy overlay map builder. Preserve their
// concrete map types at the transport adapter while leaving frame/time values
// as int64.
func normalizeOverlayPayloadNumberKinds(value any) {
	switch typed := value.(type) {
	case map[string]any:
		for key, item := range typed {
			switch key {
			case "track", "z_index", "audio_streams", "width", "height", "fps_num", "fps_den":
				if integral, ok := item.(int64); ok {
					typed[key] = int(integral)
					continue
				}
			}
			normalizeOverlayPayloadNumberKinds(item)
		}
	case []any:
		for _, item := range typed {
			normalizeOverlayPayloadNumberKinds(item)
		}
	}
}

// RuntimeAssetV1 types the immutable asset identity separately from
// its transport locator. Additional preserves forward-compatible Master
// metadata while the stable identity fields remain statically checked.
type RuntimeAssetV1 struct {
	AssetID     string
	SHA256      string
	SizeBytes   int64
	Kind        string
	Role        string
	URL         string
	SourceURI   string
	DriveFileID string
	Additional  map[string]json.RawMessage
}

type RuntimePayloadV1 struct {
	VideoName       string             `json:"video_name"`
	ScriptText      string             `json:"script_text"`
	Overlays        []OverlayRowV1     `json:"overlays"`
	OverlayManifest *OverlayManifestV1 `json:"overlay_manifest,omitempty"`
	RuntimeAudio    *RuntimeAudioV1    `json:"runtime_audio,omitempty"`
}

// OverlayRowV1 is either a dedicated replace row or a manifest entry. The
// optional fields keep both deployed shapes in one DTO while their stable
// fields are compile-time checked by the Producer.
type OverlayRowV1 struct {
	ID                 string           `json:"id,omitempty"`
	ItemID             string           `json:"item_id,omitempty"`
	Track              *int             `json:"track,omitempty"`
	InUS               int64            `json:"in_us,omitempty"`
	OutUS              int64            `json:"out_us,omitempty"`
	ContentHash        string           `json:"content_hash,omitempty"`
	ArtifactInUS       *int64           `json:"artifact_in_us,omitempty"`
	ArtifactOutUS      *int64           `json:"artifact_out_us,omitempty"`
	AssetID            string           `json:"asset_id,omitempty"`
	DriveFileID        string           `json:"drive_file_id,omitempty"`
	URL                string           `json:"url,omitempty"`
	SourceURI          string           `json:"source_uri,omitempty"`
	SHA256             string           `json:"sha256,omitempty"`
	SizeBytes          int64            `json:"size_bytes,omitempty"`
	DurationUS         int64            `json:"duration_us,omitempty"`
	DurationMS         int64            `json:"duration_ms,omitempty"`
	StartFrame         int64            `json:"start_frame,omitempty"`
	EndFrame           int64            `json:"end_frame,omitempty"`
	FrameCount         int64            `json:"frame_count,omitempty"`
	Width              int              `json:"width,omitempty"`
	Height             int              `json:"height,omitempty"`
	FPSNum             int              `json:"fps_num,omitempty"`
	FPSDen             int              `json:"fps_den,omitempty"`
	ProfileID          string           `json:"profile_id,omitempty"`
	CopyEligible       bool             `json:"copy_eligible,omitempty"`
	FirstFrameKeyframe bool             `json:"first_frame_keyframe,omitempty"`
	ClosedGOP          bool             `json:"closed_gop,omitempty"`
	Mode               string           `json:"mode,omitempty"`
	ZIndex             int              `json:"z_index,omitempty"`
	AudioMode          string           `json:"audio_mode,omitempty"`
	Codec              string           `json:"codec,omitempty"`
	Container          string           `json:"container,omitempty"`
	PixelFormat        string           `json:"pixel_format,omitempty"`
	AudioStreams       int              `json:"audio_streams,omitempty"`
	Stream             *OverlayStreamV1 `json:"stream,omitempty"`
}

// OverlayManifestV1 carries either one certified timeline document or a
// manifest set. A set populates only SchemaVersion and Manifests.
type OverlayManifestV1 struct {
	SchemaVersion  string              `json:"schema_version"`
	PlanID         string              `json:"plan_id,omitempty"`
	VideoID        string              `json:"video_id,omitempty"`
	Mode           string              `json:"mode,omitempty"`
	TimelineSHA256 string              `json:"timeline_sha256,omitempty"`
	Asset          *OverlayAssetV1     `json:"asset,omitempty"`
	Entries        []OverlayRowV1      `json:"entries"`
	Stream         *OverlayStreamV1    `json:"stream,omitempty"`
	Manifests      []OverlayManifestV1 `json:"manifests,omitempty"`
}

func (m OverlayManifestV1) MarshalJSON() ([]byte, error) {
	if m.SchemaVersion == "pipelinegen.overlay-manifest-set.v1" {
		return json.Marshal(struct {
			SchemaVersion string              `json:"schema_version"`
			Manifests     []OverlayManifestV1 `json:"manifests"`
		}{SchemaVersion: m.SchemaVersion, Manifests: m.Manifests})
	}
	type wire OverlayManifestV1
	return json.Marshal(wire(m))
}

// OverlayAssetV1 is the nested certified artifact block in the timeline
// manifest. Several zero-valued fields are deliberately serialized because
// the deployed Master wire has historically emitted them explicitly.
type OverlayAssetV1 struct {
	AssetID            string           `json:"asset_id"`
	DriveFileID        string           `json:"drive_file_id,omitempty"`
	URL                string           `json:"url,omitempty"`
	SourceURI          string           `json:"source_uri,omitempty"`
	SHA256             string           `json:"sha256"`
	SizeBytes          int64            `json:"size_bytes"`
	DurationUS         int64            `json:"duration_us,omitempty"`
	DurationMS         int64            `json:"duration_ms"`
	FrameCount         int64            `json:"frame_count"`
	Mode               string           `json:"mode"`
	AudioMode          string           `json:"audio_mode"`
	Codec              string           `json:"codec"`
	Container          string           `json:"container"`
	PixelFormat        string           `json:"pixel_format"`
	AudioStreams       int              `json:"audio_streams"`
	Width              int              `json:"width"`
	Height             int              `json:"height"`
	FPSNum             int              `json:"fps_num"`
	FPSDen             int              `json:"fps_den"`
	ProfileID          string           `json:"profile_id,omitempty"`
	CopyEligible       bool             `json:"copy_eligible,omitempty"`
	FirstFrameKeyframe bool             `json:"first_frame_keyframe,omitempty"`
	ClosedGOP          bool             `json:"closed_gop,omitempty"`
	Stream             *OverlayStreamV1 `json:"stream,omitempty"`
}

type OverlayStreamV1 struct {
	ProfileID       string `json:"profile_id"`
	ExtradataSHA256 string `json:"extradata_sha256,omitempty"`
	TimeBaseNum     int    `json:"time_base_num,omitempty"`
	TimeBaseDen     int    `json:"time_base_den,omitempty"`
	EncoderRevision string `json:"encoder_revision,omitempty"`
	CopyReady       bool   `json:"copy_ready"`
}

type RuntimeAudioV1 struct {
	VoiceoverAssetID         string  `json:"voiceover_asset_id"`
	VoiceoverVolume          float64 `json:"voiceover_volume"`
	VoiceoverDurationSeconds float64 `json:"voiceover_duration_seconds"`
}

type CompiledPlanV2 struct {
	PlanVersion      int              `json:"plan_version"`
	TimelineRevision int64            `json:"timeline_revision"`
	TimelineSHA256   string           `json:"timeline_sha256"`
	DurationUS       int64            `json:"duration_us"`
	Output           PlanOutput       `json:"output"`
	FinalAudio       PlanAudio        `json:"final_audio"`
	VideoTracks      []PlanVideoTrack `json:"video_tracks"`
	StockPool        *PlanStockPool   `json:"stock_pool,omitempty"`
	Assets           []PlanAsset      `json:"assets"`
}

type PlanStockPool struct {
	SourceKind    string `json:"source_kind"`
	DriveFolderID string `json:"drive_folder_id"`
	Selection     string `json:"selection"`
}

type PlanOutput struct {
	Container    string `json:"container"`
	VideoCodec   string `json:"video_codec"`
	Width        int    `json:"width"`
	Height       int    `json:"height"`
	FPSNum       int    `json:"fps_num"`
	FPSDen       int    `json:"fps_den"`
	PixelFormat  string `json:"pixel_format,omitempty"`
	ProfileID    string `json:"profile_id,omitempty"`
	CodecProfile string `json:"codec_profile,omitempty"`
	CodecLevel   string `json:"codec_level,omitempty"`
	GOPSize      int    `json:"gop_size,omitempty"`
	BFrames      int    `json:"b_frames"`
	ClosedGOP    bool   `json:"closed_gop,omitempty"`
	TimeBaseNum  int    `json:"time_base_num,omitempty"`
	TimeBaseDen  int    `json:"time_base_den,omitempty"`
}

type PlanAudio struct {
	Mode             string `json:"mode"`
	AssetID          string `json:"asset_id"`
	SHA256           string `json:"sha256"`
	SizeBytes        int64  `json:"size_bytes"`
	Codec            string `json:"codec"`
	SampleRateHz     int    `json:"sample_rate_hz"`
	Channels         int    `json:"channels"`
	DurationUS       int64  `json:"duration_us"`
	TimelineRevision int64  `json:"timeline_revision"`
	TimelineSHA256   string `json:"timeline_sha256"`
}

type PlanVideoTrack struct {
	TrackID  string        `json:"track_id"`
	Segments []PlanSegment `json:"segments"`
}

type PlanSegment struct {
	SegmentID          string `json:"segment_id"`
	StockPoolSlot      bool   `json:"stock_pool_slot,omitempty"`
	AssetID            string `json:"asset_id"`
	SHA256             string `json:"sha256"`
	TimelineStartFrame int64  `json:"timeline_start_frame"`
	FrameCount         int64  `json:"frame_count"`
	SourceInUS         int64  `json:"source_in_us"`
	SourceDurationUS   int64  `json:"source_duration_us"`
}

type PlanAsset struct {
	AssetID            string `json:"asset_id"`
	AssetKey           string `json:"asset_key,omitempty"`
	SHA256             string `json:"sha256"`
	SizeBytes          int64  `json:"size_bytes"`
	Kind               string `json:"kind"`
	MIME               string `json:"mime,omitempty"`
	DurationUS         int64  `json:"duration_us,omitempty"`
	Width              int    `json:"width,omitempty"`
	Height             int    `json:"height,omitempty"`
	ProfileID          string `json:"profile_id,omitempty"`
	FrameCount         int64  `json:"frame_count,omitempty"`
	TimelineRevision   int64  `json:"timeline_revision,omitempty"`
	TimelineSHA256     string `json:"timeline_sha256,omitempty"`
	TimelineStartFrame int64  `json:"timeline_start_frame,omitempty"`
	FirstFrameKeyframe bool   `json:"first_frame_keyframe,omitempty"`
	ClosedGOP          bool   `json:"closed_gop,omitempty"`
}

func DecodeDTO(source any, target any) error {
	raw, err := json.Marshal(source)
	if err != nil {
		return err
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return fmt.Errorf("trailing JSON data")
	}
	return nil
}

func (e EnvelopeV1) Validate() error {
	if e.SchemaVersion != EnvelopeSchemaV1 {
		return fmt.Errorf("final_job schema_version %q is unsupported", e.SchemaVersion)
	}
	if e.RunID == "" || e.Prepare.IdempotencyKey == "" || e.Finalize.IdempotencyKey == "" {
		return fmt.Errorf("final_job run_id and both idempotency keys are required")
	}
	// A render-only PREPARE is the no-delivery mode the Master understands.
	// The same job type may instead carry an explicit per-job delivery plan;
	// the Master's finalizer accepts that plan only when the marker is false.
	// Refusing it here made the per-job Drive routing unreachable.
	if e.Prepare.JobType != "video.render.v2" {
		return fmt.Errorf("final_job PREPARE must declare video.render.v2")
	}
	if !e.Prepare.RenderOnly && len(e.Prepare.DeliveryPlan) == 0 {
		return fmt.Errorf("final_job PREPARE must be render_only or carry an explicit delivery plan")
	}
	if e.Prepare.VideoName == "" || e.Prepare.CompiledRenderPlanJSON == "" || e.Prepare.CompiledRenderPlanSHA256 == "" {
		return fmt.Errorf("final_job PREPARE requires video_name and a certified compiled plan")
	}
	if e.Plan.PlanVersion != 2 || e.Plan.DurationUS <= 0 || e.Plan.Output.Width <= 0 || e.Plan.Output.Height <= 0 ||
		e.Plan.Output.FPSNum <= 0 || e.Plan.Output.FPSDen <= 0 || e.Plan.FinalAudio.AssetID == "" || e.Plan.FinalAudio.DurationUS <= 0 {
		return fmt.Errorf("final_job compiled plan is missing timeline, output, or audio certification")
	}
	planBytes, err := json.Marshal(e.Plan)
	if err != nil {
		return fmt.Errorf("final_job encode compiled plan: %w", err)
	}
	if string(planBytes) != e.Prepare.CompiledRenderPlanJSON {
		return fmt.Errorf("final_job compiled plan DTO differs from PREPARE bytes")
	}
	if digest.SHA256String(e.Prepare.CompiledRenderPlanJSON) != e.Prepare.CompiledRenderPlanSHA256 {
		return fmt.Errorf("final_job compiled plan sha256 does not match plan bytes")
	}
	if len(e.Finalize.RuntimeAssets) == 0 {
		return fmt.Errorf("final_job FINALIZE requires runtime assets")
	}
	for i, asset := range e.Finalize.RuntimeAssets {
		if strings.TrimSpace(asset.AssetID) == "" || !digest.IsCanonicalSHA256(strings.TrimSpace(asset.SHA256)) || asset.SizeBytes <= 0 {
			return fmt.Errorf("final_job runtime asset %d lacks immutable identity, sha256, or size", i)
		}
	}
	for i, asset := range e.Plan.Assets {
		if strings.TrimSpace(asset.AssetID) == "" || !digest.IsCanonicalSHA256(strings.TrimSpace(asset.SHA256)) || asset.SizeBytes <= 0 {
			return fmt.Errorf("final_job compiled plan asset %d lacks immutable identity, sha256, or size", i)
		}
	}
	if err := ValidatePlanBindingRules(e.Plan); err != nil {
		return fmt.Errorf("final_job compiled plan binding: %w", err)
	}
	return nil
}

// MasterPayloads is the single adapter from the versioned producer DTO to the
// deployed split PREPARE/FINALIZE map contract. Nested plan/certification and
// asset fields are re-encoded from typed values, never edited as map entries.
func (e EnvelopeV1) MasterPayloads() (map[string]any, map[string]any, error) {
	if err := e.Validate(); err != nil {
		return nil, nil, err
	}
	return MasterPayloadsOf(e.Prepare, FinalizeEnvelopeV1{
		IdempotencyKey: e.Finalize.IdempotencyKey,
		RuntimeAssets:  e.Finalize.RuntimeAssets,
		RuntimePayload: e.Finalize.RuntimePayload,
	})
}

// MasterPreparePayload adapts only the PREPARE phase for the split transport.
// It preserves strict envelope/plan validation and the legacy concrete number
// types without allocating the FINALIZE transport map that this request will
// not send.
func (e EnvelopeV1) MasterPreparePayload() (map[string]any, error) {
	if err := e.Validate(); err != nil {
		return nil, err
	}
	raw, err := json.Marshal(e.Prepare)
	if err != nil {
		return nil, fmt.Errorf("encode final_job PREPARE: %w", err)
	}
	payload, err := decodeMasterPayload(raw)
	if err != nil {
		return nil, err
	}
	normalizeMasterPayloadNumbers(payload)
	return payload, nil
}

// MasterFinalizePayload adapts only FINALIZE for the split transport, keeping
// runtime assets and overlays typed until this exact serialization boundary.
func (e EnvelopeV1) MasterFinalizePayload() (map[string]any, error) {
	if err := e.Validate(); err != nil {
		return nil, err
	}
	finalize := FinalizeEnvelopeV1{
		IdempotencyKey: e.Finalize.IdempotencyKey,
		RuntimeAssets:  e.Finalize.RuntimeAssets,
		RuntimePayload: e.Finalize.RuntimePayload,
	}
	assets := make([]any, 0, len(finalize.RuntimeAssets))
	for i, asset := range finalize.RuntimeAssets {
		mapped, err := asset.Map()
		if err != nil {
			return nil, fmt.Errorf("encode final_job runtime asset %d: %w", i, err)
		}
		assets = append(assets, mapped)
	}
	overlays, err := decodeMasterValue(finalize.RuntimePayload.Overlays)
	if err != nil {
		return nil, fmt.Errorf("encode final_job overlays: %w", err)
	}
	runtimePayload := map[string]any{
		"video_name":  finalize.RuntimePayload.VideoName,
		"script_text": finalize.RuntimePayload.ScriptText,
		"overlays":    overlays,
	}
	if finalize.RuntimePayload.OverlayManifest != nil {
		manifest, err := decodeMasterValue(finalize.RuntimePayload.OverlayManifest)
		if err != nil {
			return nil, fmt.Errorf("encode final_job overlay manifest: %w", err)
		}
		runtimePayload["overlay_manifest"] = manifest
	}
	if audio := finalize.RuntimePayload.RuntimeAudio; audio != nil {
		runtimePayload["runtime_audio"] = map[string]any{
			"voiceover_asset_id":         audio.VoiceoverAssetID,
			"voiceover_volume":           audio.VoiceoverVolume,
			"voiceover_duration_seconds": audio.VoiceoverDurationSeconds,
		}
	}
	normalizeMasterPayloadNumbers(runtimePayload)
	normalizeOverlayPayloadNumberKinds(runtimePayload)
	return map[string]any{
		"idempotency_key": finalize.IdempotencyKey,
		"runtime_assets":  assets,
		"runtime_payload": runtimePayload,
	}, nil
}

func decodeMasterPayload(raw []byte) (map[string]any, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var result map[string]any
	if err := decoder.Decode(&result); err != nil {
		return nil, fmt.Errorf("decode final_job Master payload: %w", err)
	}
	return result, nil
}

func decodeMasterValue(value any) (any, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, fmt.Errorf("marshal typed final_job value: %w", err)
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var result any
	if err := decoder.Decode(&result); err != nil {
		return nil, fmt.Errorf("decode typed final_job value: %w", err)
	}
	return result, nil
}

func (a RuntimeAssetV1) MarshalJSON() ([]byte, error) {
	values := make(map[string]json.RawMessage, len(a.Additional)+8)
	for key, raw := range a.Additional {
		values[key] = raw
	}
	put := func(key string, value any, omit bool) error {
		if omit {
			return nil
		}
		raw, err := json.Marshal(value)
		if err != nil {
			return err
		}
		values[key] = raw
		return nil
	}
	for _, field := range []struct {
		key   string
		value any
		omit  bool
	}{
		{"asset_id", a.AssetID, a.AssetID == ""}, {"sha256", a.SHA256, a.SHA256 == ""},
		{"size_bytes", a.SizeBytes, a.SizeBytes == 0}, {"kind", a.Kind, a.Kind == ""},
		{"role", a.Role, a.Role == ""}, {"url", a.URL, a.URL == ""},
		{"source_uri", a.SourceURI, a.SourceURI == ""}, {"drive_file_id", a.DriveFileID, a.DriveFileID == ""},
	} {
		if err := put(field.key, field.value, field.omit); err != nil {
			return nil, err
		}
	}
	return json.Marshal(values)
}

func (a *RuntimeAssetV1) UnmarshalJSON(raw []byte) error {
	var values map[string]json.RawMessage
	if err := json.Unmarshal(raw, &values); err != nil {
		return err
	}
	decode := func(key string, dest any) error {
		if value, ok := values[key]; ok {
			if err := json.Unmarshal(value, dest); err != nil {
				return fmt.Errorf("%s: %w", key, err)
			}
			delete(values, key)
		}
		return nil
	}
	for _, field := range []struct {
		key  string
		dest any
	}{
		{"asset_id", &a.AssetID}, {"sha256", &a.SHA256}, {"size_bytes", &a.SizeBytes},
		{"kind", &a.Kind}, {"role", &a.Role}, {"url", &a.URL},
		{"source_uri", &a.SourceURI}, {"drive_file_id", &a.DriveFileID},
	} {
		if err := decode(field.key, field.dest); err != nil {
			return err
		}
	}
	a.Additional = values
	return nil
}
