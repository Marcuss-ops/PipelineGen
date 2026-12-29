package extract

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/assets"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/assets/providers/stock/stockpipeline/core"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/finalization"
)

// pipelineCutter records per-source cut start/finish times and writes a real
// file for every job so the scan's SHA256 pass can run.
type pipelineCutter struct {
	mu       sync.Mutex
	delays   map[string]time.Duration
	started  map[string]time.Time
	finished map[string]time.Time
}

func (c *pipelineCutter) Cut(ctx context.Context, req core.CutRequest) (core.CutBatchResult, error) {
	key := sourceKey(req.SourcePath)
	c.mu.Lock()
	if c.started == nil {
		c.started = make(map[string]time.Time)
	}
	c.started[key] = time.Now()
	delay := c.delays[key]
	c.mu.Unlock()

	select {
	case <-time.After(delay):
	case <-ctx.Done():
		return core.CutBatchResult{SourcePath: req.SourcePath}, ctx.Err()
	}

	items := make([]core.CutItemResult, len(req.Jobs))
	for i, job := range req.Jobs {
		if err := os.WriteFile(job.OutputPath, []byte(req.SourcePath), 0o644); err != nil {
			return core.CutBatchResult{}, fmt.Errorf("write pipeline cut: %w", err)
		}
		items[i] = core.CutItemResult{
			JobID:       job.OutputPath,
			OutputPath:  job.OutputPath,
			Status:      core.CutItemStatusSucceeded,
			SizeBytes:   int64(len(req.SourcePath)),
			DurationSec: job.EndSec - job.StartSec,
		}
	}

	c.mu.Lock()
	if c.finished == nil {
		c.finished = make(map[string]time.Time)
	}
	c.finished[key] = time.Now()
	c.mu.Unlock()
	return core.CutBatchResult{SourcePath: req.SourcePath, Items: items}, nil
}

func (c *pipelineCutter) finish(source string) time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.finished[source]
}

func sourceKey(path string) string {
	return strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
}

// pipelinePrep records publication start/finish times, applies a per-artifact
// delay, and can fail selected artifacts.
type pipelinePrep struct {
	mu        sync.Mutex
	delays    map[string]time.Duration
	fail      map[string]bool
	started   map[string]time.Time
	finished  map[string]time.Time
	firstCall time.Time
	calls     []string
	// aFinished makes the failed-group test deterministic: logical-b may fail
	// only after logical-a has actually been committed, instead of relying on
	// 5ms vs 60ms sleeps under a loaded gate.
	aFinished         chan struct{}
	aOnce             sync.Once
	waitForAOnFailure bool
}

func (p *pipelinePrep) Prepare(ctx context.Context, artifact finalization.VerifiedArtifact) (finalization.PublishedArtifact, error) {
	now := time.Now()
	p.mu.Lock()
	if p.started == nil {
		p.started = make(map[string]time.Time)
	}
	if p.firstCall.IsZero() {
		p.firstCall = now
	}
	p.started[artifact.ArtifactID] = now
	delay := p.delays[artifact.ArtifactID]
	shouldFail := p.fail[artifact.ArtifactID]
	p.mu.Unlock()

	if delay > 0 {
		select {
		case <-time.After(delay):
		case <-ctx.Done():
			return finalization.PublishedArtifact{}, ctx.Err()
		}
	}

	p.mu.Lock()
	if p.finished == nil {
		p.finished = make(map[string]time.Time)
	}
	p.finished[artifact.ArtifactID] = time.Now()
	p.calls = append(p.calls, artifact.ArtifactID)
	p.mu.Unlock()

	if artifact.ArtifactID == "logical-a" && p.aFinished != nil {
		p.aOnce.Do(func() { close(p.aFinished) })
	}
	if shouldFail {
		if p.waitForAOnFailure && p.aFinished != nil {
			select {
			case <-p.aFinished:
			case <-ctx.Done():
				return finalization.PublishedArtifact{}, ctx.Err()
			case <-time.After(2 * time.Second):
				return finalization.PublishedArtifact{}, errors.New("logical-a was never committed before the failing group")
			}
		}
		return finalization.PublishedArtifact{}, errors.New("simulated upload failure for " + artifact.ArtifactID)
	}
	return finalization.PublishedArtifact{
		ArtifactID: artifact.ArtifactID,
		Filename:   artifact.Filename,
		MIMEType:   artifact.MIMEType,
		SizeBytes:  artifact.SizeBytes,
		SHA256:     artifact.SHA256,
		Location: finalization.AssetLocation{
			Provider:     "drive",
			FileID:       artifact.ArtifactID + "-file",
			WebViewLink:  "https://drive.google.com/file/d/" + artifact.ArtifactID + "/view",
			DownloadLink: "https://drive.google.com/uc?id=" + artifact.ArtifactID,
		},
	}, nil
}

func pipelineFixture(t *testing.T) ([]core.ClipPlan, []*assets.StagedAsset) {
	t.Helper()
	tmpDir := t.TempDir()
	sources := []string{"source-a", "source-b", "source-c"}
	plans := make([]core.ClipPlan, 0, len(sources))
	staged := make([]*assets.StagedAsset, 0, len(sources))
	for _, source := range sources {
		path := filepath.Join(tmpDir, source+".mp4")
		if err := os.WriteFile(path, []byte("source"), 0o644); err != nil {
			t.Fatalf("seed %s: %v", source, err)
		}
		plans = append(plans, core.ClipPlan{
			SourceID:        source,
			OutputLogicalID: "logical-" + strings.TrimPrefix(source, "source-"),
			StartSec:        0,
			EndSec:          5,
			PolicyVersion:   "test-policy-v1",
		})
		staged = append(staged, &assets.StagedAsset{SourceID: source, LocalPath: path, DurationSec: 30})
	}
	return plans, staged
}

func newPipelineRunner(plans []core.ClipPlan, staged []*assets.StagedAsset,
	cutter core.VideoCutter, prep finalization.ArtifactPreparationService,
	writer core.TransactionalAssetWriter) *extractClipsFakeRunner {
	return &extractClipsFakeRunner{
		fakeStepRunner: &fakeStepRunner{
			runInput: &core.RunInput{ClipDuration: 5, TotalMinutes: 1},
			cfg: core.OrchestratorConfig{
				PolicyVersion:        "test-policy-v1",
				MaxConcurrentJobs:    2,
				MaxConcurrentUploads: 4,
			},
			state: &core.RunState{Plan: plans, StagedAssets: staged},
		},
		cutter:       cutter,
		writer:       writer,
		artifactPrep: prep,
	}
}

// TestStockExtractClips_PipelineStartsUploadBeforeSlowCutFinishes pins the
// overlap the ticket asks for: the first source's Upload starts while the
// second source is still being cut.
func TestStockExtractClips_PipelineStartsUploadBeforeSlowCutFinishes(t *testing.T) {
	t.Setenv("VELOX_STOCK_PIPELINE_PUBLISH", "1")

	plans, staged := pipelineFixture(t)
	cutter := &pipelineCutter{delays: map[string]time.Duration{
		"source-a": 20 * time.Millisecond,
		"source-b": 250 * time.Millisecond,
		"source-c": 250 * time.Millisecond,
	}}
	prep := &pipelinePrep{delays: map[string]time.Duration{"logical-a": 10 * time.Millisecond}}
	writer := &boundaryRecordingWriter{}
	runner := newPipelineRunner(plans, staged, cutter, prep, writer)

	if err := (StockExtractClipsStep{}).Run(context.Background(), runner); err != nil {
		t.Fatalf("Run: %v", err)
	}

	if prep.firstCall.IsZero() {
		t.Fatal("no publication started")
	}
	slowCutEnd := cutter.finish("source-b")
	if slowCutEnd.IsZero() {
		t.Fatal("source-b was never cut")
	}
	if !prep.firstCall.Before(slowCutEnd) {
		t.Fatalf("first upload start %v is not before slow cut end %v (no overlap)", prep.firstCall, slowCutEnd)
	}
	if firstCutEnd := cutter.finish("source-a"); !firstCutEnd.IsZero() {
		if lag := prep.firstCall.Sub(firstCutEnd); lag < 0 || lag > 5*time.Second {
			t.Fatalf("first upload started %v after the first cut finished, want within 5s", lag)
		}
	}
	if writer.calls != len(plans) {
		t.Fatalf("writer calls = %d, want %d", writer.calls, len(plans))
	}
}

// TestStockExtractClips_PipelineCommitsInPlanOrder pins the determinism rule:
// when a later source finishes uploading first, the canonical commits still
// follow plan order.
func TestStockExtractClips_PipelineCommitsInPlanOrder(t *testing.T) {
	t.Setenv("VELOX_STOCK_PIPELINE_PUBLISH", "1")

	plans, staged := pipelineFixture(t)
	cutter := &pipelineCutter{delays: map[string]time.Duration{
		"source-a": 5 * time.Millisecond,
		"source-b": 20 * time.Millisecond,
		"source-c": 20 * time.Millisecond,
	}}
	prep := &pipelinePrep{delays: map[string]time.Duration{
		"logical-a": 120 * time.Millisecond,
		"logical-b": 5 * time.Millisecond,
		"logical-c": 5 * time.Millisecond,
	}}
	writer := &boundaryRecordingWriter{}
	runner := newPipelineRunner(plans, staged, cutter, prep, writer)

	if err := (StockExtractClipsStep{}).Run(context.Background(), runner); err != nil {
		t.Fatalf("Run: %v", err)
	}

	got := make([]string, 0, len(writer.clips))
	for _, clip := range writer.clips {
		got = append(got, clip.ID)
	}
	want := []string{"logical-a", "logical-b", "logical-c"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("commit order = %v, want %v", got, want)
	}
}

// TestStockExtractClips_PipelineDoesNotCommitFailedGroup pins the all-or-nothing
// group contract: an upload failure aborts the run, keeps the failed group out
// of the media SSOT, and leaves the earlier committed group intact.
func TestStockExtractClips_PipelineDoesNotCommitFailedGroup(t *testing.T) {
	t.Setenv("VELOX_STOCK_PIPELINE_PUBLISH", "1")

	plans, staged := pipelineFixture(t)
	cutter := &pipelineCutter{delays: map[string]time.Duration{
		"source-a": 5 * time.Millisecond,
		"source-b": 5 * time.Millisecond,
		"source-c": 5 * time.Millisecond,
	}}
	prep := &pipelinePrep{
		delays: map[string]time.Duration{
			"logical-a": 5 * time.Millisecond,
			"logical-b": 60 * time.Millisecond,
		},
		fail:              map[string]bool{"logical-b": true},
		aFinished:         make(chan struct{}),
		waitForAOnFailure: true,
	}
	writer := &boundaryRecordingWriter{}
	runner := newPipelineRunner(plans, staged, cutter, prep, writer)

	err := (StockExtractClipsStep{}).Run(context.Background(), runner)
	if err == nil || !strings.Contains(err.Error(), "simulated upload failure") {
		t.Fatalf("Run error = %v, want simulated upload failure", err)
	}

	got := make([]string, 0, len(writer.clips))
	for _, clip := range writer.clips {
		got = append(got, clip.ID)
	}
	if strings.Join(got, ",") != "logical-a" {
		t.Fatalf("committed = %v, want [logical-a] only", got)
	}
	if len(runner.State().CutPaths) != 0 {
		t.Fatalf("CutPaths = %v after failed pipeline, want empty state", runner.State().CutPaths)
	}
}

// TestStockExtractClips_PipelineNamesMatchSerial runs the same fixture through
// the serial and pipelined paths and compares the produced cut paths and
// canonical commit order.
func TestStockExtractClips_PipelineNamesMatchSerial(t *testing.T) {
	run := func(t *testing.T, pipeline string) ([]string, []string) {
		t.Helper()
		t.Setenv("VELOX_STOCK_PIPELINE_PUBLISH", pipeline)
		plans, staged := pipelineFixture(t)
		cutter := &pipelineCutter{delays: map[string]time.Duration{
			"source-a": 5 * time.Millisecond,
			"source-b": 5 * time.Millisecond,
			"source-c": 5 * time.Millisecond,
		}}
		writer := &boundaryRecordingWriter{}
		runner := newPipelineRunner(plans, staged, cutter, nil, writer)
		if err := (StockExtractClipsStep{}).Run(context.Background(), runner); err != nil {
			t.Fatalf("Run pipeline=%s: %v", pipeline, err)
		}
		ids := make([]string, 0, len(writer.clips))
		for _, clip := range writer.clips {
			ids = append(ids, clip.ID)
		}
		return append([]string(nil), runner.State().CutPaths...), ids
	}

	serialPaths, serialIDs := run(t, "0")
	pipelinePaths, pipelineIDs := run(t, "1")

	if strings.Join(serialPaths, ",") != strings.Join(pipelinePaths, ",") {
		t.Fatalf("cut paths differ:\nserial=%v\npipeline=%v", serialPaths, pipelinePaths)
	}
	if strings.Join(serialIDs, ",") != strings.Join(pipelineIDs, ",") {
		t.Fatalf("commit order differs:\nserial=%v\npipeline=%v", serialIDs, pipelineIDs)
	}
}

func TestDriveUploadWorkerCount(t *testing.T) {
	cases := []struct {
		name  string
		cfg   core.OrchestratorConfig
		tasks int
		want  int
	}{
		{name: "default", cfg: core.OrchestratorConfig{}, tasks: 10, want: core.DefaultMaxConcurrentUploads},
		{name: "operator value", cfg: core.OrchestratorConfig{MaxConcurrentUploads: 3}, tasks: 10, want: 3},
		{name: "ceiling", cfg: core.OrchestratorConfig{MaxConcurrentUploads: 12}, tasks: 10, want: 8},
		{name: "task bound", cfg: core.OrchestratorConfig{MaxConcurrentUploads: 8}, tasks: 2, want: 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := driveUploadWorkerCount(tc.cfg, tc.tasks); got != tc.want {
				t.Fatalf("driveUploadWorkerCount(%+v, %d) = %d, want %d", tc.cfg, tc.tasks, got, tc.want)
			}
		})
	}
}
