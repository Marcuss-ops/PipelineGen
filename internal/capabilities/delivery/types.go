// Package delivery defines the canonical, configuration-free Drive publish
// contract.
//
// The value vocabulary (DestinationKey, ConflictPolicy, PublishRequest,
// UploadOutcome, PublishResult and DeriveIdempotencyKey) lives in
// internal/kernel/delivery so infrastructure adapters (internal/platform/drive)
// can import it without importing this business capability (AC-05).
// The identifiers below are compile-time aliases: no call site changes.
package delivery

import kerneldelivery "github.com/Marcuss-ops/PipelineGen/internal/kernel/delivery"

type (
	DestinationKey = kerneldelivery.DestinationKey
	ConflictPolicy = kerneldelivery.ConflictPolicy
	PublishRequest = kerneldelivery.PublishRequest
	UploadOutcome  = kerneldelivery.UploadOutcome
	PublishAction  = kerneldelivery.PublishAction
	PublishResult  = kerneldelivery.PublishResult
)

const (
	DestinationYouTubeClip        = kerneldelivery.DestinationYouTubeClip
	DestinationYouTubeAsset       = kerneldelivery.DestinationYouTubeAsset
	DestinationStock              = kerneldelivery.DestinationStock
	DestinationImage              = kerneldelivery.DestinationImage
	DestinationVoiceover          = kerneldelivery.DestinationVoiceover
	DestinationScript             = kerneldelivery.DestinationScript
	DestinationSoundEffect        = kerneldelivery.DestinationSoundEffect
	DestinationSoundEffectSidecar = kerneldelivery.DestinationSoundEffectSidecar
	DestinationDocument           = kerneldelivery.DestinationDocument
	DestinationClipMetadata       = kerneldelivery.DestinationClipMetadata
	DestinationRenderedClip       = kerneldelivery.DestinationRenderedClip
	DestinationAdmin              = kerneldelivery.DestinationAdmin
	ConflictPolicyUnset           = kerneldelivery.ConflictPolicyUnset
	ConflictOverwrite             = kerneldelivery.ConflictOverwrite
	ConflictSkip                  = kerneldelivery.ConflictSkip
	ConflictRename                = kerneldelivery.ConflictRename
	UploadOutcomeUnknown          = kerneldelivery.UploadOutcomeUnknown
	UploadOutcomeCreated          = kerneldelivery.UploadOutcomeCreated
	UploadOutcomeUpdated          = kerneldelivery.UploadOutcomeUpdated
	UploadOutcomeSkipped          = kerneldelivery.UploadOutcomeSkipped
	UploadOutcomeRenamed          = kerneldelivery.UploadOutcomeRenamed
	PublishActionUnknown          = kerneldelivery.PublishActionUnknown
	PublishActionCreated          = kerneldelivery.PublishActionCreated
	PublishActionUpdated          = kerneldelivery.PublishActionUpdated
	PublishActionSkipped          = kerneldelivery.PublishActionSkipped
	PublishActionRenamed          = kerneldelivery.PublishActionRenamed
)

// DeriveIdempotencyKey is re-exported from the kernel contract.
func DeriveIdempotencyKey(destination DestinationKey, artifactID, contentHash string, sourceVersion int64) string {
	return kerneldelivery.DeriveIdempotencyKey(destination, artifactID, contentHash, sourceVersion)
}
