package adapters

import (
	"context"
	"encoding/json"

	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/assets/persistence"
	cliprender "github.com/Marcuss-ops/PipelineGen/internal/capabilities/cliprender"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/mediaregistry"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset/detail"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
	kernelmedia "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/delivery"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/media/assemblyready"
	"github.com/Marcuss-ops/PipelineGen/pkg/textutil"
	"go.uber.org/zap"
)

// ClipRenderPublisher is the composition-root adapter for the final render
// boundary. Drive publication goes through delivery.Publisher; the derived
// asset and its location are committed through the canonical AssetCommitter.
//
// Every boundary step (hash, upload video, upload sidecar, taxonomy resolve,
// PostgreSQL commit) is logged with structured zap entries and timed so the
// pipelinegen call chain can be reconstructed from logs alone.
type ClipRenderPublisher struct {
	drive             delivery.Publisher
	committer         persistence.AssetCommitter
	log               *zap.Logger
	asyncStagingRoot  string
	subtitleArtifacts detail.SubtitleArtifactRepository
	// deliveryMode is "drive" (default), "object_store" or "both" (CR-19).
	// In object_store mode no Drive publisher/folder/outbox is required: the
	// certified RenderingGen locator is committed as the primary location and
	// the authenticated media route serves the bytes.
	deliveryMode string
}

const (
	deliveryModeDrive       = "drive"
	deliveryModeObjectStore = "object_store"
	deliveryModeBoth        = "both"
)

// SetDeliveryMode selects the publication destination. Unknown values are a
// configuration error, never a silent fallback to Drive.
func (p *ClipRenderPublisher) SetDeliveryMode(mode string) error {
	if p == nil {
		return errors.New("clip.render publisher: nil publisher")
	}
	switch mode = strings.ToLower(strings.TrimSpace(mode)); mode {
	case "", deliveryModeDrive:
		p.deliveryMode = deliveryModeDrive
	case deliveryModeObjectStore, deliveryModeBoth:
		p.deliveryMode = mode
	default:
		return fmt.Errorf("clip.render publisher: invalid delivery mode %q", mode)
	}
	return nil
}

func (p *ClipRenderPublisher) mode() string {
	if p == nil || strings.TrimSpace(p.deliveryMode) == "" {
		return deliveryModeDrive
	}
	return p.deliveryMode
}

// SetSubtitleArtifactRepository attaches the canonical ASS artifact registry.
func (p *ClipRenderPublisher) SetSubtitleArtifactRepository(repo detail.SubtitleArtifactRepository) {
	if p != nil {
		p.subtitleArtifacts = repo
	}
}

// SetAsyncDriveStagingRoot configures the durable root used to detach an
// asynchronous clip artifact from the per-job workspace. The workspace is
// cleaned as soon as the job finishes; this root must therefore be outside it.
func (p *ClipRenderPublisher) SetAsyncDriveStagingRoot(root string) {
	if p != nil {
		p.asyncStagingRoot = strings.TrimSpace(root)
	}
}

// NewClipRenderPublisher builds the publisher; log is required so each
// publication phase is observable.
func NewClipRenderPublisher(drive delivery.Publisher, committer persistence.AssetCommitter, log *zap.Logger) (*ClipRenderPublisher, error) {
	if drive == nil || committer == nil {
		return nil, errors.New("clip.render publisher: Drive publisher and asset committer are required")
	}
	if log == nil {
		log = zap.NewNop()
	}
	return &ClipRenderPublisher{drive: drive, committer: committer, log: log, deliveryMode: deliveryModeDrive}, nil
}

// NewClipRenderPublisherWithMode builds a publisher in an explicit delivery
// mode. It is the CR-19 constructor: object_store does not require a Drive
// publisher at all, so the composition root can start without Google Drive.
func NewClipRenderPublisherWithMode(drive delivery.Publisher, committer persistence.AssetCommitter, mode string, log *zap.Logger) (*ClipRenderPublisher, error) {
	if committer == nil {
		return nil, errors.New("clip.render publisher: asset committer is required")
	}
	if log == nil {
		log = zap.NewNop()
	}
	p := &ClipRenderPublisher{drive: drive, committer: committer, log: log}
	if err := p.SetDeliveryMode(mode); err != nil {
		return nil, err
	}
	if p.mode() != deliveryModeObjectStore && drive == nil {
		return nil, errors.New("clip.render publisher: Drive publisher is required outside object_store delivery")
	}
	return p, nil
}

// publishPhase is a per-boundary-step diagnostic trace (hash, video upload,
// sidecar upload, taxonomy, commit) emitted at Debug. The canonical operator
// events for a published clip are the single `clip.render.publish.completed`
// line below plus the worker's `clip.render.job.completed`; at Info this
// helper cost ~6 lines of log per clip for facts the publication metrics and
// RunReport already own.
func (p *ClipRenderPublisher) publishPhase(phase, runID string, fields ...zap.Field) {
	all := append([]zap.Field{
		zap.String("subsystem", "clip_render_publish"),
		zap.String("phase", phase),
		zap.String("run_id", runID),
	}, fields...)
	p.log.Debug("clip.render.publish.phase", all...)
}

// clipRenderAssemblyMetadata records the output certificate checked by
// worker_completion before publication. The marker names the RenderingGen
// contract boundary explicitly; it does not claim these facts came from
// ffprobe.
func clipRenderAssemblyMetadata(in cliprender.RenderPublishInput) map[string]any {
	// The contract may name either certified decoder configuration: the
	// renderer can publish the canonical libx264 lane or the measured fixed-GOP
	// NVENC lane. What the certificate must not do is name a third avcC, which
	// no gate downstream would accept.
	if in.Contract == nil || in.Outcome == nil || !in.Contract.AssemblyReady ||
		in.Contract.ID != kernelmedia.AssemblyMediaContractID ||
		!kernelmedia.IsCertifiedVideoExtradata(in.Contract.VideoExtradataSHA256) {
		return nil
	}
	probe, err := cliprender.OutputProbeFromCertified(in.Outcome)
	if err != nil || cliprender.ValidateContract(in.Contract, probe) != nil {
		return nil
	}
	certified := cliprender.RenderOutcomeFacts(in.Outcome)
	if certified == nil || !in.Outcome.CopyEligible || !in.Outcome.FirstFrameKeyframe || !in.Outcome.ClosedGOP {
		return nil
	}
	c := in.Contract
	facts := assemblyready.VideoFacts{
		Codec:              c.VideoCodec,
		Profile:            c.VideoProfile,
		Width:              c.Width,
		Height:             c.Height,
		PixelFormat:        c.PixelFormat,
		FPSNum:             c.FPS.Num,
		FPSDen:             c.FPS.Den,
		SARNum:             c.SAR.Num,
		SARDen:             c.SAR.Den,
		TimeBaseNum:        c.VideoTimeBase.Num,
		TimeBaseDen:        c.VideoTimeBase.Den,
		ColorRange:         c.ColorRange,
		ColorSpace:         c.ColorSpace,
		ColorTransfer:      c.ColorTransfer,
		ColorPrimaries:     c.ColorPrimaries,
		FieldOrder:         c.FieldOrder,
		ExtradataSHA256:    c.VideoExtradataSHA256,
		GOPFrames:          c.KeyframeInterval,
		GOPAligned:         certified.KeyframeInterval == c.KeyframeInterval && c.KeyframeInterval == kernelmedia.CanonicalVideoGOP,
		FirstFrameKeyframe: in.Outcome.FirstFrameKeyframe,
		ClosedGOP:          in.Outcome.ClosedGOP && c.ClosedGOP,
	}
	if level, parseErr := strconv.ParseFloat(c.VideoLevel, 64); parseErr == nil {
		facts.Level = int(level * 10)
	}
	if c.BFrames == 0 && facts.ClosedGOP {
		facts.HasBFrames = 0
	} else if c.BFrames > 0 {
		facts.HasBFrames = c.BFrames
	}
	metadata := make(map[string]any, len(facts.Metadata())+2)
	for key, value := range facts.Metadata() {
		metadata[key] = value
	}
	metadata[assemblyready.MetaVideoProbe] = "clip.render.output_contract"
	metadata["video_contract_id"] = c.ID
	return metadata
}

// publishMetrics tracks the wall-clock duration of each publish phase.
type publishMetrics struct {
	HashMS               int64 `json:"hash_ms"`
	VideoUploadMS        int64 `json:"video_upload_ms"`
	SidecarUploadMS      int64 `json:"sidecar_upload_ms"`
	TaxonomyResolveMS    int64 `json:"taxonomy_resolve_ms"`
	AssetCommitMS        int64 `json:"asset_commit_ms"`
	TotalMS              int64 `json:"total_ms"`
	VideoUploadSucceeded bool  `json:"video_upload_succeeded"`
	SidecarUploaded      bool  `json:"sidecar_upload_succeeded"`
}

func (p *ClipRenderPublisher) Publish(ctx context.Context, in cliprender.RenderPublishInput) (*cliprender.RenderPublishResult, error) {
	if p == nil || p.committer == nil {
		return nil, fmt.Errorf("clip.render publisher: asset committer is required")
	}
	mode := p.mode()
	// Per-request delivery policy. "required" is a promise that a Drive
	// delivery intent is committed, so a deployment without Drive wiring must
	// fail the request instead of silently publishing object-store only.
	switch strings.ToLower(strings.TrimSpace(in.DrivePolicy)) {
	case cliprender.DeliveryDriveNone:
		mode = deliveryModeObjectStore
	case cliprender.DeliveryDriveRequired:
		if p.drive == nil || mode == deliveryModeObjectStore {
			return nil, fmt.Errorf("clip.render publisher: destination.drive=required but this deployment has no Drive delivery wiring (mode=%s)", mode)
		}
	case "":
		// Deployment default.
	default:
		// Optional and any value validated at the edge: keep the mode.
	}
	if mode != deliveryModeObjectStore && p.drive == nil {
		return nil, fmt.Errorf("clip.render publisher: Drive publisher is required for %s delivery", mode)
	}
	if in.Outcome == nil {
		return nil, fmt.Errorf("clip.render publisher: outcome is required")
	}
	if mode != deliveryModeObjectStore && in.DriveFolderID == "" {
		return nil, fmt.Errorf("clip.render publisher: destination folder is required for %s delivery", mode)
	}
	// Locator-first: the artifact is either a local path (a consumer
	// materialized it) or a certified object-store locator. At least one must
	// be present; the Drive outbox streams from the locator when there is no
	// local copy.
	if strings.TrimSpace(in.OutputPath) == "" && strings.TrimSpace(in.ArtifactURL) == "" {
		return nil, fmt.Errorf("clip.render publisher: output path or artifact locator is required")
	}
	metrics := publishMetrics{}
	started := time.Now()
	runID := in.RunID

	p.publishPhase("start", runID,
		zap.String("output_path", in.OutputPath),
		zap.String("drive_folder_id", in.DriveFolderID),
		zap.String("source_asset_id", in.SourceAssetID),
		zap.Int64("outcome_size_bytes", in.Outcome.SizeBytes),
		zap.Bool("has_subtitles", in.Subtitles != nil),
	)

	// ── Phase 1: adopt the caller-certified artifact digest ───────────
	// The render boundary already certified these exact bytes: the
	// RenderingGen download computed SHA-256 while streaming the artifact to
	// disk (and verified it against the queue's expected digest), and the
	// overlay compositor digested its own encode. Re-reading the file here was
	// a third full pass over the same bytes on the render critical path.
	// Fail-closed: an artifact published without a certified digest is a typed
	// error — the publisher never silently re-hashes what the caller claimed.
	contentHash := strings.ToLower(strings.TrimSpace(in.CertifiedSHA256))
	size := in.CertifiedSizeBytes
	if contentHash == "" {
		p.publishPhase("certified_digest_missing", runID, zap.String("output_path", in.OutputPath))
		return nil, fmt.Errorf("publish rendered clip: certified SHA-256 missing for %s (the producing boundary must certify the artifact)", in.OutputPath)
	}
	if size <= 0 {
		p.publishPhase("certified_size_missing", runID,
			zap.String("output_path", in.OutputPath), zap.String("sha256", contentHash))
		return nil, fmt.Errorf("publish rendered clip: certified size missing for %s", in.OutputPath)
	}
	// No hash pass ran, so the phase carries no measured work. HashMS stays 0
	// (a real zero, not NOT_INSTRUMENTED): the certified digest replaced the
	// read instead of hiding it.
	metrics.HashMS = 0
	assetID := cliprenderAssetID(contentHash, in.DriveFolderID)

	ext := artifactExtension(in.OutputPath, in.ArtifactContentType, in.ArtifactURL)
	base := assetID
	if strings.TrimSpace(in.SourceTitle) != "" {
		safeTitle := textutil.SanitizeFilename(in.SourceTitle)
		if safeTitle != "" && safeTitle != "unnamed" {
			base = safeTitle
		}
	}
	// Multilingual fan-out discriminator. The SAME source clip is rendered once
	// per language and every variant shares the source title, so without a
	// language suffix all variants resolve to ONE Drive filename and each
	// upload overwrites the previous one — only the last language survived the
	// publication. The suffix mirrors the canonical voiceover
	// "{slug}_{lang}" filename convention and keeps one distinct artifact per
	// (clip, language). A non-localized render carries no language and keeps its
	// historical filename verbatim.
	if tag := languageFilenameTag(in.Transcript); tag != "" {
		base += "_" + tag
	}
	driveFilename := base + ext

	// Subtitle sidecars are uploaded ONLY when explicitly in sidecar mode.
	// Burned subtitles are already baked into video frames and must never be uploaded as .ass files to Drive.
	hasSubtitleSidecar := in.Subtitles != nil && in.Subtitles.Mode == cliprender.SubtitlesModeSidecar
	p.publishPhase("hash_done", runID,
		zap.String("content_hash", contentHash),
		zap.Int64("size_bytes", size),
		zap.String("asset_id", assetID),
		zap.String("drive_filename", driveFilename),
		zap.Bool("has_subtitle_sidecar", hasSubtitleSidecar),
		// The artifact's media duration, not the hash-phase wall. The old
		// metrics.HashMS field made every healthy clip log duration_ms:0 and
		// hid the derived-duration contract from operators.
		zap.Int64("duration_ms", int64(in.Outcome.DurationSec*1000)),
	)
	if mode == deliveryModeObjectStore {
		return p.publishObjectStore(ctx, in, started, metrics.HashMS, contentHash, size, assetID, driveFilename, hasSubtitleSidecar)
	}
	// Clip publication is UNCONDITIONALLY asynchronous: the rendered asset and
	// a durable Drive-delivery intent are committed together, and the outbox
	// consumer owns the later upload. The synchronous Drive branch (and the
	// ClipAsyncDriveEnabled flag that selected it) was DELETED in the
	// 2026-09-13 audit — a Google Drive round-trip must never sit on the render
	// critical path, and there is deliberately no synchronous fallback left to
	// select by accident.
	return p.publishAsyncDrive(ctx, in, started, metrics.HashMS, contentHash, size, assetID, driveFilename, hasSubtitleSidecar)
}

// objectStorageLocation is the canonical primary location for object-store
// delivery: ContentSHA256 + FileSizeBytes are the certified bytes, and URI is
// the object-store locator the authenticated content route proxies.
func objectStorageLocation(in cliprender.RenderPublishInput, contentHash string, size int64, primary bool) persistence.LocationCommit {
	mime := strings.TrimSpace(in.ArtifactContentType)
	if mime == "" {
		mime = "video/mp4"
	}
	return persistence.LocationCommit{
		Kind:          "object_storage",
		Provider:      "renderinggen",
		ExternalID:    strings.TrimSpace(in.ArtifactStorageKey),
		URI:           strings.TrimSpace(in.ArtifactURL),
		DownloadURL:   strings.TrimSpace(in.ArtifactURL),
		MimeType:      mime,
		FileSizeBytes: size,
		ContentSHA256: contentHash,
		IsPrimary:     primary,
	}
}

// cliprenderAssetID scopes the derived asset identity by DELIVERY DESTINATION
// (CRA-05). The bytes are content-addressed, but the delivery row is not: the
// Drive outbox later patches drive_file_id/link/status by AssetID, so two
// destinations sharing one id would overwrite each other's locator. Scoping the
// id gives each destination its own media row and makes re-delivery to A
// invisible to B. An empty destination (object_store delivery) keeps the
// historical content-only id.
func cliprenderAssetID(contentHash, driveFolderID string) string {
	hash := strings.ToLower(strings.TrimSpace(contentHash))
	folder := strings.TrimSpace(driveFolderID)
	if folder == "" {
		return "cliprender_" + hash[:24]
	}
	scoped := digest.SHA256Bytes([]byte("cliprender-asset-v1|" + hash + "|drive:" + folder))
	return "cliprender_" + scoped[:24]
}

// languageFilenameTag returns the filename discriminator for a render's
// language track. It returns "" when the render carries no language (or an
// undetermined one), so a plain single-language render keeps the filename it
// has always published.
func languageFilenameTag(transcript *cliprender.TranscriptResult) string {
	if transcript == nil {
		return ""
	}
	tag := textutil.SanitizeFilename(strings.TrimSpace(transcript.Language))
	if tag == "" || tag == "unnamed" || tag == "und" {
		return ""
	}
	return tag
}

// clipSearchText composes the lexical/semantic search_text for a derived clip
// render. It is the value the media SSOT stores and the index worker embeds, so
// an empty result is a fail-closed dead-letter rather than a silent miss. The
// clip's own spoken content is the strongest searchable signal, so the human
// source title, the language and the (translated) transcript text are all
// included, in that order.
func clipSearchText(sourceTitle string, transcript *cliprender.TranscriptResult) string {
	lang, body := "", ""
	if transcript != nil {
		lang = strings.TrimSpace(transcript.Language)
		body = transcript.Text
	}
	parts := make([]string, 0, 3)
	for _, p := range []string{sourceTitle, lang, body} {
		if p = strings.Join(strings.Fields(p), " "); p != "" {
			parts = append(parts, p)
		}
	}
	text := strings.Join(parts, " ")
	// search_text is an index input, not a document store: bound it so a long
	// transcript cannot bloat every media_assets row.
	const maxSearchTextRunes = 2000
	if utf8.RuneCountInString(text) > maxSearchTextRunes {
		text = string([]rune(text)[:maxSearchTextRunes])
	}
	return text
}

// publishAsyncDrive completes the local, durable half of publication and
// emits a transactionally-persisted Drive intent. The intent is a BUNDLE: the
// rendered video plus, when the request selected sidecar subtitles, the
// compiled ASS artifact. Both artifacts are detached from the per-job
// workspace before the commit, so the outbox consumer can drain long after the
// workspace has been cleaned.
func (p *ClipRenderPublisher) publishAsyncDrive(
	ctx context.Context,
	in cliprender.RenderPublishInput,
	started time.Time,
	hashMS int64,
	contentHash string,
	size int64,
	assetID, driveFilename string,
	hasSubtitleSidecar bool,
) (*cliprender.RenderPublishResult, error) {
	// Locator-first: only a locally materialized artifact is staged. The
	// canonical path carries no local bytes, so there is nothing to copy and
	// the outbox consumer streams from ArtifactURL.
	stagedPath := ""
	if strings.TrimSpace(in.OutputPath) != "" {
		staged, err := p.stageAsyncArtifact(in.OutputPath, assetID, size)
		if err != nil {
			return nil, fmt.Errorf("stage rendered artifact for asynchronous Drive delivery: %w", err)
		}
		stagedPath = staged
	}
	sidecar, err := p.stageAsyncSubtitle(in, assetID, hasSubtitleSidecar)
	if err != nil {
		return nil, err
	}
	taxonomyStart := time.Now()
	taxonomy, err := mediaregistry.ResolveTaxonomy(mediaregistry.TaxonomyInput{
		AssetID: assetID, Provider: "pipelinegen", MediaType: mediaregistry.MediaVideo,
		AssetKind: mediaregistry.AssetRenderedVideo,
	})
	taxonomyMS := time.Since(taxonomyStart).Milliseconds()
	if err != nil {
		return nil, fmt.Errorf("resolve rendered taxonomy: %w", err)
	}

	payload := cliprender.ClipRenderDriveDeliveryRequest{
		SchemaVersion: "clip.render.drive_delivery.v1",
		AssetID:       assetID, RunID: in.RunID, SourceAssetID: in.SourceAssetID,
		LocalPath: stagedPath, Filename: driveFilename,
		StorageKey: in.ArtifactStorageKey, ArtifactURL: in.ArtifactURL, ContentType: in.ArtifactContentType,
		FolderID: in.DriveFolderID, ContentHash: contentHash, SizeBytes: size,
		Sidecar: sidecar,
	}
	// Durability invariant: the committed row must describe bytes a later outbox
	// consumer can actually obtain. An intent with neither a staged local copy
	// nor a certified locator committed a media_assets row the remote resolver
	// could not read once the per-job temp workspace had been cleaned — the
	// cliprender card failure of 2026-11-14.
	if err := validateDeliveryIntent(payload, stagedPath); err != nil {
		return nil, fmt.Errorf("clip.render publisher: %w", err)
	}
	payloadJSON, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("marshal Drive delivery intent: %w", err)
	}
	keyDigest := digest.SHA256Bytes([]byte(assetID + "|" + contentHash + "|" + in.DriveFolderID))
	var locations []persistence.LocationCommit
	if p.mode() == deliveryModeBoth {
		// `both` keeps Drive as the consumer-facing primary; the object-store
		// row is the durable secondary copy used by the content route.
		locations = append(locations, objectStorageLocation(in, contentHash, size, false))
	}
	metadataExtra := map[string]any{
		"source_asset_id": in.SourceAssetID, "plan_run_id": in.RunID,
		"delivery_status": "pending", "drive_folder_id": in.DriveFolderID,
	}
	for key, value := range clipRenderAssemblyMetadata(in) {
		metadataExtra[key] = value
	}
	commitRequest := persistence.AssetCommitRequest{
		AssetID: assetID, Source: "clip.render", Name: driveFilename, Locations: locations,
		// The derived asset MUST carry a search_text: the index worker reads it
		// back to embed the asset, and an empty value makes the embedder fail
		// closed, so every render dead-lettered asset.index.requested (delivered
		// to Drive but never searchable). See clipSearchText.
		SearchText: clipSearchText(in.SourceTitle, in.Transcript),
		Filename:   driveFilename, MediaType: "video", Category: "clip-render",
		DurationMs: int64(in.Outcome.DurationSec * 1000), ContentHash: contentHash,
		LifecycleState: "ACTIVE", IndexState: "DISCOVERED", LocalPath: stagedPath,
		FolderID: in.DriveFolderID, SourceURL: in.SourceAssetID,
		AssetVersion: contentHash, Rendition: "rendered", Title: driveFilename,
		SourceProvider: "pipelinegen", Taxonomy: taxonomy,
		Metadata: persistence.TypedMetadata{Title: driveFilename, Origin: "clip.render", SourceVersion: contentHash,
			PublishAction: "clip.render", SizeBytes: size, Extra: metadataExtra},
		EmitIndexEvent: true,
		AdditionalOutboxEvents: []persistence.OutboxEvent{{
			EventType:   cliprender.EventClipRenderDriveDeliveryRequested,
			AggregateID: assetID, AggregateType: "media_asset",
			PayloadJSON: string(payloadJSON), EventKey: "clip-render-drive:" + keyDigest,
		}},
	}
	commitStart := time.Now()
	_, err = p.committer.CommitAsset(ctx, commitRequest)
	commitMS := time.Since(commitStart).Milliseconds()
	if err != nil {
		return nil, fmt.Errorf("commit rendered asset with Drive intent: %w", err)
	}

	metrics := &cliprender.PublicationMetrics{
		HashMS: hashMS, TaxonomyResolveMS: taxonomyMS, AssetCommitMS: commitMS,
		TotalMS: time.Since(started).Milliseconds(),
	}
	p.publishPhase("drive_queued", in.RunID,
		zap.String("asset_id", assetID), zap.String("event_type", cliprender.EventClipRenderDriveDeliveryRequested),
		zap.Int64("duration_ms", metrics.TotalMS), zap.Int64("drive_upload_ms", -1),
	)
	result := &cliprender.RenderPublishResult{
		AssetID: assetID, DrivePending: true, DeliveryStatus: "pending", SizeBytes: size, Publish: metrics,
	}
	if p.mode() == deliveryModeBoth {
		result.ContentURL = clipContentURL(assetID)
	}
	return result, nil
}

// clipContentURL is the canonical authenticated content route (CR-19).
func clipContentURL(assetID string) string {
	return cliprender.AssetContentURL(assetID)
}

// publishObjectStore commits the certified RenderingGen locator as the PRIMARY
// asset location and emits NO Drive intent. The render boundary already put the
// bytes in the object store; staging a second local copy and scheduling a Drive
// upload were the 403,5 MB/run the ticket removes.
func (p *ClipRenderPublisher) publishObjectStore(
	ctx context.Context,
	in cliprender.RenderPublishInput,
	started time.Time,
	hashMS int64,
	contentHash string,
	size int64,
	assetID, driveFilename string,
	hasSubtitleSidecar bool,
) (*cliprender.RenderPublishResult, error) {
	if strings.TrimSpace(in.ArtifactURL) == "" || strings.TrimSpace(in.ArtifactStorageKey) == "" {
		return nil, fmt.Errorf("clip.render publisher: object_store delivery requires a certified storage key and artifact URL")
	}
	// A sidecar subtitle has no certified object-store locator in this request;
	// dropping it silently would ship a clip that declared subtitles and lost
	// them. Fail closed instead.
	if hasSubtitleSidecar {
		return nil, fmt.Errorf("clip.render publisher: object_store delivery does not support subtitle sidecars yet (use drive or both)")
	}
	taxonomyStart := time.Now()
	taxonomy, err := mediaregistry.ResolveTaxonomy(mediaregistry.TaxonomyInput{
		AssetID: assetID, Provider: "pipelinegen", MediaType: mediaregistry.MediaVideo,
		AssetKind: mediaregistry.AssetRenderedVideo,
	})
	taxonomyMS := time.Since(taxonomyStart).Milliseconds()
	if err != nil {
		return nil, fmt.Errorf("resolve rendered taxonomy: %w", err)
	}
	contentURL := clipContentURL(assetID)
	metadataExtra := map[string]any{
		"source_asset_id": in.SourceAssetID, "plan_run_id": in.RunID,
		"delivery_status": "not_required", "content_url": contentURL,
	}
	for key, value := range clipRenderAssemblyMetadata(in) {
		metadataExtra[key] = value
	}
	commitRequest := persistence.AssetCommitRequest{
		AssetID: assetID, Source: "clip.render", Name: driveFilename,
		SearchText: clipSearchText(in.SourceTitle, in.Transcript),
		Filename:   driveFilename, MediaType: "video", Category: "clip-render",
		DurationMs: int64(in.Outcome.DurationSec * 1000), ContentHash: contentHash,
		LifecycleState: "ACTIVE", IndexState: "DISCOVERED",
		SourceURL: in.SourceAssetID, AssetVersion: contentHash, Rendition: "rendered",
		Title: driveFilename, SourceProvider: "pipelinegen", Taxonomy: taxonomy,
		Locations: []persistence.LocationCommit{objectStorageLocation(in, contentHash, size, true)},
		Metadata: persistence.TypedMetadata{Title: driveFilename, Origin: "clip.render", SourceVersion: contentHash,
			PublishAction: "clip.render", SizeBytes: size, Extra: metadataExtra},
		EmitIndexEvent: true,
	}
	commitStart := time.Now()
	if _, err := p.committer.CommitAsset(ctx, commitRequest); err != nil {
		return nil, fmt.Errorf("commit rendered asset with object-store location: %w", err)
	}
	metrics := &cliprender.PublicationMetrics{
		HashMS: hashMS, TaxonomyResolveMS: taxonomyMS,
		AssetCommitMS: time.Since(commitStart).Milliseconds(),
		TotalMS:       time.Since(started).Milliseconds(),
	}
	p.publishPhase("object_store_committed", in.RunID,
		zap.String("asset_id", assetID), zap.String("content_url", contentURL),
		zap.String("storage_key", in.ArtifactStorageKey), zap.Int64("duration_ms", metrics.TotalMS))
	return &cliprender.RenderPublishResult{
		AssetID: assetID, SizeBytes: size, DeliveryStatus: "not_required",
		ContentURL: contentURL, Publish: metrics,
	}, nil
}
