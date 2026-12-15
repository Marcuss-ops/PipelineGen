// Package scriptgeneration — public_aliases.go is the single public facade
// over the split subpackages (contract, audio, clips, modelvalues, overlayproject,
// phrases, semantics, timeline, finaljob, renderqueue, renderunits, runstate,
// vidrush, workunits).
//
// The root is the public surface of script generation: consumers (adapters,
// platform/media/rustexec, app wiring) name these symbols as scriptgen.X. The
// aliases keep that surface stable while the behaviour lives in the subpackages,
// so the dependency runs root -> leaf and never leaf -> root. This file used to
// be split in two arbitrary "group A"/"group B" halves, which bought nothing and
// pushed the package over its file budget.
package scriptgeneration

import (
	"context"
	"time"

	capmodel "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays/model"
	audio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/audio"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/clips"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	finaljob "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/finaljob"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/modelvalues"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/overlayproject"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/phrases"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/renderqueue"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/renderunits"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/runstate"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/semantics"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/timeline"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/vidrush"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/workunits"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// Package scriptgeneration — audio_aliases.go: facade for the audio stage
// extracted into scripts/audio and scripts/timeline.
//
// The root is the public surface of script generation: consumers
// (adapters, platform/media/rustexec, app wiring) name these symbols as
// scriptgen.X. The aliases keep that surface stable while the code that
// owns the behaviour lives in the subpackages, so the dependency runs
// root → audio, never audio → root.
//
// Extracted 2026-11-23: audio_prefetch.go and audio_timeline.go moved to
// scripts/audio (prefetch.go, canonical_timeline.go), while the pure
// scene→timeline projection (resolved_scene.go) and the freeze-tail policy
// moved to scripts/timeline. The subpackages import only contract and the
// audio value package, so a consumer of the timeline no longer needs the
// whole root.

// Pure domain model values, owned by scripts/modelvalues since the overlay-plan
// extraction so the root and overlayplan share one definition without a cycle.
const (
	SourceText     = modelvalues.SourceText
	SourceClips    = modelvalues.SourceClips
	SourceCatalog  = modelvalues.SourceCatalog
	SourceSearch   = modelvalues.SourceSearch
	SourceCurate   = modelvalues.SourceCurate
	SourceResearch = modelvalues.SourceResearch
)

var (
	toLanguages          = modelvalues.ToLanguages
	copyStrings          = modelvalues.CopyStrings
	cloneFloat64         = modelvalues.CloneFloat64
	cloneInt             = modelvalues.CloneInt
	cloneAnimationCounts = modelvalues.CloneAnimationCounts
)

// Types owned by the timeline projection.
type (
	ResolvedVoiceover     = timeline.ResolvedVoiceover
	SceneDurationResolver = timeline.SceneDurationResolver
)

// AudioCompileTimings is the per-stage timing envelope of the audio compile.
type AudioCompileTimings = audio.AudioCompileTimings

// sceneEditorialSilenceAllowanceUS is the silence allowance of the
// editorial scene duration, owned by timeline.
const sceneEditorialSilenceAllowanceUS = timeline.SceneEditorialSilenceAllowanceUS

// Timeline projection: scene → ResolvedScene and the freeze tail.
var (
	ResolveScenes = timeline.ResolveScenes
)

// Audio compile and validation.
const EditorialMinDurationUS = audio.EditorialMinDurationUS

var (
	ValidateFinalAudioReference                     = audio.ValidateFinalAudioReference
	ValidateMasterAudioInvariants                   = audio.ValidateMasterAudioInvariants
	ValidateVoiceoverSourceDurations                = audio.ValidateVoiceoverSourceDurations
	ValidateVoiceoverSourceIdentity                 = audio.ValidateVoiceoverSourceIdentity
	ValidateEditorialBudget                         = audio.ValidateEditorialBudget
	ValidateAudioLayerSeparation                    = audio.ValidateAudioLayerSeparation
	ValidateFixedMediaAudioCoverage                 = audio.ValidateFixedMediaAudioCoverage
	ValidateChunkedVoiceovers                       = audio.ValidateChunkedVoiceovers
	ValidateChunkedVoiceoversForLanguages           = audio.ValidateChunkedVoiceoversForLanguages
	CompileCanonicalAudioPlan                       = audio.CompileCanonicalAudioPlan
	CompileCanonicalAudioPlanWithTimings            = audio.CompileCanonicalAudioPlanWithTimings
	CompileCanonicalAudioPlanAudioOnly              = audio.CompileCanonicalAudioPlanAudioOnly
	CompileCanonicalAudioPlanAudioOnlyWithMixPolicy = audio.CompileCanonicalAudioPlanAudioOnlyWithMixPolicy
	CompileCanonicalTimeline                        = audio.CompileCanonicalTimeline
)

// Package-internal seams whose callers stayed in the root: the audio
// subpackage exports them because it owns the behaviour, while the root
// keeps the original unexported names so no call site moved.
var (
	compileResolvedSceneTimeline                        = audio.CompileResolvedSceneTimeline
	buildCanonicalTimelineAndPrimaryAssets              = audio.BuildCanonicalTimelineAndPrimaryAssets
	buildCanonicalTimelineAndPrimaryAssetsWithMixPolicy = audio.BuildCanonicalTimelineAndPrimaryAssetsWithMixPolicy
)

// Audio asset prefetch.
var (
	PrefetchAudioAssets = audio.PrefetchAudioAssets
	canonicalAudioIDs   = audio.CanonicalAudioIDs
)

// clips_aliases.go — facade over the clip-identity and clip-audio leaf.
//
// The identity gate, the audio-prep seam and the single-clip background are
// pure functions over the generate contract and the audio capability: they
// live in scripts/clips and the root keeps the historical names.

type (
	ClipIdentityMismatch = clips.ClipIdentityMismatch
)

const (
	ClipIdentityReasonMismatch = clips.ClipIdentityReasonMismatch
	ClipIdentityReasonMissing  = clips.ClipIdentityReasonMissing
	OverlayBackgroundPlateFit  = clips.OverlayBackgroundPlateFit
	overlayBackgroundPlateFit  = clips.OverlayBackgroundPlateFit
)

var (
	ApplyFixedPlaybackWindow     = clips.ApplyFixedPlaybackWindow
	AuditSceneClipIdentity       = clips.AuditSceneClipIdentity
	ClampClipAudioRanges         = clips.ClampClipAudioRanges
	ClipIdentityItems            = clips.ClipIdentityItems
	ClipIdentityMismatchSceneIDs = clips.ClipIdentityMismatchSceneIDs
	IdentityMatchesPerson        = clips.IdentityMatchesPerson
	IdentityNamesOverlap         = clips.IdentityNamesOverlap
	MergeAudioCompileTimings     = clips.MergeAudioCompileTimings
	NormalizeIdentityName        = clips.NormalizeIdentityName
	OverlaySceneClip             = clips.OverlaySceneClip
	PrepareClipAudioAssets       = clips.PrepareClipAudioAssets
	RebuildFixedMediaTiming      = clips.RebuildFixedMediaTiming
	SceneOverlayBackgrounds      = clips.SceneOverlayBackgrounds
	SceneClipsForIdentity        = clips.SceneClipsForIdentity
	ScenePersonEntities          = clips.ScenePersonEntities
	SceneUsesClipAudio           = clips.SceneUsesClipAudio
	SingleClipOverlayBackground  = clips.SingleClipOverlayBackground
	ValidateSceneClipIdentity    = clips.ValidateSceneClipIdentity
	clipIdentityMismatchSceneIDs = clips.ClipIdentityMismatchSceneIDs
	identityNamesOverlap         = clips.IdentityNamesOverlap
	mergeAudioCompileTimings     = clips.MergeAudioCompileTimings
	normalizeIdentityName        = clips.NormalizeIdentityName
	prepareClipAudioAssets       = clips.PrepareClipAudioAssets
	rebuildFixedMediaTiming      = clips.RebuildFixedMediaTiming
	singleClipOverlayBackground  = clips.SingleClipOverlayBackground
)

// Code generated by the scripts/contract split.
//
// The aliases below are the PUBLIC facade: other packages keep naming
// scriptgen.GenerateRequest, scriptgen.Scene and the shared constants, while the
// implementation now lives in scripts/contract. Inside this package the code
// uses contract.X directly, so the alias file is not an internal hub.
//
// The functions are thin bridges over the contract implementations.

type AudioAssetSource = contract.AudioAssetSource
type AudioPipelineMetrics = contract.AudioPipelineMetrics
type AudioPrefetchAssetReport = contract.AudioPrefetchAssetReport
type AudioPrefetchResult = contract.AudioPrefetchResult
type AudioReference = contract.AudioReference
type ClipAudioAssetSource = contract.ClipAudioAssetSource
type ClipReference = contract.ClipReference
type EditingAudioRef = contract.EditingAudioRef
type EditingOverlaySpan = contract.EditingOverlaySpan
type EditingSceneSpan = contract.EditingSceneSpan
type EditingTimelineV1 = contract.EditingTimelineV1
type EntityImageDecisionOwner = contract.EntityImageDecisionOwner
type FinalAudioReference = contract.FinalAudioReference
type FinalJobPreflight = contract.FinalJobPreflight

// TimingProjectionSkip is the durable diagnosis of one unanchored timing
// surface; the projection and its runner both exchange the contract type.
type TimingProjectionSkip = contract.TimingProjectionSkip
type GenerateArtifacts = contract.GenerateArtifacts
type GenerateOutput = contract.GenerateOutput
type GenerateRequest = contract.GenerateRequest
type GenerateResult = contract.GenerateResult

// AudioConfig and AudioOutput keep phase consumers source-compatible while
// contract owns the audio fields. They are aliases, never copies.
type AudioConfig = contract.AudioConfig
type AudioOutput = contract.AudioOutput
type Language = contract.Language
type LanguageDeliveryResult = contract.LanguageDeliveryResult
type LocalFinalVideoArtifact = contract.LocalFinalVideoArtifact
type LocalizedRenderFailure = contract.LocalizedRenderFailure
type LocalizedRenderResult = contract.LocalizedRenderResult
type OverlayAudit = contract.OverlayAudit
type OverlayAuditEntity = contract.OverlayAuditEntity
type OverlayAuditEntityImages = contract.OverlayAuditEntityImages
type OverlayAuditImage = contract.OverlayAuditImage
type OverlayAuditImagePipeline = contract.OverlayAuditImagePipeline
type OverlayAuditIntake = contract.OverlayAuditIntake
type OverlayAuditItem = contract.OverlayAuditItem
type OverlayAuditEntityConcordance = contract.OverlayAuditEntityConcordance
type OverlayAuditEntityConflict = contract.OverlayAuditEntityConflict
type OverlayAuditMissingImage = contract.OverlayAuditMissingImage
type OverlayAuditOverlayTiming = contract.OverlayAuditOverlayTiming
type OverlayAuditTimingItem = contract.OverlayAuditTimingItem
type OverlayBatchRenderReference = contract.OverlayBatchRenderReference
type OverlayItemRenderReference = contract.OverlayItemRenderReference
type PhraseAligner = contract.PhraseAligner
type RemoteFinalJobDelivery = contract.RemoteFinalJobDelivery
type RemoteFinalJobResult = contract.RemoteFinalJobResult
type RemoteFinalJobSegmentPrepTiming = contract.RemoteFinalJobSegmentPrepTiming
type RemoteFinalJobTiming = contract.RemoteFinalJobTiming
type RemoteFinalJobWorkerTiming = contract.RemoteFinalJobWorkerTiming
type RenderArtifact = contract.RenderArtifact
type RenderMetrics = contract.RenderMetrics
type RenderReference = contract.RenderReference
type ResolvedScene = contract.ResolvedScene
type Scene = contract.Scene

// Scene narration provenance, re-exported so the application layer can label
// generated scenes without importing the contract package directly.
const (
	SceneTextSourceGenerated        = contract.SceneTextSourceGenerated
	SceneTextSourceVerbatim         = contract.SceneTextSourceVerbatim
	SceneTextSourceGeneratedTrimmed = contract.SceneTextSourceGeneratedTrimmed
)

type SemanticBindingIssue = contract.SemanticBindingIssue
type SemanticChartItem = contract.SemanticChartItem
type SemanticConsolidatedDate = contract.SemanticConsolidatedDate
type SemanticConsolidatedDateSpan = contract.SemanticConsolidatedDateSpan
type SemanticConsolidatedFact = contract.SemanticConsolidatedFact
type SemanticConsolidationInventory = contract.SemanticConsolidationInventory
type SemanticConsolidationMetrics = contract.SemanticConsolidationMetrics
type SemanticConsolidationSceneStats = contract.SemanticConsolidationSceneStats
type SemanticEventLink = contract.SemanticEventLink
type SemanticFactRepresentation = contract.SemanticFactRepresentation
type SemanticIdentity = contract.SemanticIdentity
type SemanticIdentityMention = contract.SemanticIdentityMention
type SemanticLinkCandidate = contract.SemanticLinkCandidate
type SemanticLinkEvidenceSpan = contract.SemanticLinkEvidenceSpan
type SemanticLinkFeature = contract.SemanticLinkFeature
type SemanticProductionCandidate = contract.SemanticProductionCandidate
type SemanticProductionPlan = contract.SemanticProductionPlan
type SemanticReferenceNumber = contract.SemanticReferenceNumber
type SemanticSearchAttempt = contract.SemanticSearchAttempt
type SemanticSearchAttemptResult = contract.SemanticSearchAttemptResult
type SemanticSearchBatchMetrics = contract.SemanticSearchBatchMetrics
type SemanticSearchBatchReport = contract.SemanticSearchBatchReport
type SemanticSearchClass = contract.SemanticSearchClass
type SemanticSearchFeedback = contract.SemanticSearchFeedback
type SemanticSearchFeedbackEntry = contract.SemanticSearchFeedbackEntry
type SemanticSearchIntent = contract.SemanticSearchIntent
type SemanticSearchOutcome = contract.SemanticSearchOutcome
type SemanticVisualConsolidation = contract.SemanticVisualConsolidation
type Source = contract.Source
type SourceType = contract.SourceType
type TTSSSceneMetric = contract.TTSSSceneMetric
type TranslationPipelineMetrics = contract.TranslationPipelineMetrics

const EditingTimebase = contract.EditingTimebase
const EditingTimelineVersion = contract.EditingTimelineVersion
const ProductionSearchFailed = contract.ProductionSearchFailed
const ProductionSearchPending = contract.ProductionSearchPending
const ProductionSearchReuse = contract.ProductionSearchReuse
const ProductionSearchSatisfied = contract.ProductionSearchSatisfied
const ProductionUnitDroppedBudget = contract.ProductionUnitDroppedBudget
const ProductionUnitDroppedSceneBudget = contract.ProductionUnitDroppedSceneBudget
const ProductionUnitPlanned = contract.ProductionUnitPlanned
const ProductionUnitReuse = contract.ProductionUnitReuse
const ProductionUnitSkipped = contract.ProductionUnitSkipped
const SearchClassEvent = contract.SearchClassEvent
const SearchClassGeneric = contract.SearchClassGeneric
const SearchClassLocation = contract.SearchClassLocation
const SearchClassObject = contract.SearchClassObject
const SearchClassOrganization = contract.SearchClassOrganization
const SearchClassPerson = contract.SearchClassPerson

func SearchClassForIdentityKind(kind string) contract.SemanticSearchClass {
	return contract.SearchClassForIdentityKind(kind)
}

func SearchClassFromQuery(query string) contract.SemanticSearchClass {
	return contract.SearchClassFromQuery(query)
}

// overlayproject_aliases.go — facade over the overlay projection leaf.
//
// Numeric grounding, SFX projection and the scene-annotation helpers are pure
// functions over the generate contract and the kernel script policy: they live
// in scripts/overlayproject and the root keeps the historical names.

var (
	annotationsForLanguage        = overlayproject.AnnotationsForLanguage
	isNumericOverlayValue         = overlayproject.IsNumericOverlayValue
	overlaySFXIntentsForPlan      = overlayproject.OverlaySFXIntentsForPlan
	overlaySFXGroupIntentsForPlan = overlayproject.OverlayGroupSFXIntentsForPlan
	recoverNumericSuffix          = overlayproject.RecoverNumericSuffix
	overlaySFXCueGainDB           = overlayproject.OverlaySFXCueGainDB
	overlaySFXCueDurationMS       = overlayproject.OverlaySFXCueDurationMS
	cleanNumericOverlayValue      = overlayproject.CleanNumericOverlayValue
)

// Package scriptgeneration — phrases_aliases.go is the facade over
// scripts/phrases, the leaf that owns the phrase-selection wire contract.
//
// The root keeps naming the request, the profile and the selector unqualified
// so the runner, the projection helpers and the tests stay unchanged; the
// definitions live in the leaf so vidrush can use them without importing the
// root.

type (
	// PhraseSelectionProfile is the lexicon data the Rust selector reads.
	PhraseSelectionProfile = phrases.PhraseSelectionProfile
	// PhraseSelectionRequest asks the Rust selector for grounded phrases.
	PhraseSelectionRequest = phrases.PhraseSelectionRequest
	// SelectedPhrase is one phrase returned by the Rust selector.
	SelectedPhrase = phrases.SelectedPhrase
	// PhraseSelector is the single production seam for phrase selection.
	PhraseSelector = phrases.PhraseSelector
)

var (
	// importantPhraseWord is the word tokenizer used to project phrases.
	importantPhraseWord = phrases.ImportantPhraseWord
	// NewPhraseSelectionProfile projects a lexicon profile onto the wire.
	NewPhraseSelectionProfile = phrases.NewPhraseSelectionProfile
	// phraseSelectionProfileForLanguage loads the configured lexicon profile.
	phraseSelectionProfileForLanguage = phrases.ProfileForLanguage
	// importantWordsFromPhrases projects the strongest words inside the
	// selected phrases.
	importantWordsFromPhrases = phrases.ImportantWordsFromPhrases
	// containsProperNamePair is the ingress guard for operator phrase hints.
	containsProperNamePair = phrases.ContainsProperNamePair
	// completeGroundedPhrase completes a selected phrase to its sentence.
	completeGroundedPhrase = phrases.CompleteGroundedPhrase
)

// Package scriptgeneration — semantics_aliases.go is the facade over the
// shared visual-entity vocabulary and its pure projections.
//
// VisualEntity is part of scripts/contract because the wire shape is shared
// with the VidRush subpackage and the NER FFI boundary; the pure helpers are in
// scripts/semantics. The root keeps naming them unqualified, so every existing
// call site in this package (and the tests that exercise it) stays unchanged
// while the definitions move out of the cycle.

// VisualEntity is the source-grounded entity shared by the scene pipeline and
// the VidRush enrichment.
type VisualEntity = contract.VisualEntity

var (
	// findEntitySpan locates the first case-sensitive (then case-insensitive)
	// occurrence of value in text and returns its rune span.
	findEntitySpan = semantics.FindEntitySpan
	// advanceRunes returns the byte offset n runes after start.
	// groundImportantPhrases keeps only selected phrases that are grounded in
	// the source and do not overlap a named entity.
	groundImportantPhrases = semantics.GroundImportantPhrases
	// entityRuneSpans resolves the rune spans of the grounded entity surfaces.
	entityRuneSpans = semantics.EntityRuneSpans
	// translatedSpecialNames keeps the typed, source-grounded special names of
	// a translated scene.
	translatedSpecialNames = semantics.TranslatedSpecialNames
	// limitTranslatedVisualEntities ranks entities for translation.
	limitTranslatedVisualEntities = semantics.LimitTranslatedVisualEntities
	// isNamedVisualEntity reports whether a type is a named entity surface.
	// normalizeVisualEntityTypes folds each entity type onto the canonical kind.
	normalizeVisualEntityTypes = semantics.NormalizeVisualEntityTypes
	// limitVisualIdentityEntities caps only imageable named identities.
	limitVisualIdentityEntities = semantics.LimitVisualIdentityEntities
	// deduplicateVisualEntities keeps the first span of each grounded surface.
	// filterOverlayCategoryEntities drops entities the overlay lane cannot use.
	// hasAdditionalEntityCategory reports whether the policy selected value
	// categories beside the generic entity surface.
	hasAdditionalEntityCategory = semantics.HasAdditionalEntityCategory
)

// finaljob_aliases.go — facade for the remote final-job stage.
//
// The 20 final_job*.go files, the overlay window/manifest projections and
// the overlay canvas helpers moved to the leaf scripts/finaljob: they are a
// pure pipeline over the generate contract, the run-stage vocabulary and the
// render-unit projection. The six *Runner methods and the QueueRenderEnqueuer
// publication methods stay in the root (they own run state), and call into
// the package through the aliases below.

type (
	FinalJobSubmitter            = finaljob.FinalJobSubmitter
	FinalJobCompiledPlanV2       = finaljob.FinalJobCompiledPlanV2
	FinalJobVideoSegmentPreparer = finaljob.FinalJobVideoSegmentPreparer
	OverlayCanvasSpec            = finaljob.OverlayCanvasSpec
)

const (
	FinalJobReportOwner        = finaljob.FinalJobReportOwner
	heavyPhrasePriorityDefault = finaljob.HeavyPhrasePriorityDefault
)

var (
	ErrFinalJobCapabilityMissing    = finaljob.ErrFinalJobCapabilityMissing
	ErrFinalJobInvalidPlan          = finaljob.ErrFinalJobInvalidPlan
	ErrFinalJobPending              = finaljob.ErrFinalJobPending
	ErrFinalJobReceiptCheckpoint    = finaljob.ErrFinalJobReceiptCheckpoint
	ErrFinalJobStaleReceipt         = finaljob.ErrFinalJobStaleReceipt
	FreezeFinalJobOverlayPlans      = finaljob.FreezeFinalJobOverlayPlans
	OverlayPlanRenderDigest         = finaljob.OverlayPlanRenderDigest
	RepairFinalJobOverlayCheckpoint = finaljob.RepairFinalJobOverlayCheckpoint
	certifiedLocalizedRenderForClip = finaljob.CertifiedLocalizedRenderForClip
	cloneOverlayGroupLimits         = finaljob.CloneOverlayGroupLimits
	finalJobAudioInput              = finaljob.FinalJobAudioInput
	finalJobImageRequested          = finaljob.FinalJobImageRequested
	finalJobObjectStoreConfigured   = finaljob.FinalJobObjectStoreConfigured
	finalJobPendingID               = finaljob.FinalJobPendingID
	finalJobPreparedID              = finaljob.FinalJobPreparedID
	finalJobPreRenderPreflight      = finaljob.FinalJobPreRenderPreflight
	FinalJobStockPoolFolder         = finaljob.FinalJobStockPoolFolder
	finalJobReceiptSucceeded        = finaljob.FinalJobReceiptSucceeded
	finalJobReceiptTerminal         = finaljob.FinalJobReceiptTerminal
	FinalVideoFilename              = finaljob.FinalVideoFilename
	finalJobRenderLanguage          = finaljob.FinalJobRenderLanguage
	finalJobSettleContext           = finaljob.FinalJobSettleContext
	overlayBackgroundFromPayload    = finaljob.OverlayBackgroundFromPayload
	overlayRenderBindsPlan          = finaljob.OverlayRenderBindsPlan
	overlayRenderableCandidates     = finaljob.OverlayRenderableCandidates
	overlayResumeStageAfterRepair   = finaljob.OverlayResumeStageAfterRepair
	overlayStatusBackground         = finaljob.OverlayStatusBackground
	overlayStatusRequest            = finaljob.OverlayStatusRequest
	reconcileInterruptedFinalJob    = finaljob.ReconcileInterruptedFinalJob
	validateOverlayEditorialDensity = finaljob.ValidateOverlayEditorialDensity
)

type (
	FinalJobAttacher         = finaljob.FinalJobAttacher
	FinalJobDeliveryAttacher = finaljob.FinalJobDeliveryAttacher
	FinalJobStarter          = finaljob.FinalJobStarter
	FinalJobSplitPreparer    = finaljob.FinalJobSplitPreparer
	FinalJobSplitFinalizer   = finaljob.FinalJobSplitFinalizer
)

const ()

type (
	OverlayArtifactPublisher = finaljob.OverlayArtifactPublisher
	OverlayPublicationSpec   = finaljob.OverlayPublicationSpec
)

type (
	// PublishingTarget and PublicationMetadata are the kernel's envelope shape.
	// They are re-exported because the handoff that resolves and ships them
	// consumes scriptgen.X, not the kernel package directly.
	PublishingTarget    = scriptpkg.PublishingTarget
	PublicationMetadata = scriptpkg.PublicationMetadata
	// DeliverySpec and its modes are the kernel's output.delivery contract.
	// The handoff and the artifact persister read them through scriptgen, so
	// the three modes have one definition reachable from both.
	DeliverySpec      = scriptpkg.DeliverySpec
	DriveDeliveryMode = scriptpkg.DriveDeliveryMode
)

const (
	DriveDeliveryRequired = scriptpkg.DriveDeliveryRequired
	DriveDeliveryOptional = scriptpkg.DriveDeliveryOptional
	DriveDeliveryNone     = scriptpkg.DriveDeliveryNone
)

type (
	FinalJobAssetResolver           = finaljob.FinalJobAssetResolver
	FinalJobSourceHandoff           = finaljob.FinalJobSourceHandoff
	FinalJobPrepareV1               = finaljob.FinalJobPrepareV1
	FinalJobDeliveryPlanEntryV1     = finaljob.FinalJobDeliveryPlanEntryV1
	FinalJobFinalizeV1              = finaljob.FinalJobFinalizeV1
	FinalJobOverlayCheckpointRepair = finaljob.FinalJobOverlayCheckpointRepair
	FinalJobRuntimeAssetV1          = finaljob.FinalJobRuntimeAssetV1
	FinalJobStockFile               = finaljob.FinalJobStockFile
	FinalJobVideoSegmentRequest     = finaljob.FinalJobVideoSegmentRequest
	finalJobBaseSegment             = finaljob.FinalJobBaseSegment
	finalJobCompiledPlan            = finaljob.FinalJobCompiledPlan
	finalJobFrameWindow             = finaljob.FinalJobFrameWindow
	finalJobOverlayWindow           = finaljob.FinalJobOverlayWindow
	finalJobPlanAsset               = finaljob.FinalJobPlanAsset
	finalJobPlanAudio               = finaljob.FinalJobPlanAudio
	finalJobPlanSegment             = finaljob.FinalJobPlanSegment
	finalJobPlanVideoTrack          = finaljob.FinalJobPlanVideoTrack
)

const (
	FinalJobEnvelopeSchemaV1                   = finaljob.FinalJobEnvelopeSchemaV1
	FinalJobOverlayProjectionCapability        = finaljob.FinalJobOverlayProjectionCapability
	FinalJobStockSourceCertificationCapability = finaljob.FinalJobStockSourceCertificationCapability
	overlayGroupImages                         = finaljob.OverlayGroupImages
)

var finalJobStringValue = finaljob.FinalJobStringValue

var (
	BuildFinalJobEnvelopeV1                  = finaljob.BuildFinalJobEnvelopeV1
	BuildFinalJobPayloads                    = finaljob.BuildFinalJobPayloads
	BuildFinalJobSourceHandoff               = finaljob.BuildFinalJobSourceHandoff
	BuildFinalJobOverlayFinalize             = finaljob.BuildFinalJobOverlayFinalize
	BuildFinalJobSplitEnvelopeV1             = finaljob.BuildFinalJobSplitEnvelopeV1
	ErrFinalJobCancelRejected                = finaljob.ErrFinalJobCancelRejected
	ErrFinalJobSplitPrepareNotSent           = finaljob.ErrFinalJobSplitPrepareNotSent
	GoldenOverlayCanvas                      = finaljob.GoldenOverlayCanvas
	NormalizeFinalJobHTTPSRuntimeAssets      = finaljob.NormalizeFinalJobHTTPSRuntimeAssets
	VerifyFinalJobRuntimeAssetAvailability   = finaljob.VerifyFinalJobRuntimeAssetAvailability
	PublishFinalJobLocalObject               = finaljob.PublishFinalJobLocalObject
	PublishFinalJobLocalObjectVerified       = finaljob.PublishFinalJobLocalObjectVerified
	PublishFinalJobExistingObject            = finaljob.PublishFinalJobExistingObject
	ValidateOverlayPlanRenderBinding         = finaljob.ValidateOverlayPlanRenderBinding
	alignFinalJobCompiledPlanAssetIDs        = finaljob.AlignFinalJobCompiledPlanAssetIDs
	alignFinalJobSegmentSourceWindows        = finaljob.AlignFinalJobSegmentSourceWindows
	appendFinalJobRuntimeAsset               = finaljob.AppendFinalJobRuntimeAsset
	cloneOverlayPlan                         = finaljob.CloneOverlayPlan
	compositeVideoScene                      = finaljob.CompositeVideoScene
	enforceFinalJobMinimumSceneDuration      = finaljob.EnforceFinalJobMinimumSceneDuration
	enforceFinalJobPreflight                 = finaljob.EnforceFinalJobPreflight
	errFinalJobOptionalOverlayNoFreeGap      = finaljob.ErrFinalJobOptionalOverlayNoFreeGap
	finalJobAttemptIdempotencyKey            = finaljob.FinalJobAttemptIdempotencyKey
	finalJobAudioAsset                       = finaljob.FinalJobAudioAsset
	finalJobCompiledPlanPayload              = finaljob.FinalJobCompiledPlanPayload
	finalJobCompiledPlanPayloadWithStockPool = finaljob.FinalJobCompiledPlanPayloadWithStockPool
	finalJobCompleteVideoFrameCoverage       = finaljob.FinalJobCompleteVideoFrameCoverage
	finalJobComposePlanSegments              = finaljob.FinalJobComposePlanSegments
	finalJobDedicatedOverlayRows             = finaljob.FinalJobDedicatedOverlayRows
	finalJobEntityImageGate                  = finaljob.FinalJobEntityImageGate
	finalJobFrameAtUS                        = finaljob.FinalJobFrameAtUS
	finalJobFrameStartUS                     = finaljob.FinalJobFrameStartUS
	finalJobIdempotencyKey                   = finaljob.FinalJobIdempotencyKey
	finalJobIdentitySuffix                   = finaljob.FinalJobIdentitySuffix
	finalJobImageBytesVerified               = finaljob.FinalJobImageBytesVerified
	finalJobImagePreflight                   = finaljob.FinalJobImagePreflight
	finalJobImagePreflightOnce               = finaljob.FinalJobImagePreflightOnce
	finalJobIntermediateClipWindows          = finaljob.FinalJobIntermediateClipWindows
	finalJobOverlayHandoff                   = finaljob.FinalJobOverlayHandoff
	finalJobOverlayStreamWire                = finaljob.FinalJobOverlayStreamWire
	finalJobPlanOutputBlock                  = finaljob.FinalJobPlanOutputBlock
	finalJobPreflightCoversPlan              = finaljob.FinalJobPreflightCoversPlan
	finalJobSceneDurationMS                  = finaljob.FinalJobSceneDurationMS
	finalJobValidateVideoCoverage            = finaljob.FinalJobValidateVideoCoverage
	finalJobVideoName                        = finaljob.FinalJobVideoName
	localizedRenderIsCertifiedClip           = finaljob.LocalizedRenderIsCertifiedClip
	prepareFinalJobVideoSegments             = finaljob.PrepareFinalJobVideoSegments
	renderedClipAssetRef                     = finaljob.RenderedClipAssetRef
	restoreFinalJobFixedMedia                = finaljob.RestoreFinalJobFixedMedia
	retainFinalJobRuntimeAssets              = finaljob.RetainFinalJobRuntimeAssets
	scheduleFinalJobOverlayFrames            = finaljob.ScheduleFinalJobOverlayFrames
	trimFinalJobSceneTail                    = finaljob.TrimFinalJobSceneTail
	validateFinalJobPlanBindingRules         = finaljob.ValidateFinalJobPlanBindingRules
)

type (
	finalJobStockAssetResolver = finaljob.FinalJobStockAssetResolver
)

type (
	FinalJobFrameWindow   = finaljob.FinalJobFrameWindow
	FinalJobOverlayWindow = finaljob.FinalJobOverlayWindow
	FinalJobBaseSegment   = finaljob.FinalJobBaseSegment
)

var (
	FinalJobStringValue = finaljob.FinalJobStringValue

	// finalJobImageAllowLoopback is the preflight test switch.
	finalJobImageAllowLoopback = &finaljob.ImageAllowLoopback
)

// The queue contract and its pure projections now live in scripts/renderqueue.
// The aliases below keep the capability's public surface source-compatible.
type (
	RenderQueueAsset              = renderqueue.RenderQueueAsset
	RenderQueueJob                = renderqueue.RenderQueueJob
	RenderQueuePreparedPackageRef = renderqueue.RenderQueuePreparedPackageRef
	RenderFrameRange              = renderqueue.RenderFrameRange
	RenderQueueClient             = renderqueue.RenderQueueClient
	RenderQueueBatchSubmitter     = renderqueue.RenderQueueBatchSubmitter
	RenderQueueChildrenReader     = renderqueue.RenderQueueChildrenReader
	RenderQueueWaiter             = renderqueue.RenderQueueWaiter
	RenderQueueRetrier            = renderqueue.RenderQueueRetrier
	RenderCompletionMetrics       = renderqueue.RenderCompletionMetrics
)

var ErrJobExists = renderqueue.ErrJobExists
var ErrRenderRequestConflict = renderqueue.ErrRenderRequestConflict

func marshalRenderingGenOverlayPlan(plan capmodel.OverlayPlan) ([]byte, error) {
	return renderqueue.MarshalRenderingGenOverlayPlan(plan)
}

func runtimeFontAssets(plan capmodel.OverlayPlan) ([]RenderQueueAsset, error) {
	return renderqueue.RuntimeFontAssets(plan)
}

type RenderAttemptAnalytics = renderqueue.RenderAttemptAnalytics
type RenderAttemptRecorder = renderqueue.RenderAttemptRecorder

func RenderRunID(jobID string) string {
	return renderqueue.RenderRunID(jobID)
}

func BuildRenderAttemptAnalytics(attemptID string, plan capmodel.OverlayPlan, artifact *contract.RenderArtifact) RenderAttemptAnalytics {
	return renderqueue.BuildRenderAttemptAnalytics(attemptID, plan, artifact)
}

// Queue adapter, cache and identity surfaces are phase-owned; the root keeps
// the public names used by wiring and by the runner.
type QueueRenderEnqueuer = renderqueue.QueueRenderEnqueuer
type QueuePrepareEnqueuer = renderqueue.QueuePrepareEnqueuer
type DynamicMapGPUAdmission = renderqueue.DynamicMapGPUAdmission
type OverlayRenderCache = renderqueue.OverlayRenderCache
type OverlayRenderCacheKey = renderqueue.OverlayRenderCacheKey
type OverlayArtifactProber = renderqueue.OverlayArtifactProber
type RenderRequestIdentity = renderqueue.RenderRequestIdentity

const RenderQueueStateCompleted = renderqueue.RenderQueueStateCompleted
const RenderQueueStateFailed = renderqueue.RenderQueueStateFailed
const RenderQueueStateCancelled = renderqueue.RenderQueueStateCancelled
const OverlayRenderCacheKillSwitch = renderqueue.OverlayRenderCacheKillSwitch
const OverlayRenderCacheEpochEnv = renderqueue.OverlayRenderCacheEpochEnv

var ErrRenderQueuePending = renderqueue.ErrRenderQueuePending

func NewQueueRenderEnqueuer(client RenderQueueClient) (*QueueRenderEnqueuer, error) {
	return renderqueue.NewQueueRenderEnqueuer(client)
}

func NewQueuePrepareEnqueuer(client RenderQueueClient) (*QueuePrepareEnqueuer, error) {
	return renderqueue.NewQueuePrepareEnqueuer(client)
}

func NewDynamicMapGPUAdmission() (DynamicMapGPUAdmission, error) {
	return renderqueue.NewDynamicMapGPUAdmission()
}

func WaitRenderQueueTerminalBounded(ctx context.Context, client RenderQueueClient, id string, interval, budget time.Duration) (RenderQueueJob, RenderCompletionMetrics, error) {
	return renderqueue.WaitRenderQueueTerminalBounded(ctx, client, id, interval, budget)
}

func OverlayRenderCacheEnabled() bool { return renderqueue.OverlayRenderCacheEnabled() }
func OverlayRenderCacheEpoch() string { return renderqueue.OverlayRenderCacheEpoch() }

// renderunits_aliases.go — facade for the render-unit projection.
//
// The decomposition of a scene into atomic localized-render units is a
// pure projection over the generate contract: it depends on contract, the
// kernel job/script value types and nothing else, so it lives in the leaf
// scripts/renderunits. The fan-out that consumes it stays in the root
// (runner_fixed_render.go) because it spawns work on the run. The bridges
// below keep the historical unexported names so no call site moved.

// SceneRenderUnit is one atomic localized-render fan-out item.
type SceneRenderUnit = renderunits.SceneRenderUnit

// Exported projection surface used by other packages.
var (
	RenderUnitsForScene = renderunits.RenderUnitsForScene
	RenderUnitCount     = renderunits.RenderUnitCount
)

// Internal seams kept under their historical names.
var (
	sceneStockClipIDs              = renderunits.SceneStockClipIDs
	primaryVisualClip              = renderunits.PrimaryVisualClip
	sceneVisualClipsAreStockOnly   = renderunits.SceneVisualClipsAreStockOnly
	sceneRenderSpec                = renderunits.SceneRenderSpec
	localizedRenderClipFields      = renderunits.LocalizedRenderClipFields
	localizedRenderUnitClipFields  = renderunits.LocalizedRenderUnitClipFields
	localizedRenderUnitWindow      = renderunits.LocalizedRenderUnitWindow
	RenderUnitKeyWithWindow        = renderunits.RenderUnitKeyWithWindow
	RenderUnitKeyForUnit           = renderunits.RenderUnitKeyForUnit
	localizedRenderCaptionText     = renderunits.LocalizedRenderCaptionText
	renderLanguages                = renderunits.RenderLanguages
	fixedRenderLanguages           = renderunits.FixedRenderLanguages
	localizedRenderErrorCapacity   = renderunits.LocalizedRenderErrorCapacity
	fixedCaptionText               = renderunits.FixedCaptionText
	fixedMediaNeedsLocalizedRender = renderunits.FixedMediaNeedsLocalizedRender
	expectedRenderUnits            = renderunits.ExpectedRenderUnits
	fixedMediaRenderUnits          = renderunits.FixedMediaRenderUnits
	recordRenderStageProgress      = renderunits.RecordRenderStageProgress
	recordRenderStageFailure       = renderunits.RecordRenderStageFailure
	renderUnitKey                  = renderunits.RenderUnitKey

	// Render expectations and identity are render-unit semantics, not runner
	// state: the sentinel, the preflight, the exact-set gate and the fan-out
	// dedupe live in renderunits. The historical names stay here so no call
	// site or test moved.
	ErrLocalizedRendererNotWired    = renderunits.ErrRendererNotWired
	localizedRenderRequested        = renderunits.LocalizedRenderRequested
	recordRenderExpectations        = renderunits.RecordExpectations
	renderSetSatisfiesExpectation   = renderunits.RenderSetSatisfiesExpectation
	dedupeLocalizedRenders          = renderunits.DedupeLocalizedRenders
	pruneCertifiedRenderFailures    = renderunits.PruneCertifiedRenderFailures
	certifyLocalizedRenderSet       = renderunits.CertifyLocalizedRenderSet
	renderFailureIDs                = renderunits.RenderFailureIDs
	recomputeLocalizedRenderMetrics = renderunits.RecomputeLocalizedRenderMetrics
)

// runstate_aliases.go — facade for the durable run aggregate.
//
// GenerationRun, the Stage/RunStatus vocabulary and the resume/retry
// helpers are the state model of script generation: they depend only on
// the generate contract, so they live in the leaf scripts/runstate and
// the root re-exports them here. Consumers keep naming scriptgen.Stage,
// and the final-job stage can use the stage vocabulary without importing
// the orchestrator.

type (
	GenerationRun = runstate.GenerationRun
	RunStatus     = runstate.RunStatus
	Stage         = runstate.Stage
)

const (
	RunStatusPending   = runstate.RunStatusPending
	RunStatusRunning   = runstate.RunStatusRunning
	RunStatusCompleted = runstate.RunStatusCompleted
	RunStatusFailed    = runstate.RunStatusFailed

	StageNormalizing          = runstate.StageNormalizing
	StagePreflight            = runstate.StagePreflight
	StageGeneratingSceneText  = runstate.StageGeneratingSceneText
	StageTranslatingScenes    = runstate.StageTranslatingScenes
	StageGeneratingVoiceovers = runstate.StageGeneratingVoiceovers
	StageRenderingVideo       = runstate.StageRenderingVideo
	StageCompilingAudio       = runstate.StageCompilingAudio
	StagePublishingDocuments  = runstate.StagePublishingDocuments
	StageCompleted            = runstate.StageCompleted
	StageFailed               = runstate.StageFailed
	StageCoreReady            = runstate.StageCoreReady

	MaxRetries = runstate.MaxRetries
)

var (
	ErrProjectRequired    = runstate.ErrProjectRequired
	ErrEmptyGeneratedText = runstate.ErrEmptyGeneratedText
	ErrGoogleDocsRetired  = runstate.ErrGoogleDocsRetired

	stageOrder = runstate.StageOrder

	RetryDelay  = runstate.RetryDelay
	ShouldRetry = runstate.ShouldRetry
	StageIndex  = runstate.StageIndex
	ResumeFrom  = runstate.ResumeFrom
)

// Package scriptgeneration — vidrush_aliases.go is the facade over
// scripts/vidrush, the package that owns the incremental VidRush pipeline.
//
// The VidRush pipeline, its ports and its value types moved out of the root so
// that the pipeline no longer imports the package it is composed into: the
// dependency now runs one way, root -> vidrush. These aliases keep every
// existing name in this package (and in the packages that consume
// scriptgen.VidRushPipeline and friends) resolving, with no call-site churn.

type (
	LocalStockResolverPort    = vidrush.LocalStockResolverPort
	MediaCertBarrier          = vidrush.MediaCertBarrier
	MediaCertSpecResolver     = vidrush.MediaCertSpecResolver
	MediaCertSpecResolverFunc = vidrush.MediaCertSpecResolverFunc
	MediaCertifierFunc        = vidrush.MediaCertifierFunc
	MediaCertifierPort        = vidrush.MediaCertifierPort
	NERBackend                = vidrush.NERBackend
	SceneIRSegmentEnricher    = vidrush.SceneIRSegmentEnricher
	SegmentEnricher           = vidrush.SegmentEnricher
	SegmentMaterializer       = vidrush.SegmentMaterializer
	SegmentProviderResolver   = vidrush.SegmentProviderResolver
	SegmentResearcher         = vidrush.SegmentResearcher
	SemanticAndFanoutResolver = vidrush.SemanticAndFanoutResolver
	SemanticProviderResolver  = vidrush.SemanticProviderResolver
	VidRushBackpressure       = vidrush.VidRushBackpressure
	VidRushBarrier            = vidrush.VidRushBarrier
	VidRushMetrics            = vidrush.VidRushCoordinatorMetrics
	VidRushPipeline           = vidrush.VidRushPipeline
	VidRushPlanResolver       = vidrush.VidRushPlanResolver
	VidRushPlanResolverFunc   = vidrush.VidRushPlanResolverFunc
	VidRushRunTimings         = vidrush.VidRushRunTimings
	VidRushTimingRecorder     = vidrush.VidRushTimingRecorder
	VisualNERPort             = vidrush.VisualNERPort
)

// Functions re-exported from scripts/vidrush.
var (
	DefaultVidRushBackpressure   = vidrush.DefaultVidRushBackpressure
	NewMediaCertBarrier          = vidrush.NewMediaCertBarrier
	NewSceneIRSegmentEnricher    = vidrush.NewSceneIRSegmentEnricher
	NewSemanticAndFanoutResolver = vidrush.NewSemanticAndFanoutResolver
	NewSemanticProviderResolver  = vidrush.NewSemanticProviderResolver
)

// workunits_aliases.go — facade over the scene→work-unit projections.
//
// The dispatch priority of scene×language units and the fixed-section
// bindings are pure projections over the generate contract and the kernel
// script policy: they live in the leaf scripts/workunits and the root keeps
// the historical names so no call site moved.

type (
	sceneLanguageWork = workunits.SceneLanguageWork
)

var (
	applyDurableStockBindingToScene = workunits.ApplyDurableStockBindingToScene
	applyDurableStockBindings       = workunits.ApplyDurableStockBindings
	ValidateStockBindingsApplied    = workunits.ValidateStockBindingsApplied
	stockBindingProjectionActive    = workunits.StockBindingProjectionActive
	streamingBodyOrdinal            = workunits.StreamingBodyOrdinal
	applyExplicitSegmentDuration    = workunits.ApplyExplicitSegmentDuration
	applyFixedSections              = workunits.ApplyFixedSections
	applySegmentClipBindings        = workunits.ApplySegmentClipBindings
	applySegmentNoVoiceoverScenes   = workunits.ApplySegmentNoVoiceoverScenes
	buildSceneLanguageWork          = workunits.BuildSceneLanguageWork
	buildVoiceoverLanguageWork      = workunits.BuildVoiceoverLanguageWork
	committedSegmentSourceText      = workunits.CommittedSegmentSourceText
	dispatchLanguagePriority        = workunits.DispatchLanguagePriority
	fixedMediaClipProjection        = workunits.FixedMediaClipProjection
	languageStrings                 = workunits.LanguageStrings
	newVoiceoverLanguageFilter      = workunits.NewVoiceoverLanguageFilter
	orderedSceneLanguages           = workunits.OrderedSceneLanguages
	requestedSceneLanguages         = workunits.RequestedSceneLanguages
	sceneExtractionToggle           = workunits.SceneExtractionToggle
)
