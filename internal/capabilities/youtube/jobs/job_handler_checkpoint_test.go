package jobs

import (
	"context"
	"database/sql"
	"encoding/json"
	"sync"
	"testing"
	"time"

	jobtools "github.com/Marcuss-ops/PipelineGen/internal/capabilities/jobs"
	youtubetypes "github.com/Marcuss-ops/PipelineGen/internal/capabilities/youtube/dto"
	job "github.com/Marcuss-ops/PipelineGen/internal/kernel/job"
	sqlitecheckpoint "github.com/Marcuss-ops/PipelineGen/internal/platform/sqlite/checkpoint"
	_ "github.com/mattn/go-sqlite3"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

type memoryCheckpointStore struct {
	mu   sync.Mutex
	data map[string]*ExtractionCheckpoint
}

func (m *memoryCheckpointStore) Load(_ context.Context, jobID, identity string) (*ExtractionCheckpoint, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := m.data[jobID]
	if cp == nil {
		return nil, nil
	}
	if cp.Identity != identity {
		return nil, ErrCheckpointIdentityMismatch
	}
	copyCP := *cp
	return &copyCP, nil
}

func (m *memoryCheckpointStore) Save(_ context.Context, cp ExtractionCheckpoint) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.data == nil {
		m.data = map[string]*ExtractionCheckpoint{}
	}
	copyCP := cp
	m.data[cp.JobID] = &copyCP
	return nil
}

type countingExtractor struct {
	mu      sync.Mutex
	calls   int
	summary *youtubetypes.DeliverySummary
	ids     []string
}

func (c *countingExtractor) Extract(context.Context, *youtubetypes.ExtractRequest) (*youtubetypes.ExtractResponse, error) {
	c.mu.Lock()
	c.calls++
	c.mu.Unlock()
	return &youtubetypes.ExtractResponse{
		OK:    true,
		Stats: &youtubetypes.ExtractStats{Requested: 1, Processed: 1},
		Items: []youtubetypes.ExtractItem{{
			ID: "asset-checkpoint", Status: "processed", ContentSHA256: "abc123",
		}},
	}, nil
}

func (c *countingExtractor) DeferredDriveDelivery() bool { return true }

func (c *countingExtractor) AwaitDelivery(context.Context, []string, bool, time.Duration) (*youtubetypes.DeliverySummary, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.summary, nil
}

func (c *countingExtractor) extractCalls() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.calls
}

func pendingSummary() *youtubetypes.DeliverySummary {
	return &youtubetypes.DeliverySummary{
		Drive:    youtubetypes.DriveDeliveryCounts{Pending: 1, Required: true},
		Index:    youtubetypes.IndexDeliveryCounts{Indexed: 1, Required: true},
		Terminal: false,
	}
}

func terminalSummary() *youtubetypes.DeliverySummary {
	return &youtubetypes.DeliverySummary{
		Drive:    youtubetypes.DriveDeliveryCounts{Uploaded: 1, Required: true},
		Index:    youtubetypes.IndexDeliveryCounts{Indexed: 1, Required: true},
		Terminal: true,
	}
}

func checkpointPayload() []byte {
	payload, _ := json.Marshal(map[string]any{"url": "https://www.youtube.com/watch?v=checkpoint123"})
	return payload
}

func TestCheckpointResumeAvoidsRepeatedExtraction(t *testing.T) {
	t.Setenv("VELOX_CLIPS_DELIVERY_TIMEOUT", "900")
	store := &memoryCheckpointStore{}
	svc := &countingExtractor{summary: pendingSummary()}
	h := NewJobHandler(svc, zap.NewNop(), store)
	j := &job.Job{ID: "job-checkpoint-resume", Payload: checkpointPayload()}

	for i := 0; i < 10; i++ {
		res, err := h.HandleJob(context.Background(), j, &jobtools.JobTools{})
		require.Error(t, err)
		require.Equal(t, "delivery_pending", res["failure_class"])
	}
	require.Equal(t, 1, svc.extractCalls(), "ten deferrals must call Extract only once")

	cp, err := store.Load(context.Background(), j.ID, extractionIdentity(j.Payload))
	require.NoError(t, err)
	require.Equal(t, phaseDeliveryPending, cp.Phase)
	require.Equal(t, []string{"asset-checkpoint"}, cp.AssetIDs)
}

func TestCheckpointResumeReachesTerminalWithoutNewExtract(t *testing.T) {
	t.Setenv("VELOX_CLIPS_DELIVERY_TIMEOUT", "900")
	store := &memoryCheckpointStore{}
	svc := &countingExtractor{summary: pendingSummary()}
	h := NewJobHandler(svc, zap.NewNop(), store)
	j := &job.Job{ID: "job-checkpoint-terminal", Payload: checkpointPayload()}

	_, err := h.HandleJob(context.Background(), j, &jobtools.JobTools{})
	require.Error(t, err)
	svc.mu.Lock()
	svc.summary = terminalSummary()
	svc.mu.Unlock()

	res, err := h.HandleJob(context.Background(), j, &jobtools.JobTools{})
	require.NoError(t, err)
	require.Contains(t, res, "delivery")
	require.Equal(t, 1, svc.extractCalls())
}

func TestCheckpointIdentityChangeFailsClosed(t *testing.T) {
	t.Setenv("VELOX_CLIPS_DELIVERY_TIMEOUT", "900")
	store := &memoryCheckpointStore{}
	svc := &countingExtractor{summary: pendingSummary()}
	h := NewJobHandler(svc, zap.NewNop(), store)
	first := &job.Job{ID: "job-checkpoint-identity", Payload: checkpointPayload()}
	_, err := h.HandleJob(context.Background(), first, &jobtools.JobTools{})
	require.Error(t, err)

	changed, _ := json.Marshal(map[string]any{"url": "https://www.youtube.com/watch?v=changed9999"})
	second := &job.Job{ID: first.ID, Payload: changed}
	_, err = h.HandleJob(context.Background(), second, &jobtools.JobTools{})
	require.ErrorIs(t, err, ErrCheckpointIdentityMismatch)
	require.Equal(t, 1, svc.extractCalls(), "changed payload must not silently re-extract under old identity")
}

func TestSQLiteExtractionCheckpointStoreRoundTrip(t *testing.T) {
	db, err := sql.Open("sqlite3", ":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	_, err = db.Exec(`CREATE TABLE job_checkpoints (
        job_id TEXT NOT NULL, stage TEXT NOT NULL, unit_id TEXT NOT NULL,
        input_fingerprint TEXT NOT NULL, status TEXT NOT NULL,
        artifact_sha256 TEXT NOT NULL DEFAULT '', artifact_uri TEXT NOT NULL DEFAULT '',
        processor_version TEXT NOT NULL, render_budget_digest TEXT NOT NULL DEFAULT '',
        render_budget_json TEXT NOT NULL DEFAULT '', completed_at TEXT NOT NULL,
        PRIMARY KEY(job_id, stage, unit_id))`)
	require.NoError(t, err)

	shared, err := sqlitecheckpoint.New(db)
	require.NoError(t, err)
	store, err := NewExtractionCheckpointStore(shared)
	require.NoError(t, err)
	cp := ExtractionCheckpoint{
		Schema: extractionCheckpointSchema, JobID: "job-sqlite",
		Identity: "identity-1", Phase: phaseExtractionCompleted,
		AssetIDs: []string{"a", "b"}, OutputSHA256: map[string]string{"a": "sha"},
		Response:  &youtubetypes.ExtractResponse{OK: true},
		UpdatedAt: time.Now().UTC(),
	}
	require.NoError(t, store.Save(context.Background(), cp))
	got, err := store.Load(context.Background(), "job-sqlite", "identity-1")
	require.NoError(t, err)
	require.Equal(t, []string{"a", "b"}, got.AssetIDs)
	require.Equal(t, "sha", got.OutputSHA256["a"])

	_, err = store.Load(context.Background(), "job-sqlite", "identity-2")
	require.ErrorIs(t, err, ErrCheckpointIdentityMismatch)
}
