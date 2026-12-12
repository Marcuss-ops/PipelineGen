package vidrush

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/images/entitycatalog"
	scriptports "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/ports"
	scriptmetrics "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/ports/metrics"
	mediadomain "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	"github.com/Marcuss-ops/PipelineGen/pkg/concurrent"
	"go.uber.org/zap"
)

// VidRushMaterializationProcessor is the single acquisition boundary for
// provider candidates. Search processors only discover candidates; this
// processor is the only postprocessor allowed to acquire, verify and send a
// candidate through the common finalizer.
type VidRushMaterializationProcessor struct {
	providers    *VidRushAssetProviderRegistry
	finalizer    scriptports.VidRushArtifactFinalizer
	cache        scriptports.VidRushCachePort
	catalog      entitycatalog.Repository
	metrics      VidRushTimingMetrics
	sampler      scriptports.MediaSamplerPort
	groupSampler scriptports.MediaSamplerGroupPort
	log          *zap.Logger
	// contentStore resolves a catalog candidate's local path from its content
	// address, so a durable portrait whose bytes are already on this host is
	// bound from the CAS instead of being fetched from Drive again.
	contentStore EntityImageContentStore
	tempRoot     string
}

// WithTempRoot binds cleanup of provider downloads to the configured persistent
// scratch root used by the application and its TMPDIR compatibility setting.
func (p *VidRushMaterializationProcessor) WithTempRoot(root string) *VidRushMaterializationProcessor {
	if p != nil {
		p.tempRoot = strings.TrimSpace(root)
	}
	return p
}

// WithCASStore installs the content-addressed store read side. Optional: a
// composition without a data dir keeps the historical Drive-only reuse.
func (p *VidRushMaterializationProcessor) WithCASStore(store EntityImageContentStore) *VidRushMaterializationProcessor {
	if p != nil {
		p.contentStore = store
	}
	return p
}

// WithLogger makes materialization failures observable in live runs without
// changing the provider/finalizer ports or leaking infrastructure into them.
func (p *VidRushMaterializationProcessor) WithLogger(log *zap.Logger) *VidRushMaterializationProcessor {
	if p != nil {
		p.log = log
	}
	return p
}

type vidRushMaterializedSegment struct {
	result   scriptpkg.VidRushSegmentResult
	warnings []string
}

const (
	// Provider calls are bounded independently from the postprocessor context.
	// A failed remote provider must not consume the whole VidRush run while its
	// fallback scraper or browser waits on an unavailable upstream.
	vidRushImageAcquireTimeout      = 15 * time.Second
	vidRushGenerationAcquireTimeout = 2 * time.Minute
	vidRushVerifyTimeout            = 20 * time.Second
	// Search providers routinely return a mixture of hotlink-protected,
	// corrupt and valid URLs. Keep the candidate set bounded upstream, but
	// allow enough acquisition attempts to reach the requested number of
	// durable verified images without ever promoting an unverified hit.
	// Search providers commonly place unusable hotlinks before downloadable
	// images. Keep trying the bounded candidate pool until the scene reaches
	// its target instead of turning the first few bad URLs into a false miss.
	vidRushImageAcquireSlack = 20
)

func NewVidRushMaterializationProcessor(providers *VidRushAssetProviderRegistry, finalizer scriptports.VidRushArtifactFinalizer, metrics ...VidRushTimingMetrics) *VidRushMaterializationProcessor {
	return NewVidRushMaterializationProcessorWithCatalog(providers, finalizer, nil, nil, metrics...)
}

func NewVidRushMaterializationProcessorWithCatalog(providers *VidRushAssetProviderRegistry, finalizer scriptports.VidRushArtifactFinalizer, cache scriptports.VidRushCachePort, catalog entitycatalog.Repository, metrics ...VidRushTimingMetrics) *VidRushMaterializationProcessor {
	var m VidRushTimingMetrics
	if len(metrics) > 0 {
		m = metrics[0]
	}
	return &VidRushMaterializationProcessor{providers: providers, finalizer: finalizer, cache: cache, catalog: catalog, metrics: m}
}

// WithMediaSampler installs the canonical selection port. Materialization
// requires this port before binding a primary video.
func (p *VidRushMaterializationProcessor) WithMediaSampler(sampler scriptports.MediaSamplerPort) *VidRushMaterializationProcessor {
	if p != nil {
		p.sampler = sampler
	}
	return p
}

// WithMediaSamplerGroup installs the optional MultiImage 2.0 selection port.
// When installed, the final secondary-image set of a scene is re-selected
// through the sampler's group operation (2–5 distinct ranked winners)
// instead of the deterministic exact selection alone. Fail-open: any group
// error keeps the exact selection, never an incomplete scene.
func (p *VidRushMaterializationProcessor) WithMediaSamplerGroup(group scriptports.MediaSamplerGroupPort) *VidRushMaterializationProcessor {
	if p != nil {
		p.groupSampler = group
	}
	return p
}

func (p *VidRushMaterializationProcessor) Name() ProcessorName {
	return ProcessorVidRushMaterialization
}

func (p *VidRushMaterializationProcessor) Policy(plan *scriptpkg.ResolvedGenerationPlan) ProcessorPolicy {
	if plan != nil && (providerEnabledForVidRush(plan, scriptpkg.VidRushProviderInternetImages) ||
		providerEnabledForVidRush(plan, scriptpkg.VidRushProviderImageGeneration)) {
		return ProcessorRequired
	}
	return ProcessorBestEffort
}

func (p *VidRushMaterializationProcessor) Process(ctx context.Context, plan *scriptpkg.ResolvedGenerationPlan, input ProcessInput) (*PostProcessResult, error) {
	if p == nil {
		return nil, fmt.Errorf("vidrush materialization: processor not configured")
	}
	if result, handled := p.metadataOnlyResult(plan, input); handled {
		return result, nil
	}
	if !plan.RequestsImageAcquisition() {
		// Extraction is still required for text/phrase overlays, but no image
		// lane exists to acquire. Skip the provider/catalog path entirely.
		return &PostProcessResult{VidRushSegments: input.VidRushSegments}, nil
	}
	if allSegmentsFixedMedia(input.SpecScene, input.VidRushSegments) {
		segments := make([]scriptpkg.VidRushSegmentResult, 0, len(input.VidRushSegments))
		for _, segment := range input.VidRushSegments {
			cloned := CloneVidRushSegmentResult(segment)
			cloned.ExecutionMode = scriptpkg.SceneExecutionFixedMedia
			segments = append(segments, cloned)
		}
		return &PostProcessResult{VidRushSegments: segments, Changed: true}, nil
	}
	if err := materializationDependenciesError(plan, input, p.providers, p.finalizer); err != nil {
		return nil, err
	}
	if p.providers == nil || p.finalizer == nil {
		return &PostProcessResult{}, nil
	}
	if err := requireVidRushEnabledProviders(plan, p.providers); err != nil {
		return nil, err
	}
	if len(input.VidRushSegments) == 0 {
		return &PostProcessResult{}, nil
	}

	processed, err := concurrent.Map(ctx, input.VidRushSegments, materializationWorkers(plan), func(ctx context.Context, _ int, segment scriptpkg.VidRushSegmentResult) (vidRushMaterializedSegment, error) {
		if _, ok := stockBindingForSegment(plan, input.StockBindings, segment); ok {
			return p.materializeStockBoundEntityImages(ctx, plan, segment)
		}
		return p.materializeOne(ctx, plan, segment)
	})
	if err != nil {
		return nil, fmt.Errorf("vidrush materialization: bounded segment workers: %w", err)
	}
	p.selectMaterializedImageGroups(ctx, plan, input.VidRushSegments, processed)
	// Entity images on a stock-bound scene are OVERLAYS, not scene media.
	// Group sampling can repopulate SecondaryImages from the candidate pool;
	// clear that projection again so STOCK ISOLATION keeps certifying the
	// scene's provider-free media surface while the annotations keep their
	// resolved portrait bindings.
	for i := range processed {
		if _, stockBound := stockBindingForSegment(plan, input.StockBindings, processed[i].result); stockBound {
			clearStockBoundSceneImages(&processed[i].result)
		}
	}
	segments := make([]scriptpkg.VidRushSegmentResult, 0, len(processed))
	var warnings []string
	for _, item := range processed {
		segments = append(segments, item.result)
		warnings = append(warnings, item.warnings...)
	}
	// Per-scene materialization can pick the same durable asset in two scenes.
	// Collapse the reuse after all scenes are known and refill from each later
	// scene's materialized pool, so uniqueness does not trade away image slots.
	dedupeMaterializedImagesAcrossSegments(plan, segments)

	// Internet-image discovery runs before materialization, when candidates
	// still have only remote provenance. Re-project entity bindings after the
	// common finalizer has persisted the assets so the SpecScene receives the
	// durable AssetID/DriveLink rather than the earlier not_found result.
	var entityImagePolicy mediadomain.EntityImagePolicy
	if plan != nil {
		entityImagePolicy = plan.MediaPlan.Extraction.EntityImages
		entityImagePolicy.Enabled = entityImageSurfaceEnabled(plan)
	}
	if entityImagePolicy.PerScene() && p.catalog != nil {
		// Materialization selects a bounded set independently for each scene.
		// That set can collapse to the same top-ranked photo on every occurrence,
		// even though the durable entity catalog already contains other verified
		// variants. Rehydrate the shared pool before per-scene binding so its
		// run-scoped used-candidate ledger can distribute distinct photos.
		pools := make(map[string][]scriptpkg.SegmentAssetCandidate)
		for _, scene := range input.SpecScene.Scenes {
			if scene.Annotations == nil {
				continue
			}
			for _, entity := range scene.Annotations.PrimaryEntities {
				if !strings.EqualFold(strings.TrimSpace(entity.Type), "PERSON") {
					continue
				}
				name := strings.TrimSpace(entity.CanonicalName)
				if name == "" {
					name = strings.TrimSpace(entity.Text)
				}
				identity, identityErr := entitycatalog.CanonicalizePersonName(name)
				if identityErr != nil || identity.CanonicalEntityID == "" {
					continue
				}
				if _, loaded := pools[identity.CanonicalEntityID]; loaded {
					continue
				}
				pool, poolErr := entityImageCatalogCandidates(ctx, p.catalog, identity, entityImageCatalogPoolSize, p.contentStore, entityImagePolicy.MaxPerEntity)
				if poolErr != nil {
					return nil, fmt.Errorf("vidrush materialization: load per-scene entity image pool %s: %w", identity.CanonicalEntityID, poolErr)
				}
				pools[identity.CanonicalEntityID] = pool.Candidates
			}
		}
		if len(pools) > 0 {
			for i := range segments {
				for _, candidates := range pools {
					segments[i].Assets.Candidates = AppendProviderCandidatesUnique(segments[i].Assets.Candidates, candidates)
				}
			}
		}
	}
	updatedSpecScene := projectEntityImageBindingsForRun(input.SpecScene, segments, entityImagePolicy, plan.MotionSeed)
	// Entity-image candidates have now been projected onto their owning
	// annotations. A stock-bound scene may carry them during that projection,
	// but they are not scene media and must not cross the certification
	// boundary as provider candidates.
	for i := range segments {
		if _, stockBound := stockBindingForSegment(plan, nil, segments[i]); stockBound {
			segments[i].Assets.Candidates = nil
		}
	}
	return &PostProcessResult{
		VidRushSegments:  segments,
		UpdatedSpecScene: updatedSpecScene,
		SpecSceneChanged: len(updatedSpecScene.Scenes) > 0,
		Warnings:         warnings,
		Changed:          true,
	}, nil
}

// Materialize implements the single-segment materialization boundary consumed
// by the incremental VidRush coordinator. It reuses materializeOne so the
// acquire → verify → finalize stage is implemented exactly once, and it
// returns an immutable result without mutating shared scene state.
func (p *VidRushMaterializationProcessor) Materialize(ctx context.Context, plan *scriptpkg.ResolvedGenerationPlan, segment scriptpkg.VidRushSegmentResult) (scriptpkg.VidRushSegmentResult, error) {
	if p == nil {
		return scriptpkg.VidRushSegmentResult{}, fmt.Errorf("vidrush materialization: processor not configured")
	}
	if result, handled := p.metadataOnlyResult(plan, ProcessInput{VidRushSegments: []scriptpkg.VidRushSegmentResult{segment}}); handled {
		return result.VidRushSegments[0], nil
	}
	if !plan.RequestsImageAcquisition() {
		// Incremental scene enrichment still runs for text/phrase overlays.
		// With no image lane, the provider/catalog materialization must be a
		// no-op here exactly as it is in Process.
		return segment, nil
	}
	if segment.ExecutionMode.IsFixedMedia() {
		cloned := CloneVidRushSegmentResult(segment)
		cloned.ExecutionMode = scriptpkg.SceneExecutionFixedMedia
		return cloned, nil
	}
	if _, stockBound := stockBindingForSegment(plan, nil, segment); stockBound {
		result, err := p.materializeStockBoundEntityImages(ctx, plan, segment)
		return result.result, err
	}
	if err := materializationDependenciesError(plan, ProcessInput{VidRushSegments: []scriptpkg.VidRushSegmentResult{segment}}, p.providers, p.finalizer); err != nil {
		return scriptpkg.VidRushSegmentResult{}, err
	}
	if p.providers == nil || p.finalizer == nil {
		return CloneVidRushSegmentResult(segment), nil
	}
	if err := requireVidRushEnabledProviders(plan, p.providers); err != nil {
		return scriptpkg.VidRushSegmentResult{}, err
	}
	if p.log != nil {
		driveFolderID := ""
		planTitle := ""
		planLanguage := ""
		if plan != nil {
			driveFolderID = strings.TrimSpace(plan.DriveFolderID)
			planTitle = plan.Title
			planLanguage = plan.Language
		}
		p.log.Info("VidRush materialization started", zap.String("segment_id", segment.SegmentID), zap.Int("candidates", len(segment.Assets.Candidates)), zap.Int("secondary_images", len(segment.Assets.SecondaryImages)), zap.String("mode", plan.MediaPlan.Materialization.Mode), zap.String("drive_folder_id", driveFolderID), zap.String("plan_title", planTitle), zap.String("plan_language", planLanguage))
	}
	out, err := p.materializeOne(ctx, plan, segment)
	if err != nil {
		return scriptpkg.VidRushSegmentResult{}, err
	}
	p.selectMaterializedImageGroups(ctx, plan, []scriptpkg.VidRushSegmentResult{segment}, []vidRushMaterializedSegment{out})
	out.result.Warnings = append(out.result.Warnings, out.warnings...)
	if p.log != nil {
		p.log.Info("VidRush materialization completed", zap.String("segment_id", segment.SegmentID), zap.Int("selected_images", len(out.result.Assets.SecondaryImages)), zap.Int("materialized_candidates", len(out.result.Assets.Candidates)), zap.Strings("warnings", out.warnings))
	}
	return out.result, nil
}

// materializeStockBoundEntityImages permits the explicit named-entity image
// sidecar policy on a stock video scene. The primary stock video remains
// authoritative; only verified internet-image overlays pass through the
// shared acquire/verify/finalize path.
func (p *VidRushMaterializationProcessor) materializeStockBoundEntityImages(ctx context.Context, plan *scriptpkg.ResolvedGenerationPlan, segment scriptpkg.VidRushSegmentResult) (vidRushMaterializedSegment, error) {
	cloned := CloneVidRushSegmentResult(segment)
	cloned.Cache.ImageGeneration = "BYPASSED"
	cloned.Cache.YouTube = "BYPASSED"
	cloned.Cache.Binding = "STOCK_BOUND"
	if !stockBoundImageOverlaysEnabled(plan) || p.providers == nil || p.finalizer == nil {
		cloned.Cache.InternetImages = "BYPASSED"
		return vidRushMaterializedSegment{result: cloned}, nil
	}
	imagePlan := *plan
	imagePlan.MediaPlan = plan.MediaPlan.Clone()
	imagePlan.MediaPlan.ProviderPolicy.YouTube = mediadomain.MediaToggleDisabled
	imagePlan.MediaPlan.ProviderPolicy.ImageGeneration = mediadomain.MediaToggleDisabled
	imagePlan.MediaPlan.ProviderPolicy.InternetImages = mediadomain.MediaToggleEnabled
	primary := cloned.Assets.PrimaryVideo
	materialized, err := p.materializeOne(ctx, &imagePlan, cloned)
	if err != nil {
		return vidRushMaterializedSegment{}, err
	}
	materialized.result.Assets.PrimaryVideo = primary
	// The sidecar's verified portraits are entity-overlay assets. Keeping
	// them in SecondaryImages would make the scene look provider-backed to
	// STOCK ISOLATION and to the scene-media consumers. The Candidates list
	// remains the binding source for projectEntityImageBindings.
	clearStockBoundSceneImages(&materialized.result)
	materialized.result.Cache.ImageGeneration = "BYPASSED"
	materialized.result.Cache.YouTube = "BYPASSED"
	materialized.result.Cache.Binding = "STOCK_BOUND"
	return materialized, nil
}

// clearStockBoundSceneImages removes provider image selections from a
// stock-bound scene's media surface. Entity-image candidates stay available in
// Assets.Candidates for annotation binding; they never become scene media.
func clearStockBoundSceneImages(segment *scriptpkg.VidRushSegmentResult) {
	if segment == nil {
		return
	}
	segment.Assets.SecondaryImages = nil
	segment.Assets.GeneratedImages = nil
}

func stockBoundImageOverlaysEnabled(plan *scriptpkg.ResolvedGenerationPlan) bool {
	if plan == nil || !plan.MediaPlan.ProviderPolicy.InternetImages.AsBool() ||
		plan.MediaPlan.Extraction.ImageSearchMode == mediadomain.ImageSearchModeDisabled {
		return false
	}
	if plan.MediaPlan.Extraction.EntityImages.Enabled && plan.MediaPlan.Extraction.EntityImages.PerScene() {
		return true
	}
	// Generic contextual image retrieval has its own request surface. It must
	// remain available on stock-bound scenes even when risky entity portraits
	// are disabled; the direct stock binding still owns the scene's video.
	return plan.OverlayCategories[scriptpkg.OverlayCategoryImages] == scriptpkg.ToggleEnabled
}

func (p *VidRushMaterializationProcessor) hydrateEntityCatalogMaterialization(ctx context.Context, candidate scriptpkg.SegmentAssetCandidate) (scriptpkg.SegmentAssetCandidate, error) {
	if p == nil || p.catalog == nil || !strings.EqualFold(strings.TrimSpace(candidate.Provider), scriptpkg.VidRushProviderInternetImages) {
		return candidate, nil
	}
	if rawID := strings.TrimPrefix(strings.TrimSpace(candidate.AssetID), "entity-image-"); rawID != strings.TrimSpace(candidate.AssetID) {
		if candidateID, err := strconv.ParseInt(rawID, 10, 64); err == nil && candidateID > 0 {
			materialization, matErr := p.catalog.GetMaterialization(ctx, candidateID)
			if matErr != nil && !errors.Is(matErr, entitycatalog.ErrCandidateNotFound) {
				return candidate, matErr
			}
			materialization = p.reconcileMaterializationDriveFileID(ctx, materialization)
			if hydrated, ok := applyEntityImageCatalogMaterialization(candidate, materialization, p.contentStore); ok {
				return hydrated, nil
			}
		}
	}
	entityName := strings.TrimSpace(candidate.Entity)
	if entityName == "" || strings.TrimSpace(candidate.SourceURL) == "" {
		return candidate, nil
	}
	identity, err := entitycatalog.CanonicalizePersonName(entityName)
	if err != nil {
		return candidate, nil
	}
	rows, err := p.catalog.ListCandidates(ctx, identity.CanonicalEntityID, 100)
	if err != nil {
		if errors.Is(err, entitycatalog.ErrEntityNotFound) {
			return candidate, nil
		}
		return candidate, err
	}
	for _, row := range rows {
		if !strings.EqualFold(strings.TrimSpace(row.SourceURL), strings.TrimSpace(candidate.SourceURL)) {
			continue
		}
		materialization, matErr := p.catalog.GetMaterialization(ctx, row.ID)
		if matErr != nil {
			return candidate, matErr
		}
		materialization = p.reconcileMaterializationDriveFileID(ctx, materialization)
		if hydrated, ok := applyEntityImageCatalogMaterialization(candidate, materialization, p.contentStore); ok {
			return hydrated, nil
		}
	}
	return candidate, nil
}

// reconcileMaterializationDriveFileID backfills the stable Drive file id for
// rows written before it was persisted. The link is the only source, so an
// empty or non-Drive link leaves the row untouched.
func (p *VidRushMaterializationProcessor) reconcileMaterializationDriveFileID(ctx context.Context, materialization *entitycatalog.Materialization) *entitycatalog.Materialization {
	if p == nil || p.catalog == nil || materialization == nil || strings.TrimSpace(materialization.DriveFileID) != "" {
		return materialization
	}
	fileID := driveFileIDFromLink(materialization.DriveLink)
	if fileID == "" {
		return materialization
	}
	materialization.DriveFileID = fileID
	if err := p.catalog.UpsertMaterialization(ctx, *materialization); err != nil {
		if p.log != nil {
			p.log.Warn("entity image catalog: drive_file_id backfill failed", zap.Error(err))
		}
	}
	return materialization
}

// entityImageCatalogStatusFailureFatal distinguishes an optional catalog
// bookkeeping failure from a required acquisition failure. Only an explicit
// required entity-image contract may fail the run on a transition error; any
// other catalog error remains visible as a real failure.
func entityImageCatalogStatusFailureFatal(plan *scriptpkg.ResolvedGenerationPlan, err error) bool {
	if err == nil {
		return false
	}
	if !errors.Is(err, entitycatalog.ErrInvalidCandidateTransition) {
		return true
	}
	if plan == nil || !plan.MediaPlan.Extraction.EntityImages.Enabled {
		return true
	}
	return plan.MediaPlan.Extraction.EntityImages.Required
}

func (p *VidRushMaterializationProcessor) persistEntityCatalogMaterialization(ctx context.Context, plan *scriptpkg.ResolvedGenerationPlan, discovered, persisted scriptpkg.SegmentAssetCandidate) error {
	if p == nil || p.catalog == nil || !strings.EqualFold(strings.TrimSpace(discovered.Provider), scriptpkg.VidRushProviderInternetImages) {
		return nil
	}
	outcome := scriptmetrics.EntityImageOutcomeSuccess
	defer func() {
		incEntityImageCatalogLifecycle(p.metrics, scriptmetrics.EntityImageStageCatalogPersist, outcome)
	}()
	candidateID, err := entityImageCatalogCandidateID(ctx, p.catalog, discovered)
	if err != nil {
		outcome = scriptmetrics.EntityImageOutcomeFailure
		return err
	}
	if candidateID < 1 {
		return nil
	}
	// A catalog-managed image is reusable only when its canonical materialization
	// is durable. The durable locator is the content address, backed by a Drive
	// copy OR the local CAS object (CAS-first); a Drive-only requirement would
	// reject every image the deliverables policy keeps local.
	if strings.TrimSpace(persisted.AssetID) == "" || !hasDurableImageLocation(persisted) {
		outcome = scriptmetrics.EntityImageOutcomeFailure
		return fmt.Errorf("entity image catalog: materialized candidate %d is missing asset_id, content_sha256, or a durable location", candidateID)
	}
	now := time.Now().UTC()
	// The catalog projection keys the asset by its content address, the same
	// identity the job result and the audit expose. The media asset row keeps
	// its descriptive id; this row is a join key, not a filename.
	if err := p.catalog.UpsertMaterialization(ctx, entitycatalog.Materialization{
		CandidateID: candidateID, AssetID: withStableImageAssetID(persisted).AssetID, ContentSHA256: persisted.ContentSHA256,
		DriveFileID: driveFileIDFromLink(persisted.DriveLink),
		DriveLink:   persisted.DriveLink,
		Status:      entitycatalog.MaterializationStatusMaterialized,
		// No local path is recorded: the row is durable media metadata, and a
		// filesystem path is not durable media metadata.
		MaterializedAt: now, LastVerifiedAt: now,
	}); err != nil {
		outcome = scriptmetrics.EntityImageOutcomeFailure
		return err
	}
	if err := p.catalog.SetCandidateStatus(ctx, candidateID, entitycatalog.CandidateStatusFresh); err != nil {
		if !entityImageCatalogStatusFailureFatal(plan, err) {
			// Optional entity imagery must degrade, not fail the whole scene.
			// The materialized bytes remain usable for this run; only the
			// catalog row could not be re-certified.
			outcome = scriptmetrics.EntityImageOutcomeSuccess
			if p.log != nil {
				p.log.Warn("entity image catalog status update skipped for optional entity imagery", zap.Error(err))
			}
			return nil
		}
		outcome = scriptmetrics.EntityImageOutcomeFailure
		return err
	}
	addEntityImageCatalogCandidates(p.metrics, scriptmetrics.EntityImageStageCatalogPersist, scriptmetrics.EntityImageOutcomeSuccess, 1)
	return nil
}
