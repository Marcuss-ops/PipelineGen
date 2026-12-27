package finaljob

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	segmentcontract "github.com/Marcuss-ops/PipelineGen/internal/kernel/media/finaljob"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/script/finaljob"
	"github.com/Marcuss-ops/PipelineGen/pkg/urlutil"
)

// Public aliases preserve the scripts API while the versioned wire contract
// and its validation live in the finaljob boundary package.
type FinalJobEnvelopeV1 = finaljob.EnvelopeV1
type FinalJobCompiledPlanV2 = finaljob.CompiledPlanV2
type FinalJobPrepareV1 = finaljob.PrepareV1
type FinalJobDeliveryPlanEntryV1 = finaljob.DeliveryPlanEntryV1
type FinalJobFinalizeV1 = finaljob.FinalizeV1
type FinalJobRuntimeAssetV1 = finaljob.RuntimeAssetV1
type FinalJobRuntimePayloadV1 = finaljob.RuntimePayloadV1
type FinalJobRuntimeAudioV1 = finaljob.RuntimeAudioV1

// FinalVideoFilename is the canonical composite name. The artifact manifest
// and the Master delivery plan both use it, so a directly delivered Drive file
// carries exactly the name the run's certified artifact declares.
func FinalVideoFilename(names ...string) string {
	return finaljob.FinalVideoFilename(names...)
}

// The segment DTOs and the port are owned by the kernel: the platform adapter
// implements the port without importing this business package (RA-15).
type FinalJobVideoSegmentRequest = segmentcontract.VideoSegmentRequest
type FinalJobVideoSegmentPreparer = segmentcontract.VideoSegmentPreparer

// FinalJobVideoSegmentIdentityNegotiator is the optional half of the same port:
// a preparer that can decide, from the source bytes, the single avcC every
// fragment of one handoff carries.
type FinalJobVideoSegmentIdentityNegotiator = segmentcontract.VideoSegmentIdentityNegotiator

const FinalJobEnvelopeSchemaV1 = finaljob.EnvelopeSchemaV1

// BuildFinalJobEnvelopeV1 builds and validates the typed handoff before the
// wiring adapter serializes it for the deployed Master contract.
func BuildFinalJobEnvelopeV1(ctx context.Context, runID string, req contract.GenerateRequest, result *contract.GenerateResult, resolver FinalJobAssetResolver, preparers ...FinalJobVideoSegmentPreparer) (FinalJobEnvelopeV1, error) {
	prepare, finalize, err := buildFinalJobTypedEnvelope(ctx, runID, req, result, resolver, preparers...)
	if err != nil {
		return FinalJobEnvelopeV1{}, err
	}
	// The typed envelopes go straight to the versioned contract: the builder no
	// longer pays one map conversion on the production path. BuildEnvelope still
	// decodes with DisallowUnknownFields, so a key the contract does not own
	// fails closed instead of reaching the Master.
	return finaljob.BuildEnvelope(runID, prepare, finalize)
}

// BuildFinalJobSplitEnvelopeV1 validates a split handoff before either phase
// crosses the Master boundary. The PREPARE plan stays the sealed base plan;
// the FINALIZE document is the base payload plus the late overlay supplement.
func BuildFinalJobSplitEnvelopeV1(runID string, source FinalJobSourceHandoff, finalize finaljob.FinalizeEnvelopeV1, compiledPlan ...FinalJobCompiledPlanV2) (FinalJobEnvelopeV1, error) {
	if strings.TrimSpace(runID) == "" {
		return FinalJobEnvelopeV1{}, fmt.Errorf("final_job split envelope requires a run id")
	}
	var plan FinalJobCompiledPlanV2
	if len(compiledPlan) > 1 {
		return FinalJobEnvelopeV1{}, fmt.Errorf("final_job split accepts at most one prevalidated compiled plan")
	}
	if len(compiledPlan) == 1 {
		plan = compiledPlan[0]
		canonical, err := json.Marshal(plan)
		if err != nil || string(canonical) != source.Prepare.CompiledRenderPlanJSON {
			return FinalJobEnvelopeV1{}, fmt.Errorf("final_job split compiled plan differs from PREPARE bytes")
		}
	} else {
		decoder := json.NewDecoder(strings.NewReader(source.Prepare.CompiledRenderPlanJSON))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&plan); err != nil {
			return FinalJobEnvelopeV1{}, fmt.Errorf("final_job split compiled plan DTO: %w", err)
		}
		if err := decoder.Decode(new(any)); err != io.EOF {
			return FinalJobEnvelopeV1{}, fmt.Errorf("final_job split compiled plan DTO: trailing JSON data")
		}
	}
	envelope := FinalJobEnvelopeV1{
		SchemaVersion: finaljob.EnvelopeSchemaV1,
		RunID:         runID,
		Prepare:       source.Prepare,
		Finalize:      finaljob.FinalizeV1(finalize),
		Plan:          plan,
	}
	if err := envelope.Validate(); err != nil {
		return FinalJobEnvelopeV1{}, err
	}
	return envelope, nil
}

type FinalJobStockFile struct{ ID, Name string }

type FinalJobAssetResolver interface {
	ResolveFinalJobAsset(context.Context, string) (FinalJobRuntimeAssetV1, error)
	// FinalJobPublishedFileSize reports the byte size of a published Drive
	// file. A clip-only scene is sent as the CERTIFIED localized render this
	// pipeline produced (background, watermark and burnt subtitles included),
	// whose bytes already live in Drive: the run result carries its identity
	// and duration, but not its size, so the reference is completed here from
	// the same Drive metadata every other runtime asset uses.
	FinalJobPublishedFileSize(context.Context, string) (int64, error)
}

// FinalJobStockAssetResolver is the sole Drive-backed source path in the final
// job. Other scene and generated assets use ResolveFinalJobAsset's HTTPS flow.
type FinalJobStockAssetResolver interface {
	ResolveFinalJobStockAsset(context.Context, string) (FinalJobRuntimeAssetV1, error)
}

func resolveFinalJobStockAsset(ctx context.Context, resolver FinalJobAssetResolver, id string) (map[string]any, error) {
	if stockResolver, ok := resolver.(FinalJobStockAssetResolver); ok {
		asset, err := stockResolver.ResolveFinalJobStockAsset(ctx, id)
		if err != nil {
			return nil, err
		}
		return asset.Map()
	}
	return resolveFinalJobAsset(ctx, resolver, id)
}

// finalJobStockBindingAsset resolves the stock reference. The binding must
// name the exact clip or Drive file selected for the scene; a folder alone is
// not a concrete visual and cannot be handed to the render worker.
func finalJobStockBindingAsset(ctx context.Context, resolver FinalJobAssetResolver, binding *scriptpkg.StockBinding) (map[string]any, int64, error) {
	AssetID := strings.TrimSpace(binding.AssetID)
	driveLink := strings.TrimSpace(binding.DriveLink)
	if AssetID == "" && driveLink == "" {
		if folderID := strings.TrimSpace(binding.FolderID); folderID != "" {
			return nil, 0, fmt.Errorf("folder-only stock binding %q has no selected clip file; provide asset_id or drive_link", folderID)
		}
		return nil, 0, fmt.Errorf("stock binding has neither a Drive file nor a folder")
	}
	driveID := AssetID
	if driveLink != "" {
		if id, err := urlutil.FileIDFromDriveLink(driveLink); err == nil && strings.TrimSpace(id) != "" {
			driveID = id
		}
	}
	windowMS := binding.DurationMs
	if windowMS <= 0 && binding.EndMs > binding.StartMs {
		windowMS = binding.EndMs - binding.StartMs
	}
	if driveID == "" {
		return nil, 0, fmt.Errorf("stock binding has no usable Drive file identity")
	}
	asset, err := resolveFinalJobStockAsset(ctx, resolver, driveID)
	if err != nil {
		return nil, 0, err
	}
	if asset == nil {
		return nil, 0, fmt.Errorf("stock binding %q resolved no metadata", driveID)
	}
	if windowMS <= 0 {
		if durationUS := finalJobInt64(asset["duration_us"]); durationUS > 0 {
			windowMS = (durationUS + 999) / 1000
		} else {
			windowMS = finalJobInt64(asset["duration_ms"])
		}
	}
	if windowMS <= 0 {
		return nil, 0, fmt.Errorf("stock binding %q has no positive window duration", driveID)
	}
	startMS := binding.StartMs
	delivery := finalJobPlanDelivery()
	frameUS := finaljob.FrameDurationUSAtFPS(1, int64(delivery.FPS.Num), int64(delivery.FPS.Den))
	windowUS := windowMS * 1000
	if windowUS < frameUS {
		// Stock selections can describe a positive millisecond range that still
		// contains no complete output frame. Expand that range to one frame when
		// the source allows it; the Master can only packet-copy whole frames.
		durationUS := finalJobInt64(asset["duration_us"])
		if durationUS <= 0 {
			durationUS = finalJobInt64(asset["duration_ms"]) * 1000
		}
		if durationUS < frameUS {
			return nil, 0, fmt.Errorf("stock binding %q has no complete source frame", driveID)
		}
		startUS := max(int64(0), startMS*1000)
		if startUS+frameUS > durationUS {
			startUS = durationUS - frameUS
		}
		startMS = startUS / 1000
		windowMS = (frameUS + 999) / 1000
	}
	asset["start_ms"] = startMS
	return asset, windowMS, nil
}

func hasFinalJobConcreteStockAsset(binding *scriptpkg.StockBinding) bool {
	return binding != nil && (strings.TrimSpace(binding.AssetID) != "" || strings.TrimSpace(binding.DriveLink) != "")
}

func hasFinalJobStockBinding(binding *scriptpkg.StockBinding) bool {
	return binding != nil && (strings.TrimSpace(binding.FolderID) != "" || hasFinalJobConcreteStockAsset(binding))
}

// finalJobStockPoolFolder selects a shared Drive folder for stock-only requests
// or for pool slots in mixed-media timelines. The shared IsPool predicate owns
// the folder-only inference: checking only the explicit flag sent a folder-only
// binding down the concrete-asset path, where the Master rejected it for having
// no selected file (2026-12-06 validation run, ticket 12/03).
// FinalJobStockPoolFolder is the exported decision the t=0 prewarm path shares
// with the final-job builder. Two folder-selection implementations would drift
// and warm a different folder than the one PREPARE expands.
func FinalJobStockPoolFolder(req contract.GenerateRequest) (string, error) {
	return finalJobStockPoolFolder(req)
}

func finalJobStockPoolFolder(req contract.GenerateRequest) (string, error) {
	folderID := ""
	for _, binding := range req.StockBindings {
		if req.MediaMode != scriptpkg.MediaModeStockOnly && !binding.IsPool() {
			continue
		}
		candidate := strings.TrimSpace(binding.FolderID)
		if candidate == "" && strings.TrimSpace(binding.FolderLink) != "" {
			candidate = urlutil.FolderIDFromDriveLink(binding.FolderLink)
		}
		if candidate == "" {
			continue
		}
		if folderID != "" && folderID != candidate {
			return "", fmt.Errorf("final_job stock pool request references multiple stock folders (%q and %q)", folderID, candidate)
		}
		folderID = candidate
	}
	return folderID, nil
}

func BuildFinalJobPayloads(ctx context.Context, runID string, req contract.GenerateRequest, result *contract.GenerateResult, resolver FinalJobAssetResolver, preparers ...FinalJobVideoSegmentPreparer) (map[string]any, map[string]any, error) {
	return buildFinalJobPayloads(ctx, runID, req, result, resolver, preparers...)
}

// NormalizeFinalJobHTTPSRuntimeAssets validates the remote source locator for
// each asset and keeps the worker-facing URL in its internal-reference form.
// Stock retains its Drive identity; other assets use their content-addressed
// Objectstore identity.
func NormalizeFinalJobHTTPSRuntimeAssets(assets []any) error {
	for i, raw := range assets {
		asset, ok := raw.(map[string]any)
		if !ok {
			return fmt.Errorf("final_job runtime asset %d has an invalid shape", i)
		}
		source := strings.TrimSpace(FinalJobStringValue(asset["source_uri"]))
		if source == "" {
			source = strings.TrimSpace(FinalJobStringValue(asset["url"]))
		}
		if !strings.HasPrefix(strings.ToLower(source), "https://") {
			return fmt.Errorf("final_job runtime asset %q has no HTTPS source_uri", FinalJobStringValue(asset["asset_id"]))
		}
		AssetID := strings.TrimSpace(FinalJobStringValue(asset["asset_id"]))
		if AssetID == "" {
			return fmt.Errorf("final_job runtime asset %d has no immutable asset_id", i)
		}
		asset["source_uri"] = source
		if strings.EqualFold(FinalJobStringValue(asset["role"]), "stock") {
			driveID := strings.TrimSpace(FinalJobStringValue(asset["drive_file_id"]))
			if driveID == "" {
				return fmt.Errorf("final_job stock runtime asset %q has no Drive identity", AssetID)
			}
			asset["url"] = "velox-drive://" + driveID
		} else {
			delete(asset, "drive_file_id")
			asset["url"] = "velox-asset://" + AssetID
		}
	}
	return nil
}

// exposeFinalJobSourceURLs keeps the canonical asset identity in asset_id and
// SHA256 while also placing the already-authorized HTTPS locator in url. Older
// Master 51 deployments resolve worker sources from url and otherwise fall
// back to their local asset bridge; the newer source_uri field remains present
// as the canonical transport field.
func exposeFinalJobTypedSourceURLs(assets []finaljob.RuntimeAssetV1) {
	for index := range assets {
		source := strings.TrimSpace(assets[index].SourceURI)
		if strings.HasPrefix(strings.ToLower(source), "https://") {
			assets[index].URL = source
		}
	}
}

// finalJobInputFor is the narrow read contract of the final-job assembly. The
// payload builder may consume only the certified result surfaces below; every
// other GenerateResult field is intentionally excluded so a phase cannot start
// reading unrelated run state by accident.
func finalJobInputFor(result *contract.GenerateResult) *contract.GenerateResult {
	if result == nil {
		return nil
	}
	return &contract.GenerateResult{
		AudioOutput: contract.AudioOutput{
			CanonicalTimeline: result.CanonicalTimeline,
			// CF-07: the certification gate runs on this projected result.
			// Dropping the compiled audio plan here made every requested SFX
			// look absent even when the master contained its events.
			AudioPlan:  result.AudioOutput.AudioPlan,
			FinalAudio: result.FinalAudio,
		},
		Scenes: result.Scenes,
		// ResolvedScenes carries the pre-coda scene starts. The overlay
		// manifest needs them to shift already-rendered overlay frames onto a
		// timeline whose post-segment coda moved the scene end.
		ResolvedScenes:      result.ResolvedScenes,
		OverlayAudit:        result.OverlayAudit,
		OverlayPlan:         result.OverlayPlan,
		OverlayRender:       result.OverlayRender,
		LocalizedRenders:    result.LocalizedRenders,
		RemoteFinalJob:      result.RemoteFinalJob,
		LocalFinalVideo:     result.LocalFinalVideo,
		FinalJobPreflight:   result.FinalJobPreflight,
		PhraseOverlayBudget: result.PhraseOverlayBudget,
	}
}

func buildFinalJobPayloads(ctx context.Context, runID string, req contract.GenerateRequest, result *contract.GenerateResult, resolver FinalJobAssetResolver, preparers ...FinalJobVideoSegmentPreparer) (map[string]any, map[string]any, error) {
	prepare, finalize, err := buildFinalJobTypedEnvelope(ctx, runID, req, result, resolver, preparers...)
	if err != nil {
		return nil, nil, err
	}
	return finaljob.MasterPayloadsOf(prepare, finalize)
}

// buildFinalJobTypedEnvelope is the single assembly path. Both the typed
// production envelope and the map-shaped split documents are projections of
// this result, so the two callers cannot drift apart.
func buildFinalJobTypedEnvelope(ctx context.Context, runID string, req contract.GenerateRequest, result *contract.GenerateResult, resolver FinalJobAssetResolver, preparers ...FinalJobVideoSegmentPreparer) (finaljob.PrepareV1, finaljob.FinalizeEnvelopeV1, error) {
	input := finalJobInputFor(result)
	stockPoolFolderID, hasFinalAudio, imageRequested, err := finalJobPreflight(ctx, runID, req, input)
	if err != nil {
		return finaljob.PrepareV1{}, finaljob.FinalizeEnvelopeV1{}, err
	}
	builder := newFinalJobSceneBuilder(ctx, req, input, resolver, stockPoolFolderID)
	if err := builder.appendSegments(); err != nil {
		return finaljob.PrepareV1{}, finaljob.FinalizeEnvelopeV1{}, err
	}
	prepare, finalize, err := finalJobFinalizeEnvelope(ctx, runID, req, input, builder, preparers, hasFinalAudio, imageRequested)
	if result != nil {
		// The image-preflight marker is the only write the projection may make;
		// forward it to the durable run result after the handoff is assembled.
		result.FinalJobPreflight = input.FinalJobPreflight
	}
	return prepare, finalize, err
}

// Package-local aliases over the one coercion family. They keep the existing
// final-job call sites readable without maintaining a second implementation.
var (
	finalJobInt64       = finaljob.Int64
	FinalJobStringValue = finaljob.String
	boolValue           = finaljob.Bool
)

func finalJobInt(value any) int {
	return int(finaljob.Int64(value))
}
