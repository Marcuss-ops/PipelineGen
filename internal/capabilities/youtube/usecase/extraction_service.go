// Package usecase — extraction_service.go: THIN orchestration surface
// for the YouTube clip extraction pipeline.
//
// PR-GODOBJ-1 (July 2026): the legacy inline per-seg loop was REMOVED
// per godlike/07 fail-closed (no fake-availability: ProcessSeg is REQUIRED
// at composition time and the silent fallback path is physically gone).
// The canonical 9-step per-segment pipeline (process_segment.go) is the
// ONLY processor invoked; Extract's per-segment logic + concurrency live
// in extraction_fanout.go, normalization helpers live in extraction_request.go,
// destination resolvers in extraction_destination.go, and stats + classifier
// in extraction_result.go. The original 511-LoC god service is now a thin
// orchestrator.
//
// Split topology per godlike/06 one-owner-per-fact:
//   - extraction_request.go      — pure validation/normalization helpers
//   - extraction_destination.go  — pure outDir + Drive dest resolvers
//   - extraction_fanout.go       — bounded-concurrency goroutine dispatch
//   - extraction_result.go       — pure aggregator + success classifier
//
// ExtractionCallbacks (the inbound port for the orchestrator) lives in
// service.go alongside the package composition root per godlike/06 SSOT.
package usecase

import (
	"context"
	"fmt"
	"strings"

	"go.uber.org/zap"

	youtubetypes "github.com/Marcuss-ops/PipelineGen/internal/capabilities/youtube/dto"
	youtubeports "github.com/Marcuss-ops/PipelineGen/internal/capabilities/youtube/ports"
	assetdomain "github.com/Marcuss-ops/PipelineGen/internal/kernel/asset"
	"github.com/Marcuss-ops/PipelineGen/pkg/urlutil"
)

// ExtractionDeps is the canonical deps bundle for the extraction
// pipeline. ProcessSeg is REQUIRED (panic fail-closed at ctor; godlike/07).
// The legacy CompositionState wiring fields (VideoPipeline/Clips/Cache/
// Monitors) were REMOVED in Sept 2026 (LegacyCompositionDeps deleted): the
// canonical extraction path reads ONLY ProcessSeg + the destination
// resolver + segments service; nothing else is needed.
type ExtractionDeps struct {
	Cfg                 youtubetypes.RuntimeConfig
	Log                 *zap.Logger
	AssetDestResolver   assetdomain.Resolver
	FolderMemory        youtubeports.FolderMemoryPort
	SegmentsSvc         *SegmentsService              // auto-constructed if nil (lazy-init)
	ProcessSeg          *ProcessYouTubeSegmentUseCase // REQUIRED (godlike/07 fail-closed)
	MaxConcurrentVideos int
}

// ExtractionService orchestrates the canonical per-segment pipeline.
// Per-segment dispatch + concurrency live in extraction_fanout.go.
// This struct is intentionally slim — only the fields the canonical
// path ACTUALLY reads are stored (the legacy VideoPipeline/Clips/
// Cache/Monitors scaffolding was REMOVED with LegacyCompositionDeps in
// Sept 2026).
type ExtractionService struct {
	cfg                 youtubetypes.RuntimeConfig
	log                 *zap.Logger
	segmentsSvc         *SegmentsService
	processSeg          *ProcessYouTubeSegmentUseCase
	maxConcurrentVideos int
	callbacks           ExtractionCallbacks
	// assetDestResolver materialises the requested Drive subfolder via
	// the canonical asset.Resolver → drive.Admin.GetOrCreateFolder
	// surface. nil means the subfolder get-or-create falls back to the
	// callbacks seam (test/dev compositions without Drive wiring).
	assetDestResolver assetdomain.Resolver
	// resolver maps ExtractRequest.Selection onto the canonical
	// []dto.Segment shape (explicit | important). A nil resolver
	// means only the explicit mode is supported (selection.mode=
	// "important" fails closed at resolve time, godlike/07).
	resolver *SegmentSelectionResolver
	// NOTE: the staged-section receipts are deliberately NOT stored on this
	// shared service (see extraction_staging.go concurrency contract) —
	// stageSectionBlocks returns them and each Extract() call keeps them on its
	// own stack, releasing them after fanout.
}

// NewExtractionService constructs the canonical extraction orchestrator.
// ProcessSeg MUST be non-nil (godlike/07 fail-closed: a composition
// that fails to wire the canonical per-segment pipeline MUST panic at
// boot rather than silently run the legacy inline loop — the legacy
// loop was physically removed in PR-GODOBJ-1 so a nil ProcessSeg can
// no longer produce any meaningful output).
func NewExtractionService(deps ExtractionDeps, cb ExtractionCallbacks) *ExtractionService {
	if deps.ProcessSeg == nil {
		panic("usecase.NewExtractionService: ProcessSeg is required (composition must wire ProcessYouTubeSegmentUseCase; nil wires panic per godlike/07 fail-closed; legacy inline loop removed in PR-GODOBJ-1)")
	}
	maxV := deps.MaxConcurrentVideos
	if maxV <= 0 {
		maxV = 5
	}
	return &ExtractionService{
		cfg:                 deps.Cfg,
		log:                 deps.Log,
		segmentsSvc:         ensureSegmentsService(deps.SegmentsSvc),
		processSeg:          deps.ProcessSeg,
		maxConcurrentVideos: maxV,
		callbacks:           cb,
		assetDestResolver:   deps.AssetDestResolver,
	}
}

// SetSegmentSelectionResolver wires the canonical segment-selection
// strategy owner (explicit | important). Optional: a nil resolver means
// only the explicit mode is supported — selection.mode="important"
// fails closed with a typed error instead of silently processing zero
// segments (godlike/07 no-fake-availability).
func (s *ExtractionService) SetSegmentSelectionResolver(r *SegmentSelectionResolver) {
	if s == nil {
		return
	}
	s.resolver = r
}

// Extract is the canonical entry point for the YouTube extraction
// pipeline. Preflights (ctx / nil / URL / segment presence) are
// inlined; per-segment dispatch + concurrency + result aggregation
// live in extraction_fanout.go (via extractFanOut).
//
// Behaviour:
//   - ProcessSeg is non-nil (ctor panic guarantees this; godlike/07).
//   - empty Segments → returns an ExtractResponse with OK=false and
//     Error set to "youtube extraction: at least one segment is required".
//   - URL parse failure returns ErrInvalidURL.
//   - successful preflight → delegates to extractFanOut.
func (s *ExtractionService) Extract(ctx context.Context, req *youtubetypes.ExtractRequest) (*youtubetypes.ExtractResponse, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if s == nil {
		return nil, fmt.Errorf("youtube extraction: service not initialized")
	}
	if req == nil || req.URL == "" {
		return nil, fmt.Errorf("youtube extraction: URL is required")
	}
	// The configured Drive root is the permanent subtitle policy. Copy the
	// request so callers cannot mutate their input or route subtitles into
	// the clip-media tree.
	request := req
	// Probe / register=false is a hard local-only contract: it may not target
	// a production Drive folder. Refuse the payload instead of silently
	// uploading benchmark artifacts into the operator tree (ticket 24).
	if request.Probe || (request.Register != nil && !*request.Register) {
		if destinationHasDriveIntent(request.Destination) || request.SubtitleDestination != nil {
			return nil, fmt.Errorf("youtube extraction: probe/register=false cannot target a Drive destination (ticket 24); use a local temp dir")
		}
		effective := *request
		effective.LocalOnly = true
		effective.Destination = nil
		effective.SubtitleDestination = nil
		request = &effective
	}
	// The configured Drive root is the permanent subtitle policy for real
	// extractions. A probe carries no Drive obligation, so it is skipped.
	if root := strings.TrimSpace(s.cfg.YouTubeSubtitlesFolderID); root != "" && !request.LocalOnly {
		effective := *request
		effective.SubtitleDestination = &youtubetypes.SubtitleDestinationRequest{FolderID: root, PerClipSubfolders: true}
		request = &effective
	}
	videoID, err := urlutil.ExtractVideoID(request.URL)
	if err != nil {
		return nil, fmt.Errorf("youtube extraction: invalid url: %w", err)
	}
	// Resolve the canonical segment list from the request's selection
	// mode BEFORE the empty-segments gate. explicit (default) returns
	// req.Segments verbatim; important runs transcript + LLM analyzer
	// and flows the discovered segments through the SAME canonical
	// extraction pipeline (no second ingest system).
	// Resolve the canonical segment list without mutating the caller's
	// request (godlike/06 input immutability). The resolved selection
	// flows through the same downstream pipeline as a local value.
	segments := request.Segments
	if s.resolver != nil {
		resolved, resolveErr := s.resolver.Resolve(ctx, request)
		if resolveErr != nil {
			return &youtubetypes.ExtractResponse{
				OK: false, SourceURL: request.URL, VideoID: videoID,
				Error: fmt.Sprintf("youtube extraction: segment selection: %v", resolveErr),
			}, nil
		}
		segments = resolved
	}
	if len(segments) == 0 {
		return &youtubetypes.ExtractResponse{
			OK: false, SourceURL: request.URL, VideoID: videoID,
			Error: "youtube extraction: at least one segment is required",
		}, nil
	}
	dest := resolveDestination(request)

	// Drive-delivery intent MUST be honoured or refused — never silently
	// dropped.
	//
	// Observed live (2026-09-16): a request carrying `destination.group` +
	// `create_subfolder:true` but no `folder_id` resolved to
	// dest.FolderID == "". The subfolder block below is gated on
	// dest.FolderID != "", so no folder was materialised, Step 8 skipped the
	// upload (its own gate is `cmd.DriveFolderID != ""`), and the job still
	// returned ok / processed with an item carrying no drive_file_id. The
	// caller asked for Drive delivery and received a silent local-only
	// extraction — a false success whose asset_locations row (when one was
	// written at all) could not resolve to any Drive object.
	//
	// The sibling checks in this function already fail closed on an
	// unresolvable subfolder (`destination subfolder requested but drive
	// resolver not wired`); this guard closes the same hole one level up, and
	// it is what makes a Drive destination a CONTRACT instead of a hint.
	//
	// A request with no destination intent at all (nil, or a zero-value
	// Destination) remains a legitimate local-only extraction.
	if err := validateDriveDestination(dest, request); err != nil {
		return nil, err
	}

	// Resolve the requested subfolder BEFORE fan-out. The HTTP handler
	// normalises destination.subfolder_name + create_subfolder into a
	// folder_path STRING only (no Drive I/O at the transport layer); the
	// worker is the layer that must materialise the folder. When the
	// caller explicitly requested a child folder inside an explicit root,
	// create (or reuse) it now and upload into the CHILD — never the root.
	// godlike/07 fail-closed: a subfolder resolution failure aborts the
	// extraction instead of silently uploading into the wrong folder.
	if request.Destination != nil && request.Destination.CreateSubfolder &&
		dest.FolderID != "" && strings.TrimSpace(request.Destination.SubfolderName) != "" {
		subName := strings.TrimSpace(request.Destination.SubfolderName)
		if s.assetDestResolver != nil {
			// Canonical path: asset.Resolver → drive.Admin.GetOrCreateFolder.
			resolved, rerr := s.assetDestResolver.Resolve(ctx, &assetdomain.ResolveRequest{
				Source:          "youtube",
				FolderID:        dest.FolderID,
				FolderPath:      dest.FolderPath,
				SubfolderName:   subName,
				CreateSubfolder: true,
			})
			if rerr != nil {
				return nil, fmt.Errorf("youtube extraction: create destination subfolder: %w", rerr)
			}
			if resolved == nil || resolved.FolderID == "" {
				return nil, fmt.Errorf("youtube extraction: destination subfolder resolution returned an empty folder id")
			}
			dest.FolderID = resolved.FolderID
			if resolved.FolderPath != "" {
				dest.FolderPath = resolved.FolderPath
			}
		} else if s.callbacks != nil {
			subID, derr := s.callbacks.DriveGetOrCreateFolder(ctx, subName, dest.FolderID)
			if derr != nil {
				return nil, fmt.Errorf("youtube extraction: create destination subfolder: %w", derr)
			}
			if subID == "" {
				return nil, fmt.Errorf("youtube extraction: destination subfolder resolution returned an empty folder id")
			}
			// Upload into the materialised child folder. dest.FolderPath is kept
			// from the transport-normalised value (the handler already composed
			// group/subfolder when a group was supplied), so the metadata record
			// stays consistent with where the clips actually landed.
			dest.FolderID = subID
		} else {
			return nil, fmt.Errorf("youtube extraction: destination subfolder requested but drive resolver not wired")
		}
	}

	outDir := resolveOutDir(s.cfg.DataDir, videoID, canonicalGroup(request))

	// Resolve the subtitle destination ONCE before fan-out (Sept 2026
	// N→1 contract): with per-clip subfolders the per-video child folder
	// is get-or-created here, so 9 segments no longer issue 9 Drive
	// GetOrCreateFolder calls for the same folder. Fail-closed: a
	// resolution error aborts the extraction instead of uploading
	// subtitles into the wrong folder.
	subtitleFolderID, sErr := s.resolveSubtitleDestination(ctx, request, videoID)
	if sErr != nil {
		return nil, sErr
	}

	// One collector per request (never on the shared service): a multi-clip
	// source schedules batched materialize jobs after the fan-out instead of
	// one job per clip. Single-segment runs keep the historical immediate
	// path, so their job shape is unchanged.
	var batch *materializeBatch
	if s.processSeg.media.MaterializeFanOut != nil && len(segments) > 1 {
		batch = newMaterializeBatch(s.processSeg.media.MaterializeFanOut, videoID)
	}

	return s.extractFanOut(ctx, request, segments, videoID, outDir, dest.FolderID, dest.FolderPath, subtitleFolderID, batch)
}
