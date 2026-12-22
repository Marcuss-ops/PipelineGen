package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	youtubetypes "github.com/Marcuss-ops/PipelineGen/internal/capabilities/youtube/dto"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
)

const (
	extractionCheckpointSchema = "clips.extract.checkpoint.v1"
	checkpointStage            = "youtube_clip_extract"
	checkpointUnit             = "extraction_completed"

	phaseExtractionCompleted = "EXTRACTION_COMPLETED"
	phaseDeliveryPending     = "DELIVERY_PENDING"
)

var (
	ErrCheckpointIdentityMismatch = errors.New("youtube checkpoint: payload identity changed")
	ErrCheckpointInvalid          = errors.New("youtube checkpoint: invalid checkpoint")
)

// ExtractionCheckpoint is the durable boundary between the commit of the
// extracted clips and the delivery barrier. It is written BEFORE the first
// job_deferred and reused verbatim on resume, so a wake-up never re-runs
// h.svc.Extract and never rebuilds results from a partial response.
type ExtractionCheckpoint struct {
	Schema        string                        `json:"schema"`
	JobID         string                        `json:"job_id"`
	Identity      string                        `json:"identity"`
	Phase         string                        `json:"phase"`
	AssetIDs      []string                      `json:"asset_ids"`
	SegmentKeys   []string                      `json:"segment_keys"`
	OutputSHA256  map[string]string             `json:"output_sha256"`
	Receipts      map[string]json.RawMessage    `json:"receipts"`
	FolderID      string                        `json:"folder_id,omitempty"`
	FolderPath    string                        `json:"folder_path,omitempty"`
	OutboxKeys    []string                      `json:"outbox_keys"`
	PolicyVersion string                        `json:"policy_version,omitempty"`
	Response      *youtubetypes.ExtractResponse `json:"response"`
	UpdatedAt     time.Time                     `json:"updated_at"`
}

// ExtractionCheckpointStore is the narrow persistence port used by the
// handler. Nil store means legacy behaviour (no checkpoint); production
// composition wires the SQLite jobs-plane implementation.
type ExtractionCheckpointStore interface {
	Load(ctx context.Context, jobID, identity string) (*ExtractionCheckpoint, error)
	Save(ctx context.Context, checkpoint ExtractionCheckpoint) error
}

func extractionIdentity(payload []byte) string {
	return digest.SHA256Bytes(payload)
}

func (c *ExtractionCheckpoint) usable(identity string) bool {
	return c != nil &&
		c.Schema == extractionCheckpointSchema &&
		c.JobID != "" &&
		c.Identity == identity &&
		c.Response != nil &&
		(c.Phase == phaseExtractionCompleted || c.Phase == phaseDeliveryPending)
}

func (c *ExtractionCheckpoint) validate() error {
	if strings.TrimSpace(c.JobID) == "" || strings.TrimSpace(c.Identity) == "" || strings.TrimSpace(c.Schema) == "" {
		return fmt.Errorf("%w: job_id, identity and schema are required", ErrCheckpointInvalid)
	}
	if c.Schema != extractionCheckpointSchema {
		return fmt.Errorf("%w: unsupported schema %q", ErrCheckpointInvalid, c.Schema)
	}
	if c.Phase != phaseExtractionCompleted && c.Phase != phaseDeliveryPending {
		return fmt.Errorf("%w: unsupported phase %q", ErrCheckpointInvalid, c.Phase)
	}
	if c.Response == nil {
		return fmt.Errorf("%w: response is required", ErrCheckpointInvalid)
	}
	if c.UpdatedAt.IsZero() {
		c.UpdatedAt = time.Now().UTC()
	}
	return nil
}
