// Package app — build_bundles_texttracks.go: composition glue for
// the TextTrackMaterializer + the asset.text.materialize job handler
// + the AcquireService (Fase 5).
//
// PR-PY-CLIPS-CORRETTE-TRADOTTE Fase 3 (July 2026).
// PR-PY-CLIPS-CORRETTE-TRADOTTE Fase 5 (July 2026): added
// AcquireService to the bundle so the backfill CLI can trigger
// the full 5-priority chain (DB → local VTT/SRT → YouTube subs →
// Whisper) when the source track is missing.
package buildbundle

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/assets/texttracks"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/translation"
	ytadapters "github.com/Marcuss-ops/PipelineGen/internal/capabilities/youtube/adapters"
	youtubeports "github.com/Marcuss-ops/PipelineGen/internal/capabilities/youtube/ports"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/delivery"
	drivepkg "github.com/Marcuss-ops/PipelineGen/internal/platform/drive"
	pgmedia "github.com/Marcuss-ops/PipelineGen/internal/platform/postgres/media"
	"go.uber.org/zap"

	"github.com/Marcuss-ops/PipelineGen/internal/platform/config"
)

// newPostgresMediaAssetLister returns the canonical PostgreSQL media SSOT clip
// reader for the batch/fan-out asset lookups (BackfillService + the
// `asset.text.materialize` handler). A closed media plane returns nil — the
// documented degraded signal, never a panicking searcher.
func newPostgresMediaAssetLister(mediaPG *sql.DB) texttracks.MediaAssetLister {
	if mediaPG == nil {
		return nil
	}
	return pgmedia.NewMediaClipAssetReader(pgmedia.NewMediaSearcher(mediaPG))
}

// subtitleRootLayoutResolver is the single owner of the subtitle-artifact
// Drive LAYOUT: <configured subtitle root>/<source video id>/ — exactly the
// folder the extraction pipeline uploaded the .txt transcript sidecar into — so
// the per-language .ass artifacts are co-located with it instead of being
// nested under the clips/media tree.
//
// It returns the ROOT plus the per-video child PATH and leaves the get-or-create
// to the publisher, which is the surface every composition that can publish
// subtitle artifacts already wires. Resolving the child id here instead would
// need the Drive folder-admin port, and that port is NOT present in every
// composition: the operator text-tracks backfill CLI publishes correctly while
// its folder admin is nil, so an admin-dependent resolver silently degraded to
// <clips root>/Ass Sub/ — splitting one clip's subtitles across two trees.
type subtitleRootLayoutResolver struct{ rootID string }

// NewSubtitleRootLayoutResolver returns nil when no subtitle root is
// configured: the BackfillService then keeps its documented legacy layout
// instead of failing the composition.
//
// Exported because there is more than one BackfillService construction site
// (the runtime bundle here and the operator CLI in cmd/admin) and the Drive
// layout MUST be identical for both: when the CLI omitted this seam every .ass
// it delivered landed in <clips root>/Ass Sub/ while the .txt sidecar sat in
// <subtitle root>/<videoID>/ — the split this resolver exists to remove.
func NewSubtitleRootLayoutResolver(rootID string) texttracks.SubtitleFolderResolver {
	if strings.TrimSpace(rootID) == "" {
		return nil
	}
	return &subtitleRootLayoutResolver{rootID: rootID}
}

func (r *subtitleRootLayoutResolver) ResolveSubtitleLocation(_ context.Context, assetID, sourceVideoID string) (texttracks.SubtitleLocation, error) {
	if r == nil || strings.TrimSpace(r.rootID) == "" {
		return texttracks.SubtitleLocation{}, nil
	}
	name := strings.TrimSpace(sourceVideoID)
	if name == "" {
		name = strings.TrimSpace(assetID)
	}
	if name == "" {
		return texttracks.SubtitleLocation{FolderID: r.rootID}, nil
	}
	// Mirror the extraction's own layout EXACTLY:
	// <subtitle root>/<SubtitleDriveGroup>/<videoID>/. The namespace segment is
	// the youtube drive adapter's constant, not a second literal, so the .txt
	// sidecar and the per-language .ass files can never drift into two trees.
	return texttracks.SubtitleLocation{
		FolderID: r.rootID,
		Subpath:  []string{ytadapters.SubtitleDriveGroup, name},
	}, nil
}

// TextTrackBundle groups the materializer + the broker-facing
// job handler + the acquire service (Fase 5) + the post-publish
// fan-out helper (Fase 4).
//
// Fase 4 (July 2026): FanOut is the canonical post-publish
// Stock, Voiceover) call to schedule asset.text.materialize
// translation jobs AFTER their canonical asset.index.requested
// outbox emission has committed. Exposing it on the bundle
// lets composition root thread it into every pipeline's
// finalizer without each pipeline importing the texttracks
// package directly.
type TextTrackBundle struct {
	Materializer   *texttracks.Materializer
	JobHandler     *texttracks.MaterializeJobHandler
	AcquireService *texttracks.AcquireService
	FanOut         *texttracks.MaterializeFanOut

	// Translator is the canonical clip-translation port (Argos primary +
	// Ollama fallback, or Ollama-only per translation_provider). Exposed so
	// other consumers (e.g. the multilingual render admin command's
	// CueTranslator) route through the SAME provider chain as the
	// materializer instead of reaching Ollama directly.
	Translator translation.TranslationPort

	// ArgosServer is the persistent Argos Translate sidecar adapter
	// (PR-ARGOS-TRANSLATION, Aug 2026). Exposed so the composition
	// root can register its Stop on graceful shutdown. nil when the
	// provider is ollama-only or the bridge is unavailable.
	ArgosServer *translation.ArgosServerTranslator
}

// AcquirePorts groups the two ports the AcquireService needs.
// The composition root derives them from the existing
// build_bundles_domain_media.go (SubtitleFetcherAdapter) and
// the AIBundle (WhisperTranscriberAdapter). Wrapping them in a
// single struct keeps the BuildTextTrackBundle signature
// stable when more ports are added in a future Fase.
type AcquirePorts struct {
	Subtitles youtubeports.SubtitleFetcherPort
	Whisper   youtubeports.WhisperTranscriberPort
	Drive     drivepkg.Reader
	CueWriter texttracks.TimedCueWriter

	// MediaAssets is the canonical PostgreSQL media SSOT reader used by
	// the BackfillService to load the asset behind an
	// `asset.text.materialize` job. It is SEPARATE from repos.ClipsRepo
	// on purpose: that facade is the legacy operational SQLite store, so
	// a clip the YouTube pipeline committed to PostgreSQL was invisible
	// to the fan-out and the job dead-lettered with "asset not found for
	// acquisition" (no translations, no subtitle artifacts). Optional:
	// nil keeps the legacy facade as the documented degraded path.
	MediaAssets texttracks.MediaAssetLister

	// SubtitleFolders is the single owner of the subtitle artifact Drive
	// FOLDER, so .ass and .txt share one per-video destination. Optional:
	// nil keeps the legacy asset-folder + "Ass Sub" layout.
	SubtitleFolders texttracks.SubtitleFolderResolver
}

// unavailableTranslationPort keeps composition bootable when the local Argos
// sidecar cannot be constructed. Every call fails closed instead of silently
// switching to a non-reproducible provider.
type unavailableTranslationPort struct{ err error }

func (p unavailableTranslationPort) Translate(context.Context, translation.TranslationCommand) (translation.TranslationResult, error) {
	if p.err != nil {
		return translation.TranslationResult{}, p.err
	}
	return translation.TranslationResult{}, fmt.Errorf("local translator unavailable")
}

// BuildTextTrackBundle constructs the canonical bundle.
//
// godlike/07 fail-closed: a nil dep or invalid config
// surfaces as a typed error.
//
// Fase 4 (July 2026): the FanOut field is left nil here so
// existing callers do NOT need to thread a jobs.Enqueuer
// through this constructor. Composition roots that wire
// FanOut (e.g. production NewComposition) must call
// WireTextTracksFanOut(textTracks, jobsService, log) AFTER
// BuildTextTrackBundle returns. This is a godlike/07
// backward-compatible split: the FanOut wiring is a
// forward-only addition; tests + compositions that don't
// need FanOut continue to work unchanged.
func BuildTextTrackBundle(
	cfg *config.Config,
	repos *RepoBundle,
	ai *AIBundle,
	outbox *OutboxBundle,
	acquirePorts *AcquirePorts,
	publisher delivery.Publisher,
	log *zap.Logger,
) (*TextTrackBundle, error) {
	if repos == nil || repos.TextTrackRepo == nil {
		return nil, fmt.Errorf("compose texttracks: RepoBundle.TextTrackRepo is required")
	}
	if outbox == nil || outbox.EventsRepo == nil {
		return nil, fmt.Errorf("compose texttracks: OutboxBundle.EventsRepo is required")
	}
	if log == nil {
		return nil, fmt.Errorf("compose texttracks: log is required")
	}

	mlCfg := ActiveMultilingualConfig(cfg)
	registry, err := BuildLanguageRegistry(mlCfg)
	if err != nil {
		return nil, fmt.Errorf("compose texttracks: language registry: %w", err)
	}

	// Clip subtitle tracks must be translated locally and reproducibly.
	// Keep Ollama out of this materializer even if it is wired for other
	// application features; failed/missing Argos models fail the backfill and
	// can be retried after installing the local language pair.
	ollamaModel := resolveTranslationModel(mlCfg.TranslationPolicy)
	// The service can start from any working directory: a relative
	// python_scripts_dir / argos_package_dir silently loses the bridge script
	// or the models and disables translation after the GPU renders. Resolve
	// both at composition time.
	scriptsDir := absolutePath(cfg.Paths.PythonScriptsDir)
	packageDir := absolutePath(cfg.Paths.ArgosPackageDir)
	server, argosErr := translation.NewArgosServerTranslator(
		translation.ArgosServerConfig{
			ScriptsDir: scriptsDir,
			PythonBin:  cfg.Paths.ArgosPythonBin,
			PackageDir: packageDir,
			// Pivot pairs (it->en->pt/id/tr) run two CPU NMT passes on a long
			// scene; the 60s adapter default timed out and failed whole
			// languages. Keep the request bounded, but above the pivot cost.
			RequestTimeout: 180 * time.Second,
		}, log,
	)
	if argosErr != nil {
		// Composition may start from an arbitrary working directory (tests,
		// service managers, containers). Keep the service bootable, but leave
		// translation unavailable instead of silently switching to Ollama.
		log.Warn("local Argos translator unavailable; clip subtitle backfills will fail closed", zap.Error(argosErr))
	}
	var argosServer = server
	var clipTranslator translation.TranslationPort
	if server != nil {
		clipTranslator = translation.NewFallbackTranslator(server, nil, log)
	}
	materializerTranslator := clipTranslator
	if materializerTranslator == nil {
		materializerTranslator = unavailableTranslationPort{err: fmt.Errorf("local Argos translator unavailable; clip subtitle translation is disabled: %w", argosErr)}
	}
	translationModel := translation.ArgosTranslationModel
	modelVersion := translation.ArgosTranslationModelVersion
	log.Info("local Argos translator wired for clip subtitle tracks (no remote fallback)")

	resolverCfg := texttracks.ResolverConfig{
		Registry:          registry,
		SourceLanguage:    mlCfg.SourceLanguage,
		ModelVersion:      modelVersion,
		PromptVersion:     resolveTranslationPromptVersion(cfg),
		TranslationPolicy: mlCfg.TranslationPolicy,
		TranslationModel:  translationModel,
		OllamaModel:       ollamaModel,
	}

	materializer, err := texttracks.NewMaterializer(
		repos.TextTrackRepo,
		materializerTranslator,
		outbox.EventsRepo,
		resolverCfg,
		log,
	)
	if err != nil {
		return nil, fmt.Errorf("compose texttracks: materializer: %w", err)
	}
	// Parallel per-language translation fan-out (A2, October 2026). The
	// upstream translator is the dominant per-language cost; overlapping the
	// calls hides its latency. DEFAULT = full expansion (10, one in-flight
	// call per target language), configured via
	// media.multilingual.texttracks_fanout / PIPELINEGEN_TEXTTRACKS_FANOUT;
	// 1 is the documented sequential rollback. The knob and its clamp live on
	// config.MultilingualConfig (godlike/06 SSOT for operator knobs).
	materializer.SetConcurrency(mlCfg.FanoutConcurrency())

	// POSTGRES-MEDIA-CUTOVER (September 2026): route the post-translation
	// reindex through the PostgreSQL media index plane and recompose
	// media_assets.search_text before requesting it.
	//
	// BEFORE this wiring the materializer emitted asset.index.requested into
	// the operational SQLite outbox. The SQLite outbox has NO media handler
	// in any mode (assertSingleMediaIndexOwner fails boot closed on one), so
	// every post-translation reindex silently dead-lettered and the nine
	// translated transcripts never reached pgvector — even though their rows
	// were durably present in asset_text_tracks.
	if outbox.MediaIndexRequester != nil {
		materializer.SetIndexRequester(outbox.MediaIndexRequester)
	}
	if outbox.MediaSearchTextRebuilder != nil {
		materializer.SetSearchTextRebuilder(outbox.MediaSearchTextRebuilder)
	}
	if outbox.MediaIndexRequester == nil {
		log.Warn("POSTGRES-MEDIA-CUTOVER: no PostgreSQL media index requester wired — asset.text.materialize reindex requests fall back to the operational SQLite outbox, which owns no media index handler (graceful degrade, godlike/07)")
	}

	handler := texttracks.NewMaterializeJobHandler(materializer, log)

	// AcquireService (Fase 5): wraps the SubtitleFetcherPort
	// + WhisperTranscriberPort into a single typed surface for
	// the backfill CLI. Both ports are OPTIONAL — the
	// AcquireService silently skips a nil port (the chain
	// falls through to the next priority). This preserves
	// backward compat: dev/test compositions can pass a nil
	// AcquirePorts to get a backfill CLI that only does
	// translation fan-out (no source acquisition).
	var acquireService *texttracks.AcquireService
	if acquirePorts != nil {
		// texttracks.SubtitlesPort is a NARROW interface
		// (only FetchSegmentSubtitles). The concrete
		// *ytinfra.SubtitleFetcherAdapter satisfies both
		// the narrow texttracks interface AND the full
		// youtubeports.SubtitleFetcherPort — we just pass
		// the same instance to the narrow type assertion
		// (structural typing in Go).
		var subsPort texttracks.SubtitlesPort
		if acquirePorts.Subtitles != nil {
			if sp, ok := acquirePorts.Subtitles.(texttracks.SubtitlesPort); ok {
				subsPort = sp
			} else {
				return nil, fmt.Errorf("compose texttracks: acquirePorts.Subtitles does not satisfy texttracks.SubtitlesPort (got %T)", acquirePorts.Subtitles)
			}
		}
		var whispPort texttracks.WhisperPort
		if acquirePorts.Whisper != nil {
			if wp, ok := acquirePorts.Whisper.(texttracks.WhisperPort); ok {
				whispPort = wp
			} else {
				return nil, fmt.Errorf("compose texttracks: acquirePorts.Whisper does not satisfy texttracks.WhisperPort (got %T)", acquirePorts.Whisper)
			}
		}
		acquireService, err = texttracks.NewAcquireService(subsPort, whispPort, log)
		if err != nil {
			return nil, fmt.Errorf("compose texttracks: acquire service: %w", err)
		}
		if acquirePorts.Drive != nil {
			acquireService.WithDrive(acquirePorts.Drive)
		}
	}
	// MEDIA DEMOLITION graceful degrade (September 2026): the automatic
	// backfill writes cue segments through the canonical media writer
	// (TimedCueWriter over the PostgreSQL media SSOT). When the media
	// plane is NOT DEPLOYED the CueWriter port is nil — skip the backfill
	// registration instead of failing the whole composition (godlike/07:
	// degraded is honest; the backfill CLI remains available explicitly).
	if acquirePorts == nil || acquirePorts.CueWriter == nil {
		log.Warn("POSTGRES-MEDIA-CUTOVER: media PostgreSQL unavailable — automatic text-track backfill NOT registered (cues writer is the canonical media writer; graceful degrade, godlike/07)")
	} else {
		// POSTGRES-MEDIA-CUTOVER: the backfill's asset reader MUST be the
		// PostgreSQL media SSOT. Wiring the legacy SQLite facade here made
		// the direct YouTube fan-out read a catalog that does not contain
		// the clip it had just committed to PostgreSQL, so
		// `asset.text.materialize` dead-lettered with "asset not found for
		// acquisition" and the clip received no translations and no
		// subtitle artifacts.
		clipsLister := texttracks.MediaAssetLister(repos.ClipsRepo)
		if acquirePorts.MediaAssets != nil {
			clipsLister = acquirePorts.MediaAssets
		} else {
			log.Warn("POSTGRES-MEDIA-CUTOVER: backfill asset reader is the LEGACY SQLite facade (PostgreSQL media reader not wired) — a clip committed to the media SSOT will not be found by asset.text.materialize (graceful degrade, godlike/07)")
		}
		backfill, err := texttracks.NewBackfillService(texttracks.BackfillServiceDeps{
			Data: texttracks.BackfillDataDeps{
				Clips:      clipsLister,
				Repo:       repos.TextTrackRepo,
				Cues:       acquirePorts.CueWriter,
				SubArtRepo: repos.SubtitleArtifactRepo,
			},
			Pipeline: texttracks.BackfillPipelineDeps{
				Materializer: materializer,
				Acquirer:     acquireService,
			},
			Delivery: texttracks.BackfillDeliveryDeps{
				Publisher:       publisher,
				DriveFolderID:   cfg.Drive.ClipsFolder(),
				SubtitleFolders: acquirePorts.SubtitleFolders,
				// Timing-faithful alignment: each source cue is translated
				// individually so a translated segment keeps its source cue's
				// exact window (1:1). It goes through the SAME clipTranslator
				// every other consumer uses (Argos primary + Ollama fallback),
				// and a per-language failure degrades to CuesWithText instead
				// of leaving the language without an artifact.
				CueTranslator: texttracks.NewCueTranslator(materializerTranslator, mlCfg.SourceLanguage, ollamaModel, resolveCueTranslationConcurrency(cfg), log),
			},
			Log: log,
		})
		if err != nil {
			return nil, fmt.Errorf("compose texttracks: automatic backfill: %w", err)
		}
		handler.WithBackfill(backfill)
	}

	return &TextTrackBundle{
		Materializer:   materializer,
		JobHandler:     handler,
		AcquireService: acquireService,
		Translator:     clipTranslator,
		ArgosServer:    argosServer,
		// FanOut is populated by WireTextTracksFanOut (called
		// after NewComposition assembles the JobsBundle so the
		// fan-out can reach the broker).
	}, nil
}

// WireTextTracksFanOut populates the TextTrackBundle.FanOut
// field with a MaterializeFanOut wired to the canonical
// jobs broker. Composition root (internal/app/composition.go)
// calls this AFTER BuildTextTrackBundle returns + AFTER
// JobsBundle has been built (so the enqueuer surface is
// available). nil-tolerant: when jobsService is nil (test
// fixtures, disabled-mode wiring), FanOut stays nil and
// per-pipeline finalizers gracefully skip the fan-out call.
//
// godlike/07 NO-FAKE-AVAILABILITY: FanOut nil is observable
// to the finalizer hooks as a no-op (the helper returns
// nil error in disabled mode). Production composition MUST
// inject a non-nil jobsService to wire active fan-out.
//
// godlike/06 SSOT: this is the SOLE canonical wiring site
// for the post-publish enqueue helper. The 5 pipeline
// canonical AssetFinalizerTx post-commit hook) all reach
// FanOut via composition-root-threaded deps; no other site
// constructs a MaterializeFanOut.
func WireTextTracksFanOut(
	textTracks *TextTrackBundle,
	jobsService texttracks.MaterializeEnqueuer,
	log *zap.Logger,
) {
	if textTracks == nil {
		return
	}
	if jobsService == nil {
		// Disabled-mode wiring (test fixture or composition
		// opt-out). Log Info so operators can identify the
		// misconfiguration without a hard boot-time failure.
		if log != nil {
			log.Info("WireTextTracksFanOut: jobsService nil — FanOut disabled (per-pipeline finalizers will skip asset.text.materialize enqueue)")
		}
		return
	}
	textTracks.FanOut = texttracks.NewMaterializeFanOut(jobsService, log)
}

// WireTextTrackJobBindings registers the asset.text.materialize
// handler with the canonical jobs.Service.
func WireTextTrackJobBindings(
	textTracks *TextTrackBundle,
	jobsBundle *JobsBundle,
) error {
	if textTracks == nil || textTracks.JobHandler == nil {
		return fmt.Errorf("wire texttracks: TextTrackBundle.JobHandler is required")
	}
	if jobsBundle == nil || jobsBundle.Service == nil {
		return fmt.Errorf("wire texttracks: JobsBundle.Service is required")
	}
	if err := textTracks.JobHandler.Register(jobsBundle.Service); err != nil {
		return fmt.Errorf("wire texttracks: register handler: %w", err)
	}
	return nil
}

// BuildLanguageRegistry constructs the canonical
// asset.LanguageRegistry from cfg.MultilingualConfig. godlike/06
// SSOT: this helper is the SOLE canonical owner of the
// "YAML → registry" projection. Two-tier priority:
//
//  1. cfg.MultilingualConfig.Languages — the typed
//     `languages:` list (PR-CATALOG-MULTILINGUA step 3
//     SSOT). Each entry is verified by the
//     LanguageSpecSlice.UnmarshalYAML hook (legacy CSV
//     auto-promoted to defaults; struct-list preserved
//     verbatim).
//  2. asset.EmptyLanguageRegistry() — pipeline in disabled
//     mode. godlike/07 fail-closed; no silent fallback to
//     "en".
//
// Registry-construction errors (duplicate code, invalid spec)
// are returned to the caller — BuildTextTrackBundle surfaces
// them via the same `fmt.Errorf("…: %w", err)` chain that
// surfaces every other compose-time failure. godlike/07
// fail-closed does NOT require a panic: an error returned
// from the composition root IS the boot-time fail-fast.
func BuildLanguageRegistry(ml config.MultilingualConfig) (asset.LanguageRegistry, error) {
	if len(ml.Languages) > 0 {
		reg, err := asset.NewLanguageRegistry(ml.Languages)
		if err != nil {
			return nil, fmt.Errorf("typed Languages list rejected: %w", err)
		}
		return reg, nil
	}
	return asset.EmptyLanguageRegistry(), nil
}

// SubtitleAcquisitionLanguages resolves the ACQUISITION language set for the
// subtitle fetcher: exactly ONE source-language track, never the configured
// translation set.
//
// ACQUISITION vs MATERIALIZATION (Sept 2026): wiring the whole registry here
// (it,en,pl,ru,de,es,pt-BR,fr,tr,id) made yt-dlp ask YouTube for ten subtitle
// tracks in a single call, get HTTP 429 on the first and abort, leaving the
// clip with no transcript at all. The nine translations are the
// MATERIALIZATION stage's output (Argos/Ollama) and are never requested from
// YouTube. godlike/06 SSOT: this helper is the sole owner of that rule.
func SubtitleAcquisitionLanguages(ml config.MultilingualConfig) string {
	lang := strings.TrimSpace(ml.SourceLanguage)
	if lang == "" {
		return "en"
	}
	return lang
}

// BuildMultilingualLanguageCSV projects the canonical registry onto a
// deterministic comma-separated language list. Callers can filter the
// enabled set when a specific capability is needed (e.g. subtitle
// probing wants TranslateClips=true targets only).
func BuildMultilingualLanguageCSV(ml config.MultilingualConfig, filter func(asset.LanguageSpec) bool) (string, error) {
	reg, err := BuildLanguageRegistry(ml)
	if err != nil {
		return "", err
	}
	specs := reg.EnabledLanguages()
	codes := make([]string, 0, len(specs))
	for _, spec := range specs {
		if filter != nil && !filter(spec) {
			continue
		}
		codes = append(codes, spec.Code)
	}
	return buildBcp47CSV(codes), nil
}

// ActiveMultilingualConfig picks the nested media.multilingual config
// when present and falls back to the legacy top-level Multilingual
// block for back-compat tests and old YAMLs.
// absolutePath resolves a configured path against the process working
// directory, leaving empty values untouched.
func absolutePath(path string) string {
	path = strings.TrimSpace(path)
	if path == "" || filepath.IsAbs(path) {
		return path
	}
	if abs, err := filepath.Abs(path); err == nil {
		return abs
	}
	return path
}

func ActiveMultilingualConfig(cfg *config.Config) config.MultilingualConfig {
	if cfg == nil {
		return config.MultilingualConfig{}
	}
	nested := cfg.Media.Multilingual
	if len(nested.Languages) > 0 ||
		nested.Enabled ||
		nested.RequireLanguageCertainty ||
		nested.RequireTranscriptReady ||
		nested.RequireAllLanguagesBeforeVideo ||
		nested.SourceLanguage != "" ||
		nested.TranslationPolicy != "" ||
		nested.TranslationProvider != "" {
		return nested
	}
	return cfg.Multilingual
}

// resolveCueTranslationConcurrency maps scripts.translation_concurrency onto
// the per-cue subtitle fan-out width.
//
// godlike/06 (one owner per fact): the SAME operator knob that bounds the
// scene×language translation phase also bounds the per-cue subtitle fan-out, so
// the two paths cannot out-schedule the translator between themselves. Both
// hammer the same single upstream (one Ollama instance with
// OLLAMA_NUM_PARALLEL=3, or one local Argos sidecar whose own worker bound is
// ARGOS_SERVER_CONCURRENCY); a second, independent width is exactly how the
// pipeline ended up with 3+4+4 in flight against a 3-slot server.
// A missing/zero knob keeps the certified default.
func resolveCueTranslationConcurrency(cfg *config.Config) int {
	if cfg != nil && cfg.Scripts.TranslationConcurrency > 0 {
		return cfg.Scripts.TranslationConcurrency
	}
	return texttracks.DefaultCueTranslationConcurrency
}

// buildBcp47CSV normalizes language codes into the canonical CSV form the
// yt-dlp subtitle flags expect, dropping anything that normalizes to "und"
// (undetermined) instead of emitting an invalid tag.
func buildBcp47CSV(codes []string) string {
	var out []string
	for _, raw := range codes {
		normalized, err := asset.Normalize(raw)
		if err != nil || normalized == "und" {
			continue
		}
		out = append(out, normalized)
	}
	return strings.Join(out, ",")
}
