// Package stockpipeline owns the stock broker handler and result projection.
package stockpipeline

import (
	"context"
	"encoding/json"
	"fmt"
	jobscheduling "github.com/Marcuss-ops/PipelineGen/internal/capabilities/jobs/scheduling"
	"time"

	"go.uber.org/zap"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/finalization"
	appjobs "github.com/Marcuss-ops/PipelineGen/internal/capabilities/jobs"
	job "github.com/Marcuss-ops/PipelineGen/internal/kernel/job"
)

// StockJobResult is the canonical typed result returned by HandleJob.
type StockJobResult struct {
	Manifest                *job.ArtifactManifest `json:"__artifact_manifest"`
	FinalStatus             string                `json:"final_status"`
	TotalClips              int                   `json:"total_clips"`
	TotalChunks             int                   `json:"total_chunks"`
	Chunks                  []ChunkResult         `json:"chunks"`
	MetadataLink            string                `json:"metadata_link"`
	MetadataFileID          string                `json:"metadata_file_id"`
	Stages                  []StageSnapshot       `json:"stages"`
	StagedSources           []string              `json:"staged_sources,omitempty"`
	FailedSources           map[string]string     `json:"failed_sources,omitempty"`
	ClipsProduced           int                   `json:"clips_produced"`
	FinalizationStatus      string                `json:"__finalization_status,omitempty"`
	FinalizationCompletedAt time.Time             `json:"__finalization_completed_at,omitempty"`
	Counts                  RunCounts             `json:"counts"`
}

func (r StockJobResult) ToResultMap() map[string]any {
	result := map[string]any{
		job.ManifestKey:    r.Manifest,
		"final_status":     r.FinalStatus,
		"total_clips":      r.TotalClips,
		"total_chunks":     r.TotalChunks,
		"chunks":           r.Chunks,
		"metadata_link":    r.MetadataLink,
		"metadata_file_id": r.MetadataFileID,
		"stages":           r.Stages,
		"clips_produced":   r.ClipsProduced,
	}
	if len(r.StagedSources) > 0 {
		result["staged_sources"] = r.StagedSources
	}
	if len(r.FailedSources) > 0 {
		result["failed_sources"] = r.FailedSources
	}
	if r.Counts != (RunCounts{}) {
		result["counts"] = r.Counts
	}
	if r.FinalizationStatus != "" {
		result["__finalization_status"] = r.FinalizationStatus
	}
	if !r.FinalizationCompletedAt.IsZero() {
		result["__finalization_completed_at"] = r.FinalizationCompletedAt
	}
	return result
}

// RegisterHandler binds the stock handler to the canonical jobs service.
func (s *Service) RegisterHandler(jobsSvc *appjobs.Service) error {
	if jobsSvc == nil {
		return fmt.Errorf("stockpipeline.Service.RegisterHandler: jobsSvc is nil (composition root must wire jobs.Service before calling Register): %w", appjobs.ErrMissingDeps)
	}
	if err := jobsSvc.RegisterHandler(jobscheduling.TypeMediaStock, appjobs.HandlerFunc(s.HandleJob)); err != nil {
		return fmt.Errorf("stockpipeline.Service.RegisterHandler: bind %q to dispatcher: %w", jobscheduling.TypeMediaStock, err)
	}
	s.log.Info("registered media.stock job handler", zap.String("type", jobscheduling.TypeMediaStock))
	return nil
}

// HandleJob executes one stock job through the resilient orchestrator.
//
//nolint:audit-pin:gdl-07-14 stock-cutover-commit4-expanded
func (s *Service) HandleJob(ctx context.Context, queuedJob *appjobs.Job, tools *appjobs.JobTools) (map[string]any, error) {
	var payload StockRunPayload
	if len(queuedJob.Payload) > 0 {
		if err := json.Unmarshal(queuedJob.Payload, &payload); err != nil {
			return nil, fmt.Errorf("failed to unmarshal stock payload: %w", err)
		}
	}

	s.log.Info("stock job payload received",
		zap.String("job_id", queuedJob.ID),
		zap.Int("search_queries", len(payload.SearchQueries)),
		zap.Int("direct_urls", len(payload.DirectURLs)),
		zap.Int("known_source_durations", len(payload.SourceDurations)),
		zap.Int("known_source_titles", len(payload.SourceTitles)),
		zap.Int("drive_urls", len(payload.DriveURLs)),
		zap.Int("clips", len(payload.Clips)),
		zap.Int("total_minutes", payload.TotalMinutes),
		zap.Int("chunk_duration", payload.ChunkDuration),
		zap.Int("seconds_per_segment", payload.SecondsPerSegment),
		zap.String("subfolder", payload.Subfolder),
		zap.String("folder_name", payload.FolderName),
		zap.String("drive_folder_id", payload.DriveFolderID),
		zap.String("folder_id", payload.FolderID),
	)

	input := &RunInput{
		SearchQueries:                  payload.SearchQueries,
		SearchQueryLimits:              payload.SearchQueryLimits,
		DirectURLs:                     payload.DirectURLs,
		SourceDurations:                copySourceDurations(payload.SourceDurations),
		SourceTitles:                   copySourceTitles(payload.SourceTitles),
		DriveURLs:                      payload.DriveURLs,
		Clips:                          append([]ClipSpec(nil), payload.Clips...),
		TotalMinutes:                   payload.TotalMinutes,
		TargetTotalDurationSeconds:     payload.TargetTotalDurationSeconds,
		TargetDurationPerSourceSeconds: payload.TargetDurationPerSourceSeconds,
		ClipsPerSource:                 payload.ClipsPerSource,
		ClipDurationSeconds:            payload.ClipDurationSeconds,
		DownloadMode:                   payload.DownloadMode,
		ChunkDuration:                  payload.ChunkDuration,
		ClipDuration:                   payload.ClipDuration,
		SecondsPerSegment:              payload.SecondsPerSegment,
		NoAudio:                        payload.NoAudio,
		NoEffects:                      payload.NoEffects,
		NoTransitions:                  payload.NoTransitions,
		MaxVideos:                      payload.MaxVideos,
		Subfolder:                      payload.Subfolder,
		FolderName:                     payload.FolderName,
		DriveFolderID:                  payload.DriveFolderID,
		FolderID:                       payload.FolderID,
		SkipUnavailableSources:         payload.SkipUnavailableSources,
		FinalizationLease:              extractLease(queuedJob),
	}
	// Runtime-level opt-out: the production wiring suppresses the Drive
	// publication of metadata.json so an operator's clips folder holds only
	// the produced videos. Zero value keeps the legacy publish behaviour.
	if s.runtime != nil {
		input.SkipMetadataUpload = s.runtime.SkipMetadataUpload
	}
	if payload.Metadata != nil {
		input.Metadata = &ChunkMetadataInput{
			Title:            payload.Metadata.Title,
			Description:      payload.Metadata.Description,
			BlockDescription: payload.Metadata.BlockDescription,
			Tags:             payload.Metadata.Tags,
			Category:         payload.Metadata.Category,
			Author:           payload.Metadata.Author,
			Extra:            payload.Metadata.Extra,
		}
	}

	if tools.Progress != nil {
		input.Progress = tools.Progress
		tools.Progress(5, "Starting stock orchestrator")
	}

	summary, err := s.runOrchestratorResilient(ctx, input, queuedJob.ID)
	if err != nil {
		return nil, err
	}
	if tools.Progress != nil {
		tools.Progress(80, "Stock orchestrator complete")
		tools.Progress(100, "Stock pipeline finalised")
	}

	projected, err := projectManifestToPipelineResult(summary.Manifest)
	if err != nil {
		return nil, fmt.Errorf("stockpipeline.Service.HandleJob: %w", err)
	}
	return (StockJobResult{
		Manifest:       summary.Manifest,
		FinalStatus:    string(summary.FinalStatus),
		TotalClips:     projected.TotalClips,
		TotalChunks:    projected.TotalChunks,
		Chunks:         projected.Chunks,
		MetadataLink:   projected.MetadataLink,
		MetadataFileID: projected.MetadataFileID,
		Stages:         summary.Stages,
		StagedSources:  summary.StagedSources,
		FailedSources:  summary.SourceErrors,
		ClipsProduced:  summary.Counts.CreatedClipCount,
		Counts:         summary.Counts,
	}).ToResultMap(), nil
}

// extractLease maps the claimed broker job to the finalizer lease contract.
func extractLease(queuedJob *appjobs.Job) finalization.Lease {
	if queuedJob == nil {
		return finalization.Lease{}
	}
	now := time.Now().UTC()
	// Stock extraction/rendering can legitimately outlive the broker's
	// initial five-minute lease (large multi-source batches). The worker
	// renews the broker lease while the handler runs, so extend only a
	// near-term claimed expiry; preserve far-future and expired values so
	// the lease contract and its fail-closed tests remain meaningful.
	expiresAt := now.Add(5 * time.Minute)
	if queuedJob.LeaseExpiry != nil && !queuedJob.LeaseExpiry.IsZero() {
		expiresAt = *queuedJob.LeaseExpiry
		if expiresAt.After(now) && expiresAt.Before(now.Add(10*time.Minute)) {
			expiresAt = now.Add(1 * time.Hour)
		}
	}
	return finalization.Lease{
		LeaseID:   queuedJob.LeaseID,
		JobID:     queuedJob.ID,
		WorkerID:  queuedJob.WorkerID,
		Attempt:   queuedJob.RetryCount + 1,
		ExpiresAt: expiresAt,
	}
}
