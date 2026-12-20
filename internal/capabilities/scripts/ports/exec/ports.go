// Package exec owns the execution-phase ports (render/overlay enqueue,
// localized render, audio publication and execution evidence). It sits below
// scripts/ports so platform adapters can import the thin port surface without
// importing the scripts business package.
package exec

import (
	"context"

	capmodel "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays/model"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	audiocontract "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contracts/audio"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/framegate"
	scriptrunner "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/runner"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	capabilityoverlay "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

type OverlayPrepareEnqueuer interface {
	EnqueuePrepare(context.Context, capabilityoverlay.PrepareRequest) error
}

type OverlayRenderEnqueuer interface {
	EnqueueChrononPlanItems(context.Context, capmodel.OverlayPlan) (contract.RenderReference, error)
}

type LocalizedRenderInput struct {
	RunID       string
	ParentJobID string `json:"parent_job_id,omitempty"`
	JobID       string `json:"job_id,omitempty"`

	SceneID    string
	SceneIndex int
	Language   contract.Language
	Text       string
	Voiceover  contract.AudioReference

	SourceLanguage contract.Language `json:"source_language,omitempty"`
	SourceText     string            `json:"source_text,omitempty"`

	ClipID         string `json:"clip_id,omitempty"`
	ClipAssetID    string `json:"clip_asset_id,omitempty"`
	ClipSHA256     string `json:"clip_sha256,omitempty"`
	ClipDurationMS int64  `json:"clip_duration_ms,omitempty"`
	// MaxDurationMS bounds the RENDER window of a narration-covered clip to the
	// already-sealed scene duration. Without it the worker renders the whole
	// source clip and the excess frames are discarded later (a 50s clip used for
	// a 6–8s context beat was rendered in full, twice). Zero means "no bound".
	MaxDurationMS int64 `json:"max_duration_ms,omitempty"`
	// SourceInMS/SourceOutMS are the source window of this placement. They
	// travel into the localization plan so the render starts at the correct
	// source time and the variant identity includes the window.
	SourceInMS  int64 `json:"source_in_ms,omitempty"`
	SourceOutMS int64 `json:"source_out_ms,omitempty"`
	// PlacementIndex is the 0-based position of this clip inside the scene.
	PlacementIndex   int                `json:"placement_index,omitempty"`
	FrameGateReceipt *framegate.Receipt `json:"framegate_receipt,omitempty"`

	Render   scriptpkg.VideoRenderSpec `json:"render,omitempty"`
	Overlays []LocalizedOverlayLineage `json:"-"`

	// FixedMedia marks an intro/outro fixed clip. Such a clip is a montage of
	// library footage and may legitimately carry no speech: a NO_SPEECH ASR
	// result must produce a clean certified render instead of failing the job.
	// Generated media keeps the fail-closed behaviour.
	FixedMedia bool `json:"-"`

	OnRendered              func(contract.LocalizedRenderResult) error `json:"-"`
	OnRenderReady           func(contract.LocalizedRenderResult) error `json:"-"`
	FinalJob                bool                                       `json:"-"`
	RequiredExtradataSHA256 string                                     `json:"required_extradata_sha256,omitempty"`
	SkipDrivePublication    bool                                       `json:"-"`
	ResumeFrom              *contract.LocalizedRenderResult            `json:"-"`
	// InvalidateCache forces a fresh localized render: staged envelope,
	// durable checkpoint and localization reuse cache are bypassed for this
	// run (targeted invalidation scope "render").
	InvalidateCache bool                                        `json:"-"`
	OnFailed        func(contract.LocalizedRenderFailure) error `json:"-"`
}

type LocalizedOverlayLineage struct {
	RenderJobID        string `json:"render_job_id"`
	PlanFingerprint    string `json:"plan_fingerprint"`
	RenderKey          string `json:"render_key"`
	SourceVideoAssetID string `json:"source_video_asset_id"`
	StartUS            int64  `json:"start_us"`
	EndUS              int64  `json:"end_us"`
}

type LocalizedRenderEnqueuer interface {
	EnqueueLocalizedRender(context.Context, LocalizedRenderInput) error
}

// LocalizedRenderPreflighter validates all plan-bound inputs for one render
// without starting GPU work. Batch callers use it to reject a bad later
// subtitle window before dispatching any render in the wave.
type LocalizedRenderPreflighter interface {
	PreflightLocalizedRender(context.Context, LocalizedRenderInput) error
}

// FrameCertificateReader resolves the current catalog evidence at enqueue
// time, so a Gate1 verdict cannot authorize a changed or stale source.
type FrameCertificateReader interface {
	FrameCertificate(context.Context, string) (framegate.MediaCertificate, bool, error)
}

type LocalizedRenderRecoveryEnqueuer interface {
	UploadRendered(context.Context, LocalizedRenderInput, contract.LocalizedRenderResult) error
}

type CombinedAudioRenderer interface {
	Render(ctx context.Context, plan audio.CompiledAudioPlan, assets audio.ResolvedAudioAssets) (audiocontract.FinalAudioReference, contract.AudioPipelineMetrics, error)
}

type MediaPreflight = scriptrunner.MediaPreflight

type FinalAudioPublishResult struct {
	AssetID     string `json:"audio_asset_id"`
	DriveFileID string `json:"-"`
	DriveLink   string `json:"drive_link"`
}

type FinalAudioPublisher interface {
	PublishFinalAudio(context.Context, string, contract.Language, audiocontract.FinalAudioReference, string) (FinalAudioPublishResult, error)
}

type (
	ExecutionContext  = scriptpkg.ExecutionContext
	ExecutionStep     = scriptpkg.ExecutionStep
	ArtifactOperation = scriptpkg.ArtifactOperation
	ExecutionRecorder = scriptpkg.ExecutionRecorder
)

var NewExecutionContext = scriptpkg.NewExecutionContext

const (
	OperationTranslation = scriptpkg.OperationTranslation
	OperationTTS         = scriptpkg.OperationTTS
	OperationSubtitles   = scriptpkg.OperationSubtitles
	OperationRender      = scriptpkg.OperationRender
	OperationValidation  = scriptpkg.OperationValidation
	OperationDriveUpload = scriptpkg.OperationDriveUpload
)
