// Package usecase — extraction_fanout.go: bounded-concurrency goroutine
// dispatch across ProcessYouTubeSegmentUseCase.Execute.
//
// PR-GODOBJ-1 (July 2026): the legacy inline per-seg loop was REMOVED
// (godlike/07 no-fake-availability: ProcessSeg is REQUIRED at
// composition time and the fallback path is physically gone). The
// canonical 9-step per-segment pipeline (process_segment.go) is the
// ONLY processor invoked from this fan-out.
//
// Honest-limitation (godlike/07): this file exceeds the AGENTS.md
// Check 44 target (40 LoC) because the per-goroutine panic-recovery +
// bounded-semaphore pattern is inherently verbose. The boilerplate
// is faithful to the EXISTING extractFanOut pattern (PR-C YouTube
// Cutover Commit C) and matches monitor.safeCheckChannel's panic-
// isolation precedent (per-goroutine `recover()` so a panic inside
// ProcessYouTubeSegmentUseCase.Execute does NOT crash the broker).
package usecase

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"

	"go.uber.org/zap"

	youtubetypes "github.com/Marcuss-ops/PipelineGen/internal/capabilities/youtube/dto"
	kernobs "github.com/Marcuss-ops/PipelineGen/internal/kernel/observability"
	mediabudget "github.com/Marcuss-ops/PipelineGen/internal/platform/media"
)

// extractFanOut fans out ProcessYouTubeSegmentUseCase.Execute across the
// inbound segments with bounded concurrency (maxConcurrentVideos). The
// canonical 9-step per-segment pipeline is invoked per goroutine; per-
// goroutine panic recovery keeps a single-segment panic from killing
// the broker; results are collected into the canonical ExtractResponse.
func (s *ExtractionService) extractFanOut(
	ctx context.Context,
	req *youtubetypes.ExtractRequest,
	segments []youtubetypes.Segment,
	videoID, outDir, driveFolderID, driveFolderPath, subtitleFolderID string,
	batch *materializeBatch,
) (*youtubetypes.ExtractResponse, error) {
	// Sections-only staging (Sept 2026): the requested segment windows are merged
	// into contiguous blocks and each block is fetched with ONE sectioned yt-dlp
	// call, so the run downloads the published seconds instead of the whole source
	// (see extraction_staging.go for the contract and the block-merge trade-off).
	// Every segment then cuts locally from the block that contains it, at its own
	// offset inside that file. Receipts are scoped to THIS call stack (concurrency
	// contract — the shared ExtractionService must not hold per-request staging
	// state): the deferred release fires when this Extract() call completes, never
	// for a sibling request. A block that failed to stage simply leaves its
	// segments keep a typed failure; they must not fan out N new yt-dlp calls
	// after one shared block request has already failed. Per-segment download
	// remains available only when shared staging was not applicable/wired.
	keepAudio := resolveKeepAudio(req)
	// A fully cached re-run has every clip binary already on disk/Drive, so
	// staging the source sections would download a file the fan-out is about
	// to skip. Check the same authoritative cache the per-segment pipeline
	// uses before paying the network cost.
	// Refuse a window that asks for seconds past the real end of the source
	// BEFORE any download: a section truncated at EOF used to burn a download
	// plus a local cut and then fail in step5a with ffprobe_validation_failed
	// (2026-12-23, 18 jobs). Unknown source duration disables the check.
	sourceDuration := s.sourceDurationForWindowCheck(ctx, req, videoID)
	beyondSource := segmentWindowsBeyondSource(segments, sourceDuration)
	missingIndexes := make([]int, 0, len(segments))
	cachedSegments := make([]bool, len(segments))
	cacheHits := 0
	for i, seg := range segments {
		cmd := buildSegmentCommand(req, seg, i, videoID, outDir, driveFolderID, driveFolderPath, subtitleFolderID, keepAudio, batch)
		cmd.ParentDriveFolderID = authorizedParentFolderID(req, driveFolderID)
		if s.processSeg.SegmentCacheHit(ctx, cmd) {
			cachedSegments[i] = true
			cacheHits++
			continue
		}
		if _, refused := beyondSource[i]; refused {
			continue
		}
		missingIndexes = append(missingIndexes, i)
	}
	if len(beyondSource) > 0 && s.log != nil {
		s.log.Warn("youtube segment windows refused past the source EOF before any download",
			zap.String("video_id", videoID),
			zap.Int("refused_segments", len(beyondSource)),
			zap.Float64("source_duration_seconds", sourceDuration))
	}
	blocks := sectionBlocksForSegmentIndexes(segments, missingIndexes)
	if s.log != nil {
		s.log.Info("youtube section staging plan",
			zap.String("video_id", videoID),
			zap.Int("segments", len(segments)),
			zap.Int("cache_hits", cacheHits),
			zap.Int("segments_to_stage", len(missingIndexes)),
			zap.Int("blocks", len(blocks)),
			zap.Float64("merge_gap_tolerance_seconds", sectionBlockGapTolerance()))
	}
	segmentReady := make([]chan stagedBlockOutcome, len(segments))
	covered := make([]bool, len(segments))
	for i := range segmentReady {
		segmentReady[i] = make(chan stagedBlockOutcome, 1)
	}
	for _, block := range blocks {
		for _, index := range block.SegmentIndexes {
			if index >= 0 && index < len(covered) {
				covered[index] = true
			}
		}
	}
	for i := range segmentReady {
		if cachedSegments[i] || !covered[i] {
			close(segmentReady[i])
		}
	}
	blockReady := func(block sectionBlock, outcome stagedBlockOutcome) {
		if section := outcome.Section; section != nil {
			offset := block.StartSec
			if section.WholeSource {
				offset = 0
			}
			outcome.Source = segmentSource{
				Path:         section.Path,
				OffsetSec:    offset,
				Facts:        section.Facts,
				StreamCopied: section.StreamCopied,
			}
		}
		for _, index := range block.SegmentIndexes {
			if index < 0 || index >= len(segmentReady) || cachedSegments[index] {
				continue
			}
			segmentReady[index] <- outcome
			close(segmentReady[index])
		}
	}
	stagingDone := make(chan []stagedSection, 1)
	if len(missingIndexes) > 0 {
		go func() {
			var staged []stagedSection
			_, _ = kernobs.MeasureIndependentStageReport(ctx, kernobs.StageYouTubeSectionStaging, func(stageCtx context.Context) error {
				staged = s.stageSectionBlocksStreaming(stageCtx, req, videoID, blocks, blockReady)
				return nil
			})
			stagingDone <- staged
		}()
	} else {
		s.log.Info("youtube section staging skipped: every segment is already cached",
			zap.String("video_id", videoID), zap.Int("segments", len(segments)))
		stagingDone <- nil
	}
	if cacheHits > 0 && len(missingIndexes) > 0 {
		s.log.Info("youtube section staging excludes cached segments",
			zap.String("video_id", videoID),
			zap.Int("cache_hits", cacheHits),
			zap.Int("segments_to_stage", len(missingIndexes)))
	}
	resp := buildInitialResponse(req, segments, videoID, driveFolderID, driveFolderPath)
	var (
		sem     chan struct{}
		results []youtubetypes.ProcessSegmentResult
		wg      sync.WaitGroup
	)
	_, _ = kernobs.MeasureIndependentStageReport(ctx, kernobs.StageYouTubeFanout, func(fanoutCtx context.Context) error {
		sem = make(chan struct{}, s.fanOutConcurrency(req))
		results = make([]youtubetypes.ProcessSegmentResult, len(segments))
		// Progress counter for the segments this fan-out actually finishes
		// (panic-recovered ones included): the job used to sit at 5% while
		// clips were being published one by one.
		var completedSegments atomic.Int64
		for i, seg := range segments {
			i, seg := i, seg
			wg.Add(1)
			go func() {
				defer func() {
					counted := completedSegments.Add(1)
					youtubetypes.ReportProgress(fanoutCtx, youtubetypes.ProgressStageCut, int(counted), len(segments))
				}()
				defer wg.Done()
				defer func() {
					if r := recover(); r != nil {
						panicErr := fmt.Errorf("segment %d panic: %v", i, r)
						results[i] = failedFanOutResult(youtubetypes.ProcessSegmentResult{}, seg, i, driveFolderID, driveFolderPath, panicErr)
						s.log.Error("panic in segment goroutine (extractFanOut recovered)",
							zap.Int("segment_index", i),
							zap.String("video_id", videoID),
							zap.Error(panicErr),
							zap.Any("recover", r))
					}
				}()
				if refused, ok := beyondSource[i]; ok {
					results[i] = failedFanOutResult(youtubetypes.ProcessSegmentResult{}, seg, i, driveFolderID, driveFolderPath, refused)
					return
				}
				outcome := <-segmentReady[i]
				if outcome.Err != nil && (outcome.Attempted || errors.Is(outcome.Err, context.Canceled) || errors.Is(outcome.Err, context.DeadlineExceeded)) {
					// A typed staging verdict (e.g. the block was truncated by the
					// source EOF) keeps its own code so the operator sees the real
					// cause instead of a generic shared-stage failure.
					var typed *ExtractionError
					if errors.As(outcome.Err, &typed) {
						results[i] = failedFanOutResult(youtubetypes.ProcessSegmentResult{}, seg, i, driveFolderID, driveFolderPath, typed)
						return
					}
					err := NewExtractionError(
						FailureCodeSectionStagingFailed,
						sectionStagingRetryable(outcome.Err),
						"shared section stage failed; per-segment download suppressed to avoid multiplying source requests",
						outcome.Err,
					)
					results[i] = failedFanOutResult(youtubetypes.ProcessSegmentResult{}, seg, i, driveFolderID, driveFolderPath, err)
					return
				}
				sem <- struct{}{}
				defer func() { <-sem }()
				cmd := buildSegmentCommand(req, seg, i, videoID, outDir, driveFolderID, driveFolderPath, subtitleFolderID, keepAudio, batch)
				cmd.ParentDriveFolderID = authorizedParentFolderID(req, driveFolderID)
				// Both fields come from the SAME staged block, so the seek the pipeline
				// performs (segment start - block start) always refers to the file it
				// was cut from. Facts were probed once per block, never per segment.
				cmd.PreDownloadedPath = outcome.Source.Path
				cmd.PreDownloadedOffsetSec = outcome.Source.OffsetSec
				cmd.PreDownloadedStreamCopied = outcome.Source.StreamCopied
				cmd.SourceFacts = outcome.Source.Facts
				res, execErr := s.processSeg.Execute(fanoutCtx, cmd)
				if execErr != nil {
					res = failedFanOutResult(res, seg, i, driveFolderID, driveFolderPath, execErr)
				}
				results[i] = res
			}()
		}
		wg.Wait()
		return nil
	})
	stagedSections := <-stagingDone
	if len(stagedSections) > 0 {
		if stager := s.processSeg.FullSourceStager(); stager != nil {
			s.releaseStagedSections(ctx, stager, stagedSections)
		}
	}
	// Every segment has reached terminal status: only clips that actually
	// committed reached the collector, so the flush can never schedule work
	// for an unpersisted asset. The collector detaches from a canceled
	// extraction context internally.
	batch.Flush(ctx)
	for _, res := range results {
		resp.Items = append(resp.Items, res.Item)
	}
	stats := aggregateFanOutStats(resp.Items)
	resp.Stats = &stats
	resp.OK = classifyExtractionRun(resp.Stats)
	if !resp.OK && resp.Error == "" {
		resp.Error = "one or more segments failed"
	}
	return resp, nil
}

func authorizedParentFolderID(req *youtubetypes.ExtractRequest, leafFolderID string) string {
	if req == nil || req.Destination == nil {
		return ""
	}
	parent := strings.TrimSpace(req.Destination.FolderID)
	if parent == "" || parent == strings.TrimSpace(leafFolderID) {
		return ""
	}
	return parent
}

// fanOutConcurrency is the effective width of one extraction fan-out. The
// service limit is the operator's host budget; a request that carries its own
// smaller concurrency narrows the fan-out further but can never widen it. A
// request value of 0 means "use the service default" (the historical wire
// behaviour), not "unbounded".
func (s *ExtractionService) fanOutConcurrency(req *youtubetypes.ExtractRequest) int {
	limit := s.maxConcurrentVideos
	if limit < 1 {
		limit = 1
	}
	if req != nil && req.Concurrency > 0 && req.Concurrency < limit {
		limit = req.Concurrency
	}
	// PA §2: the payload asks for a width, it does not grant host threads.
	// The shared encode budget caps the fan-out even when the payload asks for
	// more. Video jobs still have independent queues (lanes.go).
	if budget := mediabudget.Shared(); mediabudget.EncodingMode() != "legacy" {
		if limit > budget.Capacity() {
			limit = budget.Capacity()
			mediabudget.ObserveBudgetClamp()
		}
	}
	return limit
}

// buildSegmentCommand constructs the ProcessSegmentCommand envelope from
// the inbound ExtractRequest + one segment + the resolved destination,
// the pre-resolved subtitle folder id, and the keepAudio flag. The
// struct literal mirrors the prior god-service inline assignment exactly
// (PR-GODOBJ-1 must NOT change wire behaviour; only split).
//
// godlike/06 SSOT: SubtitleFolderID is a build-time input resolved ONCE
// by the orchestrator before fan-out (extraction_destination.go
// resolveSubtitleDestination) — the builder is the SOLE writer of the
// field, so there is no second assignment to keep in sync.
func buildSegmentCommand(
	req *youtubetypes.ExtractRequest,
	seg youtubetypes.Segment,
	index int,
	videoID, outDir, driveFolderID, driveFolderPath, subtitleFolderID string,
	keepAudio bool,
	batch youtubetypes.MaterializeBatchSink,
) youtubetypes.ProcessSegmentCommand {
	return youtubetypes.ProcessSegmentCommand{
		VideoID:                        videoID,
		Segment:                        seg,
		Index:                          index,
		PolicyVersion:                  ProcessSegmentPolicyVersion,
		OutDir:                         outDir,
		DriveFolderID:                  driveFolderID,
		DriveFolderPath:                driveFolderPath,
		VideoURL:                       req.URL,
		ForceKeyframes:                 req.ForceKeyframes,
		KeepAudio:                      &keepAudio,
		Strategy:                       req.Strategy,
		Destination:                    req.Destination,
		SubtitleFolderID:               subtitleFolderID,
		RequireAllLanguagesBeforeVideo: req.RequireAllLanguagesBeforeVideo,
		RequireTranscriptReady:         req.RequireTranscriptReady,
		SkipRegister:                   req.Probe || (req.Register != nil && !*req.Register),
		MaterializeBatch:               batch,
		Copyright:                      req.Copyright,
	}
}

// failedFanOutResult normalizes a segment that failed OUTSIDE the typed
// step pipeline (goroutine panic, or an error surfaced by
// ProcessYouTubeSegmentUseCase.Execute) into the canonical failed-item
// shape. When the error carries the typed extraction envelope, its
// FailureCode/Retryable verdict rides on the item too, so the job-side
// classifier does not have to scan Error text (dto.ExtractItem).
func failedFanOutResult(
	res youtubetypes.ProcessSegmentResult,
	seg youtubetypes.Segment,
	index int,
	driveFolderID, driveFolderPath string,
	err error,
) youtubetypes.ProcessSegmentResult {
	res.Status = "failed"
	res.Item.Status = "failed"
	if res.Item.Name == "" {
		res.Item.Name = cleanSegmentName(seg.Name, index)
	}
	if res.Item.Start == "" {
		res.Item.Start = strings.TrimSpace(seg.Start)
	}
	if res.Item.End == "" {
		res.Item.End = strings.TrimSpace(seg.End)
	}
	res.Item.DriveFolderID = driveFolderID
	res.Item.DriveFolderPath = driveFolderPath
	if res.Item.Error == "" && err != nil {
		res.Item.Error = err.Error()
	}
	if res.Item.Retryable == nil {
		var typed *ExtractionError
		if errors.As(err, &typed) && typed != nil {
			res.Item.FailureCode = string(typed.Code)
			retryable := typed.IsRetryable()
			res.Item.Retryable = &retryable
		}
	}
	if res.Error == nil {
		res.Error = err
	}
	return res
}
