package vidrush

// Re-exports for the leaf subpackages extracted from the root facade
// (entityimages: image download/verification and shared candidate merge;
// fanout: YouTube source hints and materialization worker budget; semantic:
// semantic cutover ports). The root surface stays stable for callers and tests.

import (
	"context"
	"net/http"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	scriptports "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/ports"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/vidrush/entityimages"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/vidrush/fanout"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/vidrush/providers"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/vidrush/semantic"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

const (
	MaxSemanticVerificationCandidates = entityimages.MaxSemanticVerificationCandidates
	DefaultMaterializationWorkers     = fanout.DefaultMaterializationWorkers
	MinMaterializationWorkers         = fanout.MinMaterializationWorkers
	MaxMaterializationWorkers         = fanout.MaxMaterializationWorkers
)

type (
	VidRushImagePolicy        = entityimages.VidRushImagePolicy
	NERBackend                = semantic.NERBackend
	VisualNERPort             = semantic.VisualNERPort
	LocalStockResolverPort    = semantic.LocalStockResolverPort
	MediaCertifierPort        = semantic.MediaCertifierPort
	MediaCertifierFunc        = semantic.MediaCertifierFunc
	MediaCertSpecResolver     = semantic.MediaCertSpecResolver
	MediaCertSpecResolverFunc = semantic.MediaCertSpecResolverFunc
)

var (
	ErrVidRushImageTooLarge = entityimages.ErrVidRushImageTooLarge
	ErrVidRushImageInvalid  = entityimages.ErrVidRushImageInvalid
	ErrVidRushImageCollage  = entityimages.ErrVidRushImageCollage
	ErrVidRushSSRFBlocked   = entityimages.ErrVidRushSSRFBlocked
)

func DefaultVidRushImagePolicy() VidRushImagePolicy { return entityimages.DefaultVidRushImagePolicy() }
func ValidateVidRushRemoteImageURL(raw string) error {
	return entityimages.ValidateVidRushRemoteImageURL(raw)
}
func ProviderImageHTTPClient() *http.Client { return entityimages.ProviderImageHTTPClient() }
func DownloadVidRushImageForCandidate(ctx context.Context, client *http.Client, candidate scriptpkg.SegmentAssetCandidate, policy VidRushImagePolicy) ([]byte, string, error) {
	return entityimages.DownloadVidRushImageForCandidate(ctx, client, candidate, policy)
}
func VerifyVidRushImageBytes(candidate scriptpkg.SegmentAssetCandidate, data []byte, mime string, policy VidRushImagePolicy) (scriptports.VerifiedArtifact, error) {
	return entityimages.VerifyVidRushImageBytes(candidate, data, mime, policy)
}
func VerifyVidRushImageFile(candidate scriptpkg.SegmentAssetCandidate, path string, policy VidRushImagePolicy) (scriptports.VerifiedArtifact, error) {
	return entityimages.VerifyVidRushImageFile(candidate, path, policy)
}
func CanonicalizeVidRushImageFile(path string, policy VidRushImagePolicy) error {
	return entityimages.CanonicalizeVidRushImageFile(path, policy)
}
func AppendProviderCandidatesUnique(base, additions []scriptpkg.SegmentAssetCandidate) []scriptpkg.SegmentAssetCandidate {
	return entityimages.AppendProviderCandidatesUnique(base, additions)
}
func normalizeAnnotationType(raw string) string { return entityimages.NormalizeAnnotationType(raw) }
func vidRushCandidateIdentity(candidate scriptpkg.SegmentAssetCandidate) string {
	return entityimages.VidRushCandidateIdentity(candidate)
}
func cleanupVidRushDownloadedTempArtifact(tempRoot, downloadedPath, persistedPath string) {
	entityimages.CleanupVidRushDownloadedTempArtifact(tempRoot, downloadedPath, persistedPath)
}
func youtubeSourcesForSegment(plan *scriptpkg.ResolvedGenerationPlan, segmentID string) []scriptports.VidRushSourceHint {
	return fanout.YouTubeSourcesForSegment(plan, segmentID)
}
func youtubeSourceRequired(plan *scriptpkg.ResolvedGenerationPlan, segmentID string) bool {
	return fanout.YouTubeSourceRequired(plan, segmentID)
}
func youtubeQuery(segment scriptpkg.VidRushSegmentResult) string {
	return fanout.YouTubeQuery(segment)
}
func materializationWorkers(plan *scriptpkg.ResolvedGenerationPlan) int {
	return fanout.MaterializationWorkers(plan)
}
func generationPlanLanguage(plan *scriptpkg.ResolvedGenerationPlan) string {
	return semantic.GenerationPlanLanguage(plan)
}
func imageSearchEntities(entities []contract.VisualEntity, categoryOnly bool) []contract.VisualEntity {
	return semantic.ImageSearchEntities(entities, categoryOnly)
}

// Re-exports for the provider selector extracted to vidrush/providers.
type (
	ProviderPreference           = providers.ProviderPreference
	VidRushProviderSelection     = providers.VidRushProviderSelection
	VidRushProviderSelector      = providers.VidRushProviderSelector
	VidRushAssetProviderRegistry = providers.VidRushAssetProviderRegistry
)

var (
	ErrNoVidRushProvider            = providers.ErrNoVidRushProvider
	NewVidRushProviderSelector      = providers.NewVidRushProviderSelector
	NewVidRushAssetProviderRegistry = providers.NewVidRushAssetProviderRegistry
	ResolveManualSegmentQueries     = providers.ResolveManualSegmentQueries
	ManualSearchSlots               = providers.ManualSearchSlots
)
