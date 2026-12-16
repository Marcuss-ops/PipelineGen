// Package artifacts owns script.generate artifact persistence. It is the
// canonical home for the §8.4 multi-artifact shape: script.json plus the
// optional certified final audio and final video. Filesystem I/O belongs here,
// never in the broker-dispatch handler.
//
// JSON-shape invariant: the manifest lists exactly the script JSON plus the
// optional certified final_audio and final_video. The retired scenes sidecar
// and per-scene voiceover re-publication remain intentionally absent.
package artifacts

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"go.uber.org/zap"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/finalization"
	scriptcontract "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/driveurl"
	job "github.com/Marcuss-ops/PipelineGen/internal/kernel/job"
	domainScript "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/script/finaljob"
	filesystem "github.com/Marcuss-ops/PipelineGen/internal/platform/filesystem"
)

// PersistGeneratedArtifacts writes the canonical §8.4 multi-artifact sidecar
// for a script.generate run. The handler invokes this before building the
// manifest. The adapter is the SINGLE canonical home for filesystem ops in this
// pipeline (PR-GODOBJ-4 KILL K1).
//
// All generated files live under the configured persistent temp root, in the
// same root family as worker workspaces.
func PersistGeneratedArtifacts(
	ctx context.Context,
	tempRoot string,
	jobID string,
	result *domainScript.GenerationResult,
	log *zap.Logger,
) ([]job.Artifact, error) {
	return PersistGeneratedArtifactsWithOptions(ctx, tempRoot, jobID, result, PersistOptions{}, log)
}

// PersistOptions controls optional remote delivery while preserving the local
// artifact manifest and bytes.
type PersistOptions struct {
	SkipScriptJSONDrivePublication bool
	// PublishFinalAudioToDrive is the explicit opt-in for the certified master's
	// Drive copy. Default false: a final job hands the certified audio bytes to
	// the Master 51 through the HTTPS ObjectStore handoff, so a Drive upload is
	// a 37–46 MB round-trip with no reader (46 in two days). The artifact stays
	// local and is recorded as delivery_status=local_only.
	PublishFinalAudioToDrive bool
	// PublishFinalVideoToDrive is the explicit opt-in for the composite's Drive
	// copy when the plan did not resolve a delivery folder. Without it (and
	// without render.drive_folder_id) the video stays local; it must never
	// fall back to the youtube_clip catalog folder.
	PublishFinalVideoToDrive bool
	// Delivery is the run's delivery contract (output.delivery). Only `none`
	// changes what is persisted here: required and optional both queue the copy
	// on the deferred publisher, they differ in WHO delivers it (the Master
	// inside the job's path, or the Producer outbox after it).
	Delivery domainScript.DeliverySpec
}

// PersistOptionsFromFlags projects the request-level delivery flags onto the
// persistence options. A nil skip flag means "not stated" and therefore keeps
// the local-only default.
func PersistOptionsFromFlags(skipScriptJSON *bool, publishFinalAudio, publishFinalVideo bool, delivery domainScript.DeliverySpec) PersistOptions {
	options := PersistOptions{
		PublishFinalAudioToDrive: publishFinalAudio,
		PublishFinalVideoToDrive: publishFinalVideo,
		Delivery:                 delivery,
		// An unstated flag means "local only": the builder resolves the
		// pointer for every real request, so nil at this boundary is a caller
		// that did not opt in, not a request to publish.
		SkipScriptJSONDrivePublication: skipScriptJSON == nil || *skipScriptJSON,
	}
	return options
}

// PersistGeneratedArtifactsWithOptions writes the canonical artifact sidecar
// and attaches explicit delivery intent when requested by the job payload.
func PersistGeneratedArtifactsWithOptions(
	ctx context.Context,
	tempRoot string,
	jobID string,
	result *domainScript.GenerationResult,
	options PersistOptions,
	log *zap.Logger,
) ([]job.Artifact, error) {
	if result == nil {
		return nil, nil
	}
	if strings.TrimSpace(tempRoot) == "" {
		return nil, fmt.Errorf("artifacts_persistence: configured persistent temp root is required")
	}

	fs := filesystem.NewOS()
	outDir := workspaceOutputDir(tempRoot, jobID)
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return nil, fmt.Errorf("artifacts_persistence: mkdir %s: %w", outDir, err)
	}

	// The persisted sidecars MUST carry the language they were generated in.
	// It is a routing HINT (never a folder id): the Drive resolver stays the
	// only owner of folder topology.
	language := strings.TrimSpace(result.Language)
	artifacts := make([]job.Artifact, 0, 3)

	scriptArtifact, err := persistScriptJSONArtifact(fs, outDir, jobID, result, language)
	if err != nil {
		return nil, err
	}
	if options.SkipScriptJSONDrivePublication {
		if scriptArtifact.ArtifactMetadata == nil {
			scriptArtifact.ArtifactMetadata = make(map[string]any)
		}
		scriptArtifact.ArtifactMetadata[finalization.DrivePublicationMetadataKey] = finalization.DrivePublicationDisabled
	}
	artifacts = append(artifacts, scriptArtifact)

	if result.AudioMode == "COMBINED_TIMELINE" {
		audioArtifact, err := persistFinalAudioArtifact(outDir, result, language, options.PublishFinalAudioToDrive)
		if err != nil {
			return nil, err
		}
		artifacts = append(artifacts, audioArtifact)
	}

	// The local lane's joined video is the job's deliverable when no remote
	// master exists. A remote master wins when both exist.
	if result.RemoteFinalVideo == nil && result.LocalFinalVideo != nil {
		videoArtifact, err := persistLocalFinalVideoArtifact(jobID, result, language, options.PublishFinalVideoToDrive, options.Delivery)
		if err != nil {
			return nil, err
		}
		artifacts = append(artifacts, videoArtifact)
	}

	if result.RemoteFinalVideo != nil {
		videoArtifact, present, err := persistRemoteFinalVideoArtifact(jobID, result, language, options.PublishFinalVideoToDrive, options.Delivery)
		if err != nil {
			return nil, err
		}
		if present {
			artifacts = append(artifacts, videoArtifact)
		}
	}

	artifacts = attachDeliveryPlacementManifest(artifacts, result)
	return artifacts, nil
}

// attachDeliveryPlacementManifest copies the per-placement certification block
// (voice profile + TTS bytes for every narrated placement, source -> render
// artifact identity for every render variant) into the artifact metadata of
// the script and final video entries. The final video SHA is taken from the
// artifact that is actually being delivered, not from an older receipt.
func attachDeliveryPlacementManifest(artifacts []job.Artifact, result *domainScript.GenerationResult) []job.Artifact {
	if result == nil || len(result.DeliveryManifest) == 0 {
		return artifacts
	}
	finalVideoSHA := ""
	if raw, ok := result.DeliveryManifest["final_video_sha256"].(string); ok {
		finalVideoSHA = strings.ToLower(strings.TrimSpace(raw))
	}
	for _, artifact := range artifacts {
		if artifact.Kind == job.ArtifactKindFinalVideo && strings.TrimSpace(artifact.SHA256) != "" {
			finalVideoSHA = strings.ToLower(strings.TrimSpace(artifact.SHA256))
		}
	}
	manifest := make(map[string]any, len(result.DeliveryManifest))
	for key, value := range result.DeliveryManifest {
		manifest[key] = value
	}
	manifest["final_video_sha256"] = finalVideoSHA
	manifest["final_mp4_sha256"] = finalVideoSHA
	scriptcontract.SealDeliveryPlacementManifest(manifest)
	for index := range artifacts {
		switch artifacts[index].Kind {
		case job.ArtifactKindScriptJSON, job.ArtifactKindFinalVideo:
			if artifacts[index].ArtifactMetadata == nil {
				artifacts[index].ArtifactMetadata = make(map[string]any)
			}
			copied := make(map[string]any, len(manifest))
			for key, value := range manifest {
				copied[key] = value
			}
			artifacts[index].ArtifactMetadata["delivery_manifest"] = copied
		}
	}
	return artifacts
}

// persistScriptJSONArtifact writes the public script.json projection. Local
// paths remain on the in-memory result for the local artifact writer but never
// appear in the serialized contract.
func persistScriptJSONArtifact(fs *filesystem.OS, outDir, jobID string, result *domainScript.GenerationResult, language string) (job.Artifact, error) {
	scriptJSONPath := filepath.Join(outDir, "script.json")
	publicResult := *result
	publicResult.Output.SpecScene = stripVoiceoverLocalPaths(result.Output.SpecScene)
	if publicResult.FinalAudio != nil {
		finalAudio := *publicResult.FinalAudio
		finalAudio.Path = ""
		publicResult.FinalAudio = &finalAudio
	}
	if publicResult.RemoteFinalVideo != nil {
		remote := *publicResult.RemoteFinalVideo
		remote.Path = ""
		publicResult.RemoteFinalVideo = &remote
	}
	scriptData, err := json.MarshalIndent(&publicResult, "", "  ")
	if err != nil {
		return job.Artifact{}, fmt.Errorf("artifacts_persistence: marshal script.json: %w", err)
	}
	if writeErr := os.WriteFile(scriptJSONPath, scriptData, 0o644); writeErr != nil {
		return job.Artifact{}, fmt.Errorf("artifacts_persistence: write script.json: %w", writeErr)
	}
	sha, shaErr := job.ComputeSHA256(fs, scriptJSONPath)
	if shaErr != nil {
		return job.Artifact{}, fmt.Errorf("artifacts_persistence: sha256 script.json: %w", shaErr)
	}
	return job.Artifact{
		ID:               jobID + ":script_json",
		Kind:             job.ArtifactKindScriptJSON,
		Path:             scriptJSONPath,
		Filename:         "script.json",
		MIMEType:         "application/json",
		SizeBytes:        int64(len(scriptData)),
		SHA256:           sha,
		Required:         true,
		DriveLanguage:    language,
		ArtifactMetadata: languageRoutingMetadata(language),
	}, nil
}

// validateCertifiedFinalAudio enforces the canonical copy contract: only a
// certified, byte-verified final mix may be registered as final_audio.
func validateCertifiedFinalAudio(result *domainScript.GenerationResult, fs *filesystem.OS) (os.FileInfo, string, error) {
	audio := result.FinalAudio
	if audio == nil || !audio.CopyEligible || !audio.FinalMix || strings.TrimSpace(audio.Path) == "" {
		return nil, "", fmt.Errorf("artifacts_persistence: combined audio is not certified")
	}
	if audio.Codec != "aac" || !strings.EqualFold(audio.Profile, "LC") || audio.SampleRate != 48000 || audio.Channels != 2 || audio.ChannelLayout != "stereo" || audio.DurationMS <= 0 || audio.Bitrate <= 0 || audio.AudioPlanSHA256 == "" || audio.AudioPlanVersion == "" || audio.AudioContractVersion == "" {
		return nil, "", fmt.Errorf("artifacts_persistence: final audio violates canonical copy contract")
	}
	info, err := os.Stat(audio.Path)
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 {
		return nil, "", fmt.Errorf("artifacts_persistence: certified final audio is unavailable")
	}
	if audio.SizeBytes > 0 && audio.SizeBytes != info.Size() {
		return nil, "", fmt.Errorf("artifacts_persistence: final audio size mismatch")
	}
	sourceSHA, err := job.ComputeSHA256(fs, audio.Path)
	if err != nil {
		return nil, "", fmt.Errorf("artifacts_persistence: sha256 source final audio: %w", err)
	}
	if audio.FinalAudioSHA256 == "" || audio.FinalAudioSHA256 != sourceSHA {
		return nil, "", fmt.Errorf("artifacts_persistence: final audio hash mismatch")
	}
	return info, sourceSHA, nil
}

func persistFinalAudioArtifact(outDir string, result *domainScript.GenerationResult, language string, publishToDrive bool) (job.Artifact, error) {
	fs := filesystem.NewOS()
	sourceInfo, sourceSHA, err := validateCertifiedFinalAudio(result, fs)
	if err != nil {
		return job.Artifact{}, err
	}
	sourceSize := sourceInfo.Size()
	finalPath := filepath.Join(outDir, "final_audio.m4a")
	// Stream the certified master instead of materializing it in RAM. The
	// source digest is already verified above, and the copy is byte-identical
	// by construction.
	if err := copyCertifiedAudio(result.FinalAudio.Path, finalPath); err != nil {
		return job.Artifact{}, fmt.Errorf("artifacts_persistence: copy final audio: %w", err)
	}
	info, err := os.Stat(finalPath)
	if err != nil {
		return job.Artifact{}, fmt.Errorf("artifacts_persistence: stat final audio: %w", err)
	}
	if info.Size() != sourceSize {
		return job.Artifact{}, fmt.Errorf("artifacts_persistence: copied final audio size mismatch")
	}
	result.FinalAudio.Path = finalPath
	result.FinalAudio.SizeBytes = info.Size()
	result.FinalAudio.FinalAudioSHA256 = sourceSHA
	metadata := finalAudioMetadata(result, language)
	// The Drive publication is opt-in. Marking it disabled HERE is what stops
	// the broker from staging a 40 MB copy into the CAS and emitting a
	// finalize.drive_delivery event for a master no consumer reads from Drive.
	// The broker already understands drive_publication=disabled natively.
	if !publishToDrive {
		metadata[finalization.DrivePublicationMetadataKey] = finalization.DrivePublicationDisabled
	}
	return job.Artifact{
		ID: result.FinalAudio.AssetID, Kind: job.ArtifactKindFinalAudio,
		Path: finalPath, Filename: "final_audio.m4a", MIMEType: "audio/mp4",
		SizeBytes: info.Size(), SHA256: sourceSHA, Required: true,
		DriveLanguage:    language,
		ArtifactMetadata: metadata,
	}, nil
}

func finalAudioMetadata(result *domainScript.GenerationResult, language string) map[string]any {
	audio := result.FinalAudio
	metadata := map[string]any{
		"audio_asset_id":         audio.AssetID,
		"drive_file_id":          audio.DriveFileID,
		"audio_contract_version": audio.AudioContractVersion,
		"audio_plan_version":     audio.AudioPlanVersion,
		"audio_plan_sha256":      audio.AudioPlanSHA256,
		"final_audio_sha256":     audio.FinalAudioSHA256,
		"audio_strategy":         "FINAL_AUDIO_COPY",
		"codec":                  audio.Codec, "profile": audio.Profile,
		"sample_rate": audio.SampleRate, "channels": audio.Channels,
		"channel_layout": audio.ChannelLayout,
		"bitrate":        audio.Bitrate, "size_bytes": audio.SizeBytes,
		"duration_ms": audio.DurationMS, "start_pts": audio.StartPTS,
		"final_mix":     audio.FinalMix,
		"copy_eligible": audio.CopyEligible,
	}
	for key, value := range languageRoutingMetadata(language) {
		metadata[key] = value
	}
	return metadata
}

// persistLocalFinalVideoArtifact registers the job's own joined video exactly
// like a remote master, with deferred Drive publication.
func persistLocalFinalVideoArtifact(jobID string, result *domainScript.GenerationResult, language string, publishToDrive bool, delivery domainScript.DeliverySpec) (job.Artifact, error) {
	local := result.LocalFinalVideo
	videoPath := strings.TrimSpace(local.Path)
	if videoPath == "" {
		return job.Artifact{}, fmt.Errorf("artifacts_persistence: local final video has no path")
	}
	info, err := os.Stat(videoPath)
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 {
		return job.Artifact{}, fmt.Errorf("artifacts_persistence: local final video is unavailable at %s", videoPath)
	}
	if local.SizeBytes > 0 && local.SizeBytes != info.Size() {
		return job.Artifact{}, fmt.Errorf("artifacts_persistence: local final video size mismatch")
	}
	videoSHA, err := job.ComputeSHA256(filesystem.NewOS(), videoPath)
	if err != nil {
		return job.Artifact{}, fmt.Errorf("artifacts_persistence: sha256 local final video: %w", err)
	}
	if strings.TrimSpace(local.SHA256) != "" && !strings.EqualFold(strings.TrimSpace(local.SHA256), videoSHA) {
		return job.Artifact{}, fmt.Errorf("artifacts_persistence: local final video hash mismatch")
	}
	metadata := map[string]any{
		"source":       "overlay_join",
		"joined_items": local.JoinedItems,
		"plan_items":   local.PlanItems,
		"width":        local.Width,
		"height":       local.Height,
		"fps":          local.FPS,
		"duration_us":  local.DurationUS,
	}
	// A local joined video is a deliverable only when the caller asked for a
	// Drive copy. Deferring it unconditionally sent 200–452 MB into the CAS and
	// then into the youtube_clip catalog folder, which is where source clips
	// live — never where a finished video belongs.
	drivePublication := resolveFinalVideoDrivePublication(delivery, "", publishToDrive)
	metadata[finalization.DrivePublicationMetadataKey] = drivePublication
	metadata[finalization.DriveDeliveryStateMetadataKey] = driveDeliveryState(drivePublication, result.RemoteFinalVideo)
	for key, value := range languageRoutingMetadata(language) {
		metadata[key] = value
	}
	return job.Artifact{
		ID: jobID + ":final_video", Kind: job.ArtifactKindFinalVideo,
		Path: videoPath, Filename: finaljob.FinalVideoFilename(result.Title),
		MIMEType: "video/mp4", SizeBytes: info.Size(), SHA256: videoSHA,
		Required: true, DriveLanguage: language, ArtifactMetadata: metadata,
	}, nil
}

// persistRemoteFinalVideoArtifact registers the composite master. An empty path
// with a verified direct Drive delivery is the published artifact; an empty
// path with only a downloadable URL is a hard failure; an empty opaque receipt
// carries no artifact. The bool reports whether an artifact was produced.
func persistRemoteFinalVideoArtifact(jobID string, result *domainScript.GenerationResult, language string, publishToDrive bool, delivery domainScript.DeliverySpec) (job.Artifact, bool, error) {
	remote := result.RemoteFinalVideo
	artifactPath := strings.TrimSpace(remote.Path)
	if artifactPath == "" {
		if finalVideoPublishedDirectly(remote) {
			// The Master delivered this exact artifact to Drive, so the Producer
			// holds only the certified identity. The receipt's locator is not the
			// test: a Master may report the delivery without an artifact URL, or
			// with a Drive-scheme locator, and requiring HTTPS here silently
			// dropped the deliverable from the manifest after a successful
			// direct delivery.
			driveLink := strings.TrimSpace(remote.ArtifactURL)
			if !isDriveArtifactURL(driveLink) {
				// A Master artifact locator is not this file's address: it is a
				// transfer URL that expires with the job. Derive the canonical
				// Drive link from the identity the receipt certified.
				driveLink = driveurl.FileURLFromID(strings.TrimSpace(remote.DriveFileID))
			}
			metadata := map[string]any{
				"remote_job_id":                          remote.JobID,
				"artifact_url":                           remote.ArtifactURL,
				"drive_file_id":                          remote.DriveFileID,
				"drive_link":                             driveLink,
				"delivery_status":                        "SUCCEEDED",
				finalization.DrivePublicationMetadataKey: finalization.DrivePublicationPublished,
				// The Master delivered these exact bytes, so the artifact is
				// delivered no matter which contract the run asked for.
				finalization.DriveDeliveryStateMetadataKey: finalization.DriveDeliveryDelivered,
			}
			for key, value := range languageRoutingMetadata(language) {
				metadata[key] = value
			}
			return job.Artifact{
				ID: jobID + ":final_video", Kind: job.ArtifactKindFinalVideo,
				Filename: finaljob.FinalVideoFilename(result.Title), MIMEType: "video/mp4",
				SizeBytes: remote.SizeBytes, SHA256: strings.ToLower(strings.TrimSpace(remote.SHA256)),
				// Required stays false: a required artifact must carry a local
				// path, and this one exists only on Drive. The broker recognizes
				// the published identity instead of staging bytes.
				Required: false, DriveLanguage: language,
				RemoteFileID: remote.DriveFileID, RemoteWebViewLink: driveLink,
				DriveFileID: remote.DriveFileID, DriveLink: driveLink,
				ArtifactMetadata: metadata,
			}, true, nil
		}
		if delivery.ResolveDrive() == domainScript.DriveDeliveryOptional {
			return persistMasterPendingFinalVideoArtifact(jobID, result, language, remote)
		}
		if isHTTPArtifactURL(remote.ArtifactURL) {
			return job.Artifact{}, false, fmt.Errorf("artifacts_persistence: remote final video %s was not downloaded; configure VELOX_ARTIFACT_TOKEN or VELOX_MASTER_ADMIN_TOKEN", remote.JobID)
		}
		return job.Artifact{}, false, nil
	}
	info, err := os.Stat(artifactPath)
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 {
		return job.Artifact{}, false, fmt.Errorf("artifacts_persistence: remote final video is unavailable at %s", artifactPath)
	}
	if remote.SizeBytes > 0 && remote.SizeBytes != info.Size() {
		return job.Artifact{}, false, fmt.Errorf("artifacts_persistence: remote final video size mismatch")
	}
	videoSHA, err := job.ComputeSHA256(filesystem.NewOS(), artifactPath)
	if err != nil {
		return job.Artifact{}, false, fmt.Errorf("artifacts_persistence: sha256 remote final video: %w", err)
	}
	if want := strings.TrimSpace(remote.SHA256); want != "" && !strings.EqualFold(want, videoSHA) {
		return job.Artifact{}, false, fmt.Errorf("artifacts_persistence: remote final video hash mismatch")
	}
	metadata := map[string]any{
		"remote_job_id": remote.JobID,
		"artifact_url":  remote.ArtifactURL,
	}
	// The Drive delivery is strictly conditional: a resolved destination folder
	// (render.drive_folder_id) OR the explicit publish flag. Without one the
	// video stays local — and it is NEVER deferred into the youtube_clip
	// catalog folder, which is a source library, not a delivery surface.
	folderID := strings.TrimSpace(remote.DriveFolderID)
	if folderID != "" {
		metadata["resolved_folder_id"] = folderID
		metadata["drive_folder_id"] = folderID
	}
	publication := resolveFinalVideoDrivePublication(delivery, folderID, publishToDrive)
	metadata[finalization.DrivePublicationMetadataKey] = publication
	metadata[finalization.DriveDeliveryStateMetadataKey] = driveDeliveryState(publication, remote)
	return job.Artifact{
		ID: jobID + ":final_video", Kind: job.ArtifactKindFinalVideo,
		Path: artifactPath, Filename: finaljob.FinalVideoFilename(result.Title),
		MIMEType: "video/mp4", SizeBytes: info.Size(), SHA256: videoSHA,
		Required: true, DriveLanguage: language, ArtifactMetadata: metadata,
	}, true, nil
}

// persistMasterPendingFinalVideoArtifact registers a composite the Master is
// still delivering under `delivery.drive: optional`. The run never pulled the
// bytes back, so this artifact has no local path and no Drive identity yet: what
// it has is the Master's certified digest/size plus the job that owns the
// upload. Recording THAT instead of a deferred local publication is the whole
// point — the deferred intent would need the file on this host, and fetching it
// merely to upload it again is the Master → Producer → Drive double hop.
//
// A receipt with no certified identity cannot describe an artifact, so it is
// reported as absent rather than as an empty promise.
func persistMasterPendingFinalVideoArtifact(jobID string, result *domainScript.GenerationResult, language string, remote *domainScript.RemoteFinalVideoArtifact) (job.Artifact, bool, error) {
	if remote == nil || !validSHA256(remote.SHA256) || remote.SizeBytes <= 0 {
		return job.Artifact{}, false, nil
	}
	metadata := map[string]any{
		"remote_job_id":                            remote.JobID,
		"artifact_url":                             remote.ArtifactURL,
		"delivery_status":                          remote.DeliveryStatus,
		finalization.DrivePublicationMetadataKey:   finalization.DrivePublicationMasterPending,
		finalization.DriveDeliveryStateMetadataKey: driveDeliveryState(finalization.DrivePublicationMasterPending, remote),
	}
	if folderID := strings.TrimSpace(remote.DriveFolderID); folderID != "" {
		metadata["resolved_folder_id"] = folderID
		metadata["drive_folder_id"] = folderID
	}
	for key, value := range languageRoutingMetadata(language) {
		metadata[key] = value
	}
	return job.Artifact{
		ID: jobID + ":final_video", Kind: job.ArtifactKindFinalVideo,
		Filename: finaljob.FinalVideoFilename(result.Title), MIMEType: "video/mp4",
		SizeBytes: remote.SizeBytes, SHA256: strings.ToLower(strings.TrimSpace(remote.SHA256)),
		// Required stays false: a required artifact must carry local bytes, and
		// these bytes were deliberately never materialized on this host. The
		// broker recognizes the Master-pending claim instead of staging a file.
		Required: false, DriveLanguage: language, ArtifactMetadata: metadata,
	}, true, nil
}

// resolveFinalVideoDrivePublication maps the delivery contract and the
// artifact's own asks onto the publication intent the broker understands.
// `none` wins over every other signal: the run explicitly asked for no Drive
// copy, so a folder that routes the run's other artifacts must not resurrect
// one for the composite.
func resolveFinalVideoDrivePublication(delivery domainScript.DeliverySpec, resolvedFolderID string, publishToDrive bool) string {
	if delivery.ResolveDrive() == domainScript.DriveDeliveryNone {
		return finalization.DrivePublicationDisabled
	}
	if strings.TrimSpace(resolvedFolderID) != "" || publishToDrive {
		return finalization.DrivePublicationDeferred
	}
	return finalization.DrivePublicationDisabled
}

// driveDeliveryState normalizes the publication intent into the one word a
// caller reads: where the deliverable is, not what this process planned to do.
// A deferred copy is pending (the Master is uploading it or the Producer outbox
// owns it), and a disabled copy that a provider already rejected is failed
// rather than hidden behind "not required".
func driveDeliveryState(publication string, remote *domainScript.RemoteFinalVideoArtifact) string {
	switch publication {
	case finalization.DrivePublicationPublished:
		return finalization.DriveDeliveryDelivered
	case finalization.DrivePublicationDeferred:
		return finalization.DriveDeliveryPending
	case finalization.DrivePublicationMasterPending:
		if remote != nil && finalVideoDeliveryFailed(remote.DeliveryStatus) {
			return finalization.DriveDeliveryFailed
		}
		return finalization.DriveDeliveryPending
	}
	if remote != nil && finalVideoDeliveryFailed(remote.DeliveryStatus) {
		return finalization.DriveDeliveryFailed
	}
	return finalization.DriveDeliveryNotRequired
}

// finalVideoDeliveryFailed reports a terminal provider refusal of the composite
// delivery. It is deliberately narrower than "not OK": an in-flight delivery
// is pending, not failed.
func finalVideoDeliveryFailed(status string) bool {
	switch strings.ToUpper(strings.TrimSpace(status)) {
	case "FAILED", "BLOCKED_AUTH", "CANCELLED", "CANCELED":
		return true
	default:
		return false
	}
}

// finalVideoPublishedDirectly reports whether the receipt is a verified direct
// Drive delivery of the composite: the Master published the exact bytes this
// receipt certifies, and no Producer-side download/upload remains.
func finalVideoPublishedDirectly(remote *domainScript.RemoteFinalVideoArtifact) bool {
	if remote == nil || !strings.EqualFold(strings.TrimSpace(remote.DeliveryStatus), "SUCCEEDED") {
		return false
	}
	if strings.TrimSpace(remote.DriveFileID) == "" || remote.SizeBytes <= 0 || !validSHA256(remote.SHA256) {
		return false
	}
	return true
}

func validSHA256(value string) bool {
	value = strings.TrimSpace(value)
	if len(value) != 64 {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}

// copyCertifiedAudio materializes a certified final master in the artifact
// output directory without reading it whole into memory. os.Link is the
// zero-copy path when source and destination share a filesystem; the fallback
// streams the bytes.
func copyCertifiedAudio(sourcePath, destPath string) error {
	sourceInfo, err := os.Stat(sourcePath)
	if err != nil {
		return err
	}
	if destinationInfo, statErr := os.Stat(destPath); statErr == nil && os.SameFile(sourceInfo, destinationInfo) {
		// Resume may already point at the canonical output path; never unlink
		// the certified source just to recreate the same directory entry.
		return nil
	}
	if err := os.Remove(destPath); err != nil && !os.IsNotExist(err) {
		return err
	}
	if err := os.Link(sourcePath, destPath); err == nil {
		return nil
	}
	source, err := os.Open(sourcePath)
	if err != nil {
		return err
	}
	defer func() { _ = source.Close() }()
	destination, err := os.OpenFile(destPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(destination, source)
	closeErr := destination.Close()
	if copyErr != nil {
		return copyErr
	}
	return closeErr
}

// languageRoutingMetadata returns the artifact-metadata half of the language
// routing hint. It is empty for an unknown language: the canonical publisher
// must never receive a fabricated default.
func languageRoutingMetadata(language string) map[string]any {
	if strings.TrimSpace(language) == "" {
		return nil
	}
	return map[string]any{"language": language}
}

func stripVoiceoverLocalPaths(in domainScript.SpecSceneOutput) domainScript.SpecSceneOutput {
	out := in
	if len(in.Scenes) == 0 {
		return out
	}
	out.Scenes = make([]domainScript.SpecScene, len(in.Scenes))
	for i, scene := range in.Scenes {
		out.Scenes[i] = scene
		if scene.Bindings.Voiceover != nil {
			binding := *scene.Bindings.Voiceover
			binding.LocalPath = ""
			out.Scenes[i].Bindings.Voiceover = &binding
		}
	}
	return out
}

// workspaceOutputDir returns the job-workspace output directory.
func workspaceOutputDir(tempRoot, jobID string) string {
	return filepath.Join(tempRoot, "pipelinegen", "jobs", jobID, "output")
}

// isDriveArtifactURL reports whether a locator already IS the published Drive
// file. Anything else (including the Master's own artifact URL) is a transfer
// address, not a durable Drive identity.
func isDriveArtifactURL(raw string) bool {
	lower := strings.ToLower(strings.TrimSpace(raw))
	return strings.Contains(lower, "//drive.google.com/") ||
		strings.Contains(lower, "//drive.usercontent.google.com/") ||
		strings.Contains(lower, "//docs.google.com/")
}

// isHTTPArtifactURL reports whether the Master receipt points at bytes the
// Producer must download. Drive URLs are already published; empty or opaque
// URLs carry no downloadable artifact.
func isHTTPArtifactURL(raw string) bool {
	lower := strings.ToLower(strings.TrimSpace(raw))
	return strings.HasPrefix(lower, "https://") || strings.HasPrefix(lower, "http://")
}
