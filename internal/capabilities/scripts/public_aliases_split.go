package scriptgeneration

import (
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/runstate"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/vidrush"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/workunits"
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
	applyTrimmedSources             = workunits.ApplyTrimmedSources
	validateTrimmedSourceReceipts   = workunits.ValidateTrimmedSourceReceipts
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
