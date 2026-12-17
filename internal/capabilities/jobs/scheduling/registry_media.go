package scheduling

import "time"

// registerMediaEntries registers all remaining media job types
// (video, catalog, content, system, AI image) into the canonical
// registry. Called by Compose() after the base registry is created.
//
// LONG-FILES-SPLIT-2026-07-06 Band A #7: extracted from registry.go's
// Compose() function per AGENTS.md Pattern 5.
func registerMediaEntries(r *Registry) {
	// ── YouTube ──
	registerMediaPolicy(r, JobPolicy{Completion: CompletionDeclaration{JobType: TypeYouTubeUpload, ArtifactOwnership: ArtifactOwnershipNone, FinalizationStrategy: FinalizationStrategyLegacyComplete}, Description: "YouTube upload", Timeout: 30 * time.Minute, DefaultMaxRetries: 2})

	// ── Catalog / sync ──
	registerMediaPolicy(r, JobPolicy{Completion: CompletionDeclaration{JobType: TypeCatalogSync, ArtifactOwnership: ArtifactOwnershipNone, FinalizationStrategy: FinalizationStrategyLegacyComplete}, Description: "Catalog synchronization", Timeout: 2 * time.Minute, DefaultMaxRetries: 2})
	registerMediaPolicy(r, JobPolicy{Completion: CompletionDeclaration{JobType: TypeArtlistRun, ArtifactOwnership: ArtifactOwnershipNone, FinalizationStrategy: FinalizationStrategyLegacyComplete}, Description: "Artlist run", Timeout: 30 * time.Minute, DefaultMaxRetries: 1})
	registerMediaPolicy(r, JobPolicy{Completion: CompletionDeclaration{JobType: TypeArtlistCacheRefresh, ArtifactOwnership: ArtifactOwnershipNone, FinalizationStrategy: FinalizationStrategyLegacyComplete}, Description: "Refresh a stale Artlist live-search cache entry", Timeout: 2 * time.Minute, DefaultMaxRetries: 3})
	registerMediaPolicy(r, JobPolicy{Completion: CompletionDeclaration{JobType: TypeDriveFolderSync, ArtifactOwnership: ArtifactOwnershipNone, FinalizationStrategy: FinalizationStrategyLegacyComplete}, Description: "Drive folder sync", Timeout: 30 * time.Minute, DefaultMaxRetries: 1})

	// ── Clip render (canonical VeloxEditing-compatible clip post-processing) ──
	// The worker commits its own derived media_assets row + provenance in a
	// per-job tx (mirror of media.clip), so the broker's legacy Complete is
	// the canonical mark-SUCCEEDED seam. ArtifactOwnershipApplication +
	// FinalizationStrategyLegacyComplete.
	// Concurrency: 2 applies to the SUBMIT half only. The submit worker does
	// local preparation (asset materialization, ASS compile, plan seal) and
	// returns without touching Chronon; the remote GPU has its own 2 lanes.
	// The settle half runs on a dedicated pool selected by render_phase=settle,
	// so it is not serialized by this value. Keep this at 2 until a cold-batch
	// measurement shows the local CPU/I/O can absorb more (CR-13).
	registerMediaPolicy(r, JobPolicy{Completion: CompletionDeclaration{JobType: TypeClipRender, ArtifactOwnership: ArtifactOwnershipApplication, FinalizationStrategy: FinalizationStrategyLegacyComplete}, Description: "Clip render (background/watermark/subtitles baked in one render pass -> VeloxEditing-compatible derived media asset + provenance)", Timeout: 30 * time.Minute, DefaultMaxRetries: 2, Concurrency: 2})

	// ── System ──
	// Maintenance VACUUM regularly exceeds 2 minutes on a multi-GB jobs DB
	// (measured 2026-12-16: context deadline exceeded mid-VACUUM on jobs.db
	// and the remaining planes). 30 minutes covers retention + VACUUM for all
	// four SQLite planes without cutting them off mid-write.
	registerMediaPolicy(r, JobPolicy{Completion: CompletionDeclaration{JobType: TypeSystemCleanup, ArtifactOwnership: ArtifactOwnershipNone, FinalizationStrategy: FinalizationStrategyLegacyComplete}, Description: "System cleanup", Timeout: 30 * time.Minute, DefaultMaxRetries: 1}) // ── AI Image Generation ──
	// FASE 2 (June 2026): ChromeImageProvider → Playwright → slides.new → Nano Banana Pro.
	registerMediaPolicy(r, JobPolicy{Completion: CompletionDeclaration{JobType: TypeImageGenerateGoogle, ArtifactOwnership: ArtifactOwnershipWorkerSpine, FinalizationStrategy: FinalizationStrategyCompleteWithArtifacts}, Description: "Google Slides AI image generation (Chrome + Playwright)", Timeout: 15 * time.Minute, DefaultMaxRetries: 2, RequiredCapabilities: []string{"image_gen_chrome"}})
}

// registerMediaPolicy makes a static registration failure loud at composition
// time. Compose() has no error return, so a duplicate or invalid policy must
// not silently disappear from the registry.
func registerMediaPolicy(r *Registry, policy JobPolicy) {
	if err := r.Register(policy); err != nil {
		panic("jobs: register media policy: " + err.Error())
	}
}
