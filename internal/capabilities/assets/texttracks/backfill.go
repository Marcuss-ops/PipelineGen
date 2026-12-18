// Package texttracks — backfill.go (FACADE):
//
// godlike/06 SSOT: this file is the SOLE canonical owner of the
// BackfillService facade (struct + constructor + typed-port seam +
// DTOs). The per-responsibility split lives in:
//
//   - backfill_candidates.go : ListCandidates + IsAssetMissingForTargetSet
//     (pre-filter leaf)
//   - backfill_process.go    : (*BackfillService).ProcessAsset
//     (per-clip single-asset pipeline)
//   - backfill_acquire.go    : (*BackfillService).tryAcquire +
//     extractLocalPath + extractVideoID +
//     acquiredFromLabel + providerFromSourceType
//     (acquisition+save leaf + helpers)
//   - backfill_run.go        : (*BackfillService).Run
//     (high-level driver loop + counters)
//
// The CLI drives the loop via cmd/admin/text_tracks_backfill.go;
// the materializer (materializer.go) owns per-language fan-out;
// the acquire service (acquire.go) owns the source-text acquisition
// chain. Handlers MUST NOT re-implement the per-clip pipeline
// inline.
//
// godlike/07 fail-closed: the BackfillService never silently
// substitutes a missing source with an empty string. If the
// source track is not READY AND acquisition is not wired
// (acquirer == nil), the per-clip result carries a typed error;
// the CLI surfaces it in the report.
//
// Pipeline (Fase 5):
//  1. Read asset_text_tracks for the source language (priority 1).
//  2. If source is READY → fan-out to target languages via
//     Materializer.Materialize.
//  3. If source is missing AND acquirer is wired → call
//     AcquireService.Acquire (priorities 2-5: local VTT/SRT,
//     YouTube subs, Whisper). On success, save the acquired
//     text as a READY source track, then re-query and proceed
//     to step 2.
//  4. If source is missing AND acquirer is nil → surface
//     ErrNoSourceTrack; the operator can run a future
//     `acquire` subcommand to fill the gap.
package texttracks

import (
	"context"
	"fmt"
	asset "github.com/Marcuss-ops/PipelineGen/internal/kernel/asset"

	"github.com/Marcuss-ops/PipelineGen/internal/platform/delivery"
	"go.uber.org/zap"
	"golang.org/x/sync/singleflight"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset/detail"
)

// MediaAssetLister is the narrow port the BackfillService uses to
// query candidate media_assets rows. Production wired via the
// concrete *assets.ClipsRepository (which has a List method with
// the same signature); tests may swap fakes.
//
// godlike/06 SSOT: this interface is the SOLE canonical owner
// of the candidate-listing contract — the file system MUST
// traverse this interface for any "give me candidate clips"
// query. Inline List() calls are forbidden.
// SubtitleFolderResolver resolves the Drive DESTINATION that the per-language
// subtitle artifacts of an asset must be delivered into.
//
// It exists because a subtitle artifact is the SIBLING of the transcript
// sidecar the extraction already uploaded — the configured subtitle root under
// the source video id — and NOT a file of the clip's media folder. Before this
// seam the .txt landed in <subtitle root>/<videoID>/ while the .ass landed in
// <clips root>/Ass Sub/, so a single clip's subtitles were split across two
// Drive trees with no single owner of the layout. nil keeps the legacy
// behaviour (asset folder + "Ass Sub").
//
// It returns the ROOT plus the per-video CHILD path rather than an
// already-created folder id: creating the child needs a Drive folder-admin
// port that not every composition wires (the operator backfill CLI composes the
// publisher, not the folder admin), whereas the publisher get-or-creates the
// child path itself. Resolution therefore cannot silently degrade just because
// the folder admin is absent.
type SubtitleFolderResolver interface {
	ResolveSubtitleLocation(ctx context.Context, assetID, sourceVideoID string) (SubtitleLocation, error)
}

// SubtitleLocation is the publisher destination for subtitle artifacts.
type SubtitleLocation struct {
	// FolderID is the root the artifacts are published under.
	FolderID string
	// Subpath is the child path created/reused under FolderID. An empty
	// (non-nil) slice publishes directly into FolderID.
	Subpath []string
}

type MediaAssetLister interface {
	List(ctx context.Context, filter asset.Filter) ([]*asset.Asset, error)
}

// BackfillService is the application-layer orchestrator. It is the
// SOLE canonical owner of the "process one clip for text-track
// backfill" decision; the CLI drives the loop.
//
// godlike/06 SSOT: the orchestrator's method bodies live in the
// per-responsibility leaves (backfill_process.go, backfill_run.go,
// etc.). This struct definition + constructor stay here because
// they're the package's composition root entry point — the
// leaf files compose deps that declare here.
type BackfillService struct {
	clips           MediaAssetLister
	repo            detail.TextTrackRepository // Fase 5: used by tryAcquire to save acquired source tracks
	cues            TimedCueWriter             // new field to save cues/segments to DB
	subArtRepo      detail.SubtitleArtifactRepository
	subMaterializer *SubtitleArtifactMaterializer
	materializer    *Materializer
	acquirer        *AcquireService // Fase 5: optional source-text acquisition
	publisher       delivery.Publisher
	driveFolderID   string
	subtitleFolders SubtitleFolderResolver // nil → asset folder + "Ass Sub"
	// cueTranslator, when wired, is the PREFERRED way to give a translated
	// language its timing: each source cue is translated individually so the
	// translated segment carries its source cue's exact window (1:1). nil
	// (or a per-language failure) falls back to CuesWithText, which
	// distributes the whole translated text across the source windows by
	// word count and can split a sentence mid-phrase.
	cueTranslator *CueTranslator
	log           *zap.Logger
	// inflight deduplicates concurrent on-demand subtitle materializations
	// for the same (asset, source, target) tuple (ticket #143). Zero value is
	// ready to use, so literal struct fixtures in tests keep working.
	inflight singleflight.Group
}

// BackfillServiceDeps groups constructor dependencies by real
// capability so NewBackfillService stays under the archcheck
// max_constructor_deps=8 cap (4 sub-bundles).
//
// Field count: 4 (well under max_struct_deps=8).
type BackfillServiceDeps struct {
	Data     BackfillDataDeps
	Pipeline BackfillPipelineDeps
	Delivery BackfillDeliveryDeps
	Log      *zap.Logger
}

// BackfillDataDeps — persistence-layer ports.
type BackfillDataDeps struct {
	Clips      MediaAssetLister
	Repo       detail.TextTrackRepository
	Cues       TimedCueWriter
	SubArtRepo detail.SubtitleArtifactRepository
}

// BackfillPipelineDeps — processing pipeline ports.
type BackfillPipelineDeps struct {
	Materializer *Materializer
	Acquirer     *AcquireService // optional: nil → skip source acquisition
}

// BackfillDeliveryDeps — Drive delivery ports.
type BackfillDeliveryDeps struct {
	Publisher     delivery.Publisher
	DriveFolderID string
	// SubtitleFolders, when wired, is the single owner of the subtitle
	// artifact FOLDER (so .ass and .txt share one per-video destination).
	SubtitleFolders SubtitleFolderResolver
	// CueTranslator, when wired, produces the timing-faithful alignment for
	// a translated language (cue-per-cue translation, 1:1 windows) instead
	// of the word-count distribution fallback. Optional: nil keeps
	// CuesWithText as the only alignment path (godlike/07 degrade).
	CueTranslator *CueTranslator
}

// NewBackfillService constructs the canonical orchestrator.
//
// godlike/07 fail-closed: a nil dep surfaces as a typed error.
// The acquirer is OPTIONAL (nil → skip acquisition; the
// per-clip report surfaces "no source" for clips without a
// READY track). The repo is REQUIRED — tryAcquire uses it
// to save acquired source tracks without reaching through
// the Materializer's private fields.
func NewBackfillService(deps BackfillServiceDeps) (*BackfillService, error) {
	if deps.Data.Clips == nil {
		return nil, fmt.Errorf("texttracks.NewBackfillService: clips lister is nil")
	}
	if deps.Data.Repo == nil {
		return nil, fmt.Errorf("texttracks.NewBackfillService: repo is required (used by tryAcquire to save acquired source tracks)")
	}
	if deps.Data.Cues == nil {
		return nil, fmt.Errorf("texttracks.NewBackfillService: cues writer is required")
	}
	if deps.Data.SubArtRepo == nil {
		return nil, fmt.Errorf("texttracks.NewBackfillService: subArtRepo is required")
	}
	if deps.Pipeline.Materializer == nil {
		return nil, fmt.Errorf("texttracks.NewBackfillService: materializer is nil")
	}
	if deps.Delivery.Publisher == nil {
		return nil, fmt.Errorf("texttracks.NewBackfillService: Drive publisher is required")
	}
	if deps.Log == nil {
		return nil, fmt.Errorf("texttracks.NewBackfillService: log is nil")
	}
	return &BackfillService{
		clips:           deps.Data.Clips,
		repo:            deps.Data.Repo,
		cues:            deps.Data.Cues,
		subArtRepo:      deps.Data.SubArtRepo,
		subMaterializer: NewSubtitleArtifactMaterializer(deps.Data.SubArtRepo, "data/media/subtitles", deps.Delivery.Publisher),
		materializer:    deps.Pipeline.Materializer,
		acquirer:        deps.Pipeline.Acquirer,
		cueTranslator:   deps.Delivery.CueTranslator,
		publisher:       deps.Delivery.Publisher,
		driveFolderID:   deps.Delivery.DriveFolderID,
		subtitleFolders: deps.Delivery.SubtitleFolders,
		log:             deps.Log,
	}, nil
}

// BackfillOptions bundles the operator's CLI flags into a typed
// value. Validate() enforces the invariants.
//
// godlike/06 SSOT: this is the SOLE canonical input shape for the
// backfill pipeline. CLI parsing layers (cmd/admin/...) MUST
// translate operator flags into a BackfillOptions struct; ad-hoc
// arg bags are forbidden.
type BackfillOptions struct {
	Source          string
	SourceLanguage  string
	TargetLanguages []string
	TextKind        detail.TextTrackKind
	OnlyMissing     bool
	Limit           int
	AssetIDs        []string

	// SkipSubtitleMaterialization skips the Step-5 ASS generation inside
	// ProcessAsset when the caller materializes subtitles itself (e.g. the
	// multilingual renderer, which generates ASS from its own per-cue cues).
	// Default false preserves the standalone backfill CLI behaviour.
	SkipSubtitleMaterialization bool
	// ForceCueRetranslation rebuilds translated timed cues from the source cues.
	// It is intended to repair assets created with the legacy static source language.
	ForceCueRetranslation bool
}

// Validate returns an error for any invalid input. Empty
// target_languages is allowed (the materializer falls back to
// its configured set) but the source language is REQUIRED.
func (o BackfillOptions) Validate() error {
	if o.Source == "" {
		return fmt.Errorf("texttracks.BackfillOptions.Validate: source is required")
	}
	if o.SourceLanguage == "" {
		return fmt.Errorf("texttracks.BackfillOptions.Validate: source_language is required")
	}
	if o.TextKind == "" {
		return fmt.Errorf("texttracks.BackfillOptions.Validate: text_kind is required")
	}
	return nil
}

// BackfillAssetResult is the per-clip result. Surfaces both
// success stats and a per-clip error so the CLI can build a
// fail-closed report (errors never silently collapse into
// "succeeded").
//
// godlike/06 SSOT: this is the SOLE canonical wire-format struct
// for the per-clip result. The CLI's textTracksBackfillReport
// mirrors the same fields; ad-hoc per-clip result types are
// forbidden.
type BackfillAssetResult struct {
	AssetID        string   `json:"asset_id"`
	Source         string   `json:"source"`
	SourceLanguage string   `json:"source_language"`
	SourceReady    bool     `json:"source_ready"`
	SourceAcquired bool     `json:"source_acquired"`         // Fase 5: true when acquirer filled the gap
	AcquiredFrom   string   `json:"acquired_from,omitempty"` // "local_file" | "youtube_subtitle" | "whisper" | ""
	Skipped        bool     `json:"skipped"`
	SkipReason     string   `json:"skip_reason,omitempty"`
	CreatedLangs   []string `json:"created_languages,omitempty"`
	SkippedLangs   []string `json:"skipped_languages,omitempty"`
	Retranslated   []string `json:"retranslated_languages,omitempty"`
	FailedLangs    []string `json:"failed_languages,omitempty"`
	// FailedReasons carries the per-language materialization error, so the
	// renderer can report WHY a target track is missing instead of only that
	// the post-write re-read found nothing.
	FailedReasons map[string]string `json:"failed_reasons,omitempty"`
	// IndexRepaired reports that the multilingual search_text repair ran
	// for this asset. It is true even when nothing was translated: an
	// asset whose translations were written before the July-2026 fix is
	// exactly the asset a repair run exists to re-index.
	IndexRepaired bool `json:"index_repaired"` // ReindexRequested reports that a reindex was actually asked for.
	// False on a repair run over an already-correct asset, which is what
	// makes the command safe to repeat.
	ReindexRequested bool `json:"reindex_requested"`
	// SubtitlesDelivered counts the per-language .ass artifacts that
	// reached the subtitle_artifacts registry (and Drive, when a publisher
	// is wired) for this asset.
	SubtitlesDelivered int    `json:"subtitles_delivered"`
	DurationMs         int64  `json:"duration_ms"`
	Err                string `json:"error,omitempty"`
}

// BackfillReport is the aggregate return value. Carries the
// per-clip slice + aggregate counters so the CLI can render a
// human + JSON report.
//
// godlike/06 SSOT: this is the SOLE canonical wire-format struct
// for the aggregate report; the CLI's textTracksBackfillReport
// mirrors the same fields.
type BackfillReport struct {
	Source              string   `json:"source"`
	SourceLanguage      string   `json:"source_language"`
	TargetLanguages     []string `json:"target_languages"`
	TextKind            string   `json:"text_kind"`
	TotalCandidates     int      `json:"total_candidates"`
	Processed           int      `json:"processed"`
	SourceReadyCount    int      `json:"source_ready_count"`
	SourceMissingCount  int      `json:"source_missing_count"`
	SourceAcquiredCount int      `json:"source_acquired_count"` // Fase 5
	SkippedOnlyMissing  int      `json:"skipped_only_missing"`
	CreatedTotal        int      `json:"created_total"`
	SkippedLangTotal    int      `json:"skipped_lang_total"`
	RetranslatedTotal   int      `json:"retranslated_total"`
	FailedLangTotal     int      `json:"failed_lang_total"`
	// IndexRepairedTotal counts assets whose multilingual search_text was
	// recomposed, including assets that needed no translation.
	IndexRepairedTotal int `json:"index_repaired_total"` // ReindexRequestedTotal counts the assets that were actually sent to
	// the media index plane. It is the honest denominator for "did this
	// run change what search can see".
	ReindexRequestedTotal int `json:"reindex_requested_total"`
	// SubtitlesDeliveredTotal counts the per-language subtitle artifacts
	// delivered to the registry (and Drive) across the whole run.
	SubtitlesDeliveredTotal int                   `json:"subtitles_delivered_total"`
	FailedAssetIDs          []string              `json:"failed_asset_ids,omitempty"`
	SkippedAssetIDs         []string              `json:"skipped_asset_ids,omitempty"`
	DurationMs              int64                 `json:"duration_ms"`
	PerAsset                []BackfillAssetResult `json:"per_asset,omitempty"`
}
