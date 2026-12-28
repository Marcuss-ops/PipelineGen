// Package scriptgeneration — overlayplan_facade.go keeps the historical root
// names for the overlay-plan family now owned by scripts/overlayplan. The
// implementations are aliases, not copies: the root imports overlayplan, never
// the other way around.
package scriptgeneration

import (
	capmodel "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays/model"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/overlayplan"
	scriptrunner "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/runner"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// The editing-timeline projection moved into overlayplan (it is a pure
// function over the frozen generate contract). These wrappers keep the
// historical root names for in-tree callers and tests.
func BuildEditingTimeline(result *contract.GenerateResult) (*contract.EditingTimelineV1, error) {
	return overlayplan.BuildEditingTimeline(result)
}

func validatePlannedEditingSpans(result *contract.GenerateResult) error {
	return overlayplan.ValidatePlannedEditingSpans(result)
}

func planOverlayIntentsForAnnotations(snapshot []scriptrunner.SceneTextSnapshot, annotations map[int]*scriptpkg.SceneAnnotations, registry *capmodel.ChrononOverlayRegistry) []capmodel.OverlayIntent {
	return overlayplan.PlanOverlayIntentsForAnnotations(snapshot, annotations, registry)
}

type (
	PhraseAlignmentRequest = overlayplan.PhraseAlignmentRequest
	timingProjectionSkip   = overlayplan.TimingProjectionSkip
)

// Exported names that were already public in the root keep their surface.
var (
	ApplySemanticResolvedImages                    = overlayplan.ApplySemanticResolvedImages
	CompileOverlayPlanFromGenerationResult         = overlayplan.CompileOverlayPlanFromGenerationResult
	DropSurnameOnlyAnnotationDuplicatesForLanguage = overlayplan.DropSurnameOnlyAnnotationDuplicatesForLanguage
	DiagnosePhraseAnchoring                        = overlayplan.DiagnosePhraseAnchoring
	ProjectSegmentAnnotations                      = overlayplan.ProjectSegmentAnnotations
)

// Internal seams keep the historical lower-case root names so no root call
// site moves.
var (
	aggregateEntityResult               = overlayplan.AggregateEntityResult
	annotationCanonicalEntityID         = overlayplan.AnnotationCanonicalEntityID
	applyImageAssetStylesForResult      = overlayplan.ApplyImageAssetStylesForResult
	applySegmentEntityResults           = overlayplan.ApplySegmentEntityResults
	attachRandomImageEffectsToPlan      = overlayplan.AttachRandomImageEffectsToPlan
	compileResultEntityTimeline         = overlayplan.CompileResultEntityTimeline
	compileResultOverlayPlan            = overlayplan.CompileResultOverlayPlan
	compileResultPhraseTimings          = overlayplan.CompileResultPhraseTimings
	dropSurnameOnlyAnnotationDuplicates = overlayplan.DropSurnameOnlyAnnotationDuplicates
	effectiveVisualMoments              = overlayplan.EffectiveVisualMoments
	entityImageURL                      = overlayplan.EntityImageURL
	normalizeEntityAnnotationType       = overlayplan.NormalizeEntityAnnotationType
	occurrenceFor                       = overlayplan.OccurrenceFor
	projectEntityAnnotations            = overlayplan.ProjectEntityAnnotations
	setOverlayDriveJobID                = overlayplan.SetOverlayDriveJobID
	supplementSourceImportantPhrases    = overlayplan.SupplementSourceImportantPhrases
)
