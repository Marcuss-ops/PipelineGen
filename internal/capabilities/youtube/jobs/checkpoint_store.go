package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	capcheckpoint "github.com/Marcuss-ops/PipelineGen/internal/capabilities/checkpoint"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
)

// ExtractionCheckpointStoreAdapter persists the extraction boundary through
// the single capability checkpoint port. The SQL lives in
// internal/platform/sqlite/checkpoint: capability code never imports
// database/sql and never owns per-stage SQL statements.
//
// The canonical JSON lives in artifact_uri, its SHA-256 in artifact_sha256
// and the payload identity in input_fingerprint (table job_checkpoints,
// migration 216). No new table or migration is required.
type ExtractionCheckpointStoreAdapter struct {
	store capcheckpoint.Store
}

// NewExtractionCheckpointStore wraps the shared checkpoint store. Fail-closed:
// a nil store is a construction error, never a silent legacy fallback.
func NewExtractionCheckpointStore(store capcheckpoint.Store) (*ExtractionCheckpointStoreAdapter, error) {
	if store == nil {
		return nil, errors.New("youtube checkpoint store: store is required")
	}
	return &ExtractionCheckpointStoreAdapter{store: store}, nil
}

var _ ExtractionCheckpointStore = (*ExtractionCheckpointStoreAdapter)(nil)

func (s *ExtractionCheckpointStoreAdapter) Load(ctx context.Context, jobID, identity string) (*ExtractionCheckpoint, error) {
	if jobID == "" || identity == "" {
		return nil, fmt.Errorf("youtube checkpoint store: job ID and identity are required")
	}
	record, err := s.store.Get(ctx, jobID, checkpointStage, checkpointUnit)
	if err != nil {
		return nil, fmt.Errorf("load youtube checkpoint %s: %w", jobID, err)
	}
	if record == nil {
		return nil, nil
	}
	if digest.SHA256Bytes([]byte(record.ArtifactURI)) != record.ArtifactSHA256 {
		return nil, fmt.Errorf("%w: %s", ErrCheckpointInvalid, jobID)
	}
	if record.InputFingerprint != identity {
		return nil, fmt.Errorf("%w: job %s", ErrCheckpointIdentityMismatch, jobID)
	}
	var checkpoint ExtractionCheckpoint
	if err := json.Unmarshal([]byte(record.ArtifactURI), &checkpoint); err != nil {
		return nil, fmt.Errorf("%w: decode %s: %v", ErrCheckpointInvalid, jobID, err)
	}
	if !checkpoint.usable(identity) {
		return nil, fmt.Errorf("%w: unusable checkpoint for %s phase=%q", ErrCheckpointInvalid, jobID, checkpoint.Phase)
	}
	return &checkpoint, nil
}

func (s *ExtractionCheckpointStoreAdapter) Save(ctx context.Context, checkpoint ExtractionCheckpoint) error {
	if err := checkpoint.validate(); err != nil {
		return err
	}
	if checkpoint.UpdatedAt.IsZero() {
		checkpoint.UpdatedAt = time.Now().UTC()
	}
	raw, err := json.Marshal(checkpoint)
	if err != nil {
		return fmt.Errorf("encode youtube checkpoint %s: %w", checkpoint.JobID, err)
	}
	record := capcheckpoint.Checkpoint{
		JobID:            checkpoint.JobID,
		Stage:            checkpointStage,
		UnitID:           checkpointUnit,
		InputFingerprint: checkpoint.Identity,
		Status:           checkpoint.Phase,
		ArtifactSHA256:   digest.SHA256Bytes(raw),
		ArtifactURI:      string(raw),
		ProcessorVersion: checkpoint.Schema,
		CompletedAt:      checkpoint.UpdatedAt.UTC(),
	}
	if err := s.store.Complete(ctx, record); err != nil {
		return fmt.Errorf("save youtube checkpoint %s: %w", checkpoint.JobID, err)
	}
	return nil
}
