// Package stockpipeline — step_extract_clips_pipeline.go
//
// Pipelined stock publication (ticket 05, December 2026).
//
// The serial path cut every source, then published every source. On a
// two-source run that left the whole Drive publication tail (measured
// 1m30s-2m05s on 120-135 clips) after the last cut. The pipeline below
// consumes cut events as they complete:
//
//	cut source A done  → scan A (hash) → upload A ─┐
//	cut source B ....... (still cutting)            │ overlap
//	cut source B done  → scan B (wait A scan) → upload B
//	upload A done      → commit A → upload B done → commit B
//
// Scans and commits stay on the consumer goroutine in plan order, because
// segment numbering and the timestamp/metadata accumulators are
// order-sensitive (two sources that finish inverted must not swap clip
// ordinals). Uploads run in their own goroutines with a small window, and
// only `commitPendingGroup` ever writes the canonical media row.
package extract

import (
	"context"
	"sync"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/assets/providers/stock/stockpipeline/core"
	"github.com/Marcuss-ops/PipelineGen/pkg/concurrent"
	"go.uber.org/zap"
)

// stockPublishWindow bounds how many source groups may have an upload in
// flight beyond the group currently awaiting commit. Three groups (window +
// the commit head) already covers the cut/publish overlap without turning a
// 9-source run into 9 x MaxConcurrentUploads concurrent Drive calls.
const stockPublishWindow = 2

// publishOutcome is one source group's completed publication phase. uploaded
// is nil for a group with no fresh upload tasks (resumed rows or no artifact
// preparation service); scan carries pending commits and resumed results.
type publishOutcome struct {
	groupIndex int
	scan       publishScan
	uploaded   []clipUploadResult
	err        error
}

// publishPipeline consumes cut events, publishes each ready group while the
// remaining sources keep cutting, and commits strictly in plan order. It
// returns the same tuple as publishSourceGroups so Run can share the
// duration-contract and finalize path.
//
// Error contract: the caller reconciles durable state. This function cancels
// its upload workers and waits for them before returning, so no goroutine can
// touch the runner after the step returns.
func publishPipeline(ctx context.Context, runner core.StepRunner, events <-chan sourceCutEvent,
	preparedGroups []stockSourceGroup, batchID, rootFolderName, resolvedFolderID, timestampGroupName string,
	in *core.RunInput) ([]string, []core.ChunkState, map[string]int, map[string]float64, map[string]*timestampGroupBuffer, error) {

	workCtx, cancel := context.WithCancel(ctx)
	var uploads sync.WaitGroup
	defer func() {
		cancel()
		uploads.Wait()
	}()

	var cutPaths []string
	var publishedChunks []core.ChunkState
	groupBuckets := make(map[string]*timestampGroupBuffer)
	segmentCounts := make(map[string]int)
	contractCounts := make(map[string]int)
	contractDurations := make(map[string]float64)

	pendingEvents := make(map[int]sourceCutEvent)
	outcomes := make(map[int]publishOutcome)
	order := make([]int, 0, len(preparedGroups))
	uploadSlots := make(chan struct{}, stockPublishWindow+1)
	done := make(chan publishOutcome, len(preparedGroups)+1)

	nextScan := 0
	nextCommit := 0
	totalProcessed := 0
	streamClosed := false

	// startUpload scans one finished group and launches its Drive pool. The
	// scan runs HERE, on the consumer goroutine, in plan order: segment
	// filenames are derived from counters shared across groups.
	startUpload := func(event sourceCutEvent) {
		group := event.result.group
		result := event.result.result
		durableSourceID := DurableSourceIDForGroup(group.sourceID, group.plans)

		if in != nil && in.ClipsPerSource > 0 {
			for i, plan := range group.plans {
				if i < len(result.Items) && result.Items[i].Status != core.CutItemStatusFailed {
					contractCounts[plan.SourceID]++
					contractDurations[plan.SourceID] += result.Items[i].DurationSec
				}
			}
		}

		scan, scanErr := scanGroupItems(workCtx, runner, durableSourceID, group.index, group.plans, result,
			segmentCounts, rootFolderName, resolvedFolderID, timestampGroupName, in, batchID)
		if scanErr != nil {
			done <- publishOutcome{groupIndex: group.index, err: scanErr}
			return
		}

		cutPaths = append(cutPaths, scan.cutPaths...)
		order = append(order, group.index)

		if runner.Log() != nil {
			runner.Log().Info("orchestrator: stock.extract_clips: source complete",
				zap.String("source_id", group.sourceID),
				zap.Int("planned", len(group.plans)),
				zap.Int("produced", len(scan.cutPaths)),
				zap.Int("source_index", group.index))
		}

		if len(scan.uploadTasks) == 0 {
			done <- publishOutcome{groupIndex: group.index, scan: scan}
			return
		}

		select {
		case uploadSlots <- struct{}{}:
		case <-workCtx.Done():
			done <- publishOutcome{groupIndex: group.index, err: workCtx.Err()}
			return
		}

		if runner.Log() != nil {
			runner.Log().Info("orchestrator: stock.extract_clips: publish start",
				zap.String("source_id", group.sourceID),
				zap.Int("upload_tasks", len(scan.uploadTasks)),
				zap.Int("source_index", group.index))
		}

		uploads.Add(1)
		groupIndex, groupScan := group.index, scan
		concurrent.SafeGo("stock-publish-source", func() {
			defer uploads.Done()
			uploaded, uploadErr := runUploadPool(workCtx, runner, groupScan.uploadTasks, batchID)
			done <- publishOutcome{groupIndex: groupIndex, scan: groupScan, uploaded: uploaded, err: uploadErr}
			<-uploadSlots
		})
	}

	// advanceScans consumes buffered events in plan order, so a fast source
	// that finishes after a slow earlier source cannot jump its scan ahead.
	advanceScans := func() {
		for {
			event, ok := pendingEvents[nextScan]
			if !ok {
				return
			}
			delete(pendingEvents, nextScan)
			nextScan++
			if !event.result.processed {
				continue
			}
			totalProcessed++
			startUpload(event)
		}
	}

	commitReady := func() error {
		for nextCommit < len(order) {
			groupIndex := order[nextCommit]
			outcome, ok := outcomes[groupIndex]
			if !ok {
				return nil
			}
			publishedChunks = append(publishedChunks,
				mergePublishedChunks(outcome.uploaded, outcome.scan.resumedResults, groupBuckets)...)
			if commitErr := commitPendingGroup(workCtx, runner, outcome.scan.pending); commitErr != nil {
				return commitErr
			}
			delete(outcomes, groupIndex)
			nextCommit++
		}
		return nil
	}

	for {
		if streamClosed && nextCommit == totalProcessed {
			break
		}

		select {
		case event, ok := <-events:
			if !ok {
				streamClosed = true
				continue
			}
			if event.err != nil {
				return nil, nil, nil, nil, nil, event.err
			}
			if _, exists := pendingEvents[event.groupIndex]; !exists {
				pendingEvents[event.groupIndex] = event
			}
			advanceScans()
		case outcome := <-done:
			if outcome.err != nil {
				return nil, nil, nil, nil, nil, outcome.err
			}
			outcomes[outcome.groupIndex] = outcome
		}

		if err := commitReady(); err != nil {
			return nil, nil, nil, nil, nil, err
		}
	}

	return cutPaths, publishedChunks, contractCounts, contractDurations, groupBuckets, nil
}
