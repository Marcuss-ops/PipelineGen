package scriptgeneration

// runner_phase_overlay_render_metrics_test.go pins the PROMETHEUS projection of
// the overlay render lane.
//
// The observability gap this closes: the run report (performance_operations)
// already knows the overlay_render stage wall time, but nothing exported the
// render lane to Prometheus — so there was no dashboard, no alerting and no
// way to compare the Chronon GPU render/encode split across runs. These tests
// assert the boundary records what it measured, that the failure path is
// distinguishable from success, and that the duplicated first-item artifact is
// never counted twice.
//
// Every assertion is a DELTA: the collectors are process-global (promauto), so
// a test that pinned absolute values would break the moment another test in the
// package exercised the same boundary.

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	capmodel "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays/model"

	"github.com/Marcuss-ops/PipelineGen/internal/platform/observability"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

// chrononVulkanBackend is the backend literal the CERTIFIED artifacts actually
// carry. It was read from a live Mike Tyson render artifact, not guessed: the
// wire value is the rendering contract's own vocabulary, so it is pinned here
// and a rename in the render lane must surface as a failure in this file.
const chrononVulkanBackend = "vulkan"

// gpuTelemetryRenderEnqueuer returns a render reference whose artifacts carry
// the owner-measured Chronon telemetry, with the per-item lineage populated.
type gpuTelemetryRenderEnqueuer struct {
	items     []OverlayItemRenderReference
	onEnqueue func()
}

func (e *gpuTelemetryRenderEnqueuer) EnqueueChrononPlanItems(ctx context.Context, plan capmodel.OverlayPlan) (RenderReference, error) {
	if e.onEnqueue != nil {
		e.onEnqueue()
	}
	return e.EnqueueChrononPlan(ctx, plan)
}

func (e *gpuTelemetryRenderEnqueuer) EnqueueChrononPlan(_ context.Context, plan capmodel.OverlayPlan) (RenderReference, error) {
	ref := RenderReference{JobID: plan.PlanID, Status: "COMPLETED", Items: e.items}
	// The real wire duplicates the FIRST item's artifact onto Artifact for the
	// legacy document consumers — the shape that would double-count.
	if len(e.items) > 0 {
		ref.Artifact = e.items[0].Artifact
	}
	return ref, nil
}

// failingRenderEnqueuer stands in for a render that fails remotely.
type failingRenderEnqueuer struct{ err error }

func (e *failingRenderEnqueuer) EnqueueChrononPlanItems(context.Context, capmodel.OverlayPlan) (RenderReference, error) {
	return RenderReference{}, e.err
}

func (e *failingRenderEnqueuer) EnqueueChrononPlan(context.Context, capmodel.OverlayPlan) (RenderReference, error) {
	return RenderReference{}, e.err
}

// metricValue reads a single-series counter/gauge.
func metricValue(t *testing.T, collector prometheus.Collector) float64 {
	t.Helper()
	return testutil.ToFloat64(collector)
}

// histogramSampleTotal sums the observation count of every series of a
// histogram collector. testutil.ToFloat64 cannot read a histogram (it emits
// sample_count and sample_sum as separate metrics), so the test gathers the
// collector through a private registry instead.
func histogramSampleTotal(t *testing.T, collector prometheus.Collector) uint64 {
	t.Helper()
	registry := prometheus.NewRegistry()
	require.NoError(t, registry.Register(collector))
	families, err := registry.Gather()
	require.NoError(t, err)
	var total uint64
	for _, family := range families {
		for _, metric := range family.GetMetric() {
			total += metric.GetHistogram().GetSampleCount()
		}
	}
	return total
}

func TestOverlayRenderPhaseRecordsBoundaryAndGpuMetrics(t *testing.T) {
	itemArtifact := func(id string, renderMS, encodeMS int64, frames int) OverlayItemRenderReference {
		return OverlayItemRenderReference{
			ItemID: id, JobID: "render-" + id, Status: "COMPLETED",
			Artifact: &RenderArtifact{
				ID: "artifact-" + id, Kind: "overlay", Backend: chrononVulkanBackend,
				RenderMS: renderMS, EncodeMS: encodeMS, FrameCount: frames,
			},
		}
	}
	enqueuer := &gpuTelemetryRenderEnqueuer{items: []OverlayItemRenderReference{
		itemArtifact("overlay-scene-0-tom-hanks", 1200, 240, 120),
		itemArtifact("overlay-scene-0-los-angeles", 800, 160, 96),
	}}
	runner := &Runner{overlayRenderEnqueuer: enqueuer, log: zap.NewNop()}

	req := defaultTestRequest()
	req.Render.Enabled = true
	result := &GenerateResult{
		OverlayPlan: &capmodel.OverlayPlan{
			SchemaVersion: capmodel.SchemaVersionPlan, PlanID: "plan-metrics", VideoID: "video-metrics",
			Items: []capmodel.OverlayItem{{ID: "a"}, {ID: "b"}},
		},
	}

	successBefore := metricValue(t, observability.OverlayRenderTotal.WithLabelValues(renderOutcomeSuccess))
	failureBefore := metricValue(t, observability.OverlayRenderTotal.WithLabelValues(renderOutcomeFailure))
	boundarySamplesBefore := histogramSampleTotal(t, observability.OverlayRenderDurationSeconds)
	itemsSamplesBefore := histogramSampleTotal(t, observability.OverlayRenderItems)
	renderSamplesBefore := histogramSampleTotal(t, observability.ChrononRenderSeconds)
	encodeSamplesBefore := histogramSampleTotal(t, observability.ChrononEncodeSeconds)
	framesBefore := metricValue(t, observability.ChrononFramesRenderedTotal.WithLabelValues(chrononVulkanBackend))

	require.True(t, runner.runOverlayRenderPhase(context.Background(), "run-metrics", req, ExecutionContext{}, 0, audioCompileState{}, result))
	require.NotNil(t, result.OverlayRender)

	require.Equal(t, successBefore+1, metricValue(t, observability.OverlayRenderTotal.WithLabelValues(renderOutcomeSuccess)))
	require.Equal(t, failureBefore, metricValue(t, observability.OverlayRenderTotal.WithLabelValues(renderOutcomeFailure)),
		"a successful render must never touch the failure series")
	require.Equal(t, boundarySamplesBefore+1, histogramSampleTotal(t, observability.OverlayRenderDurationSeconds),
		"the blocking boundary must record exactly one wall-time observation")
	require.Equal(t, itemsSamplesBefore+1, histogramSampleTotal(t, observability.OverlayRenderItems),
		"the semantic plan size must be recorded once per render")
	require.Equal(t, renderSamplesBefore+2, histogramSampleTotal(t, observability.ChrononRenderSeconds),
		"each per-item artifact contributes its own Chronon render phase")
	require.Equal(t, encodeSamplesBefore+2, histogramSampleTotal(t, observability.ChrononEncodeSeconds))
	require.Equal(t, framesBefore+216, metricValue(t, observability.ChrononFramesRenderedTotal.WithLabelValues(chrononVulkanBackend)),
		"frames are summed from the item lineage, never from the duplicated first-item artifact")
}

func TestOverlayRenderPhaseFailureRecordsOutcomeWithoutGpuMetrics(t *testing.T) {
	repo := newInMemRunRepository()
	req := defaultTestRequest()
	req.Render.Enabled = true
	runID := "run-metrics-failure"
	require.NoError(t, repo.Create(context.Background(), &GenerationRun{
		ID: runID, Request: req, Status: RunStatusPending, CurrentStage: StageNormalizing,
	}))

	renderErr := errors.New("render job failed with exit code 1")
	runner := &Runner{
		overlayRenderEnqueuer: &failingRenderEnqueuer{err: renderErr},
		log:                   zap.NewNop(),
		recorder:              noopExecutionRecorder{},
		repo:                  repo,
	}
	result := &GenerateResult{
		OverlayPlan: &capmodel.OverlayPlan{
			SchemaVersion: capmodel.SchemaVersionPlan, PlanID: "plan-failure", VideoID: "video-failure",
			Items: []capmodel.OverlayItem{{ID: "a"}},
		},
	}

	successBefore := metricValue(t, observability.OverlayRenderTotal.WithLabelValues(renderOutcomeSuccess))
	failureBefore := metricValue(t, observability.OverlayRenderTotal.WithLabelValues(renderOutcomeFailure))
	boundarySamplesBefore := histogramSampleTotal(t, observability.OverlayRenderDurationSeconds)
	renderSamplesBefore := histogramSampleTotal(t, observability.ChrononRenderSeconds)
	framesBefore := metricValue(t, observability.ChrononFramesRenderedTotal.WithLabelValues(chrononVulkanBackend))

	require.False(t, runner.runOverlayRenderPhase(context.Background(), runID, req, ExecutionContext{}, 0, audioCompileState{}, result),
		"a failed render must fail the phase")
	require.Nil(t, result.OverlayRender, "a failed render must not persist a render reference")

	require.Equal(t, failureBefore+1, metricValue(t, observability.OverlayRenderTotal.WithLabelValues(renderOutcomeFailure)))
	require.Equal(t, successBefore, metricValue(t, observability.OverlayRenderTotal.WithLabelValues(renderOutcomeSuccess)))
	require.Equal(t, boundarySamplesBefore+1, histogramSampleTotal(t, observability.OverlayRenderDurationSeconds),
		"the wall time of a FAILED render is still a measured wait")
	require.Equal(t, renderSamplesBefore, histogramSampleTotal(t, observability.ChrononRenderSeconds),
		"a failed render certified no artifact, so the GPU series must stay untouched")
	require.Equal(t, framesBefore, metricValue(t, observability.ChrononFramesRenderedTotal.WithLabelValues(chrononVulkanBackend)))
}

func TestOverlayRenderPhaseHandoffsInferenceModelBeforeGPUWork(t *testing.T) {
	handoffDone := false
	enqueuer := &gpuTelemetryRenderEnqueuer{onEnqueue: func() {
		require.True(t, handoffDone, "overlay render must wait for inference model release")
	}}
	runner := &Runner{overlayRenderEnqueuer: enqueuer, log: zap.NewNop()}
	runner.SetOverlayModelHandoff(func(context.Context) error {
		handoffDone = true
		return nil
	})
	req := defaultTestRequest()
	req.Render.Enabled = true
	result := &GenerateResult{OverlayPlan: &capmodel.OverlayPlan{
		SchemaVersion: capmodel.SchemaVersionPlan, PlanID: "plan-handoff", VideoID: "video-handoff",
		Items: []capmodel.OverlayItem{{ID: "image-1"}},
	}}
	if !runner.runOverlayRenderPhase(context.Background(), "run-handoff", req, ExecutionContext{}, 0, audioCompileState{}, result) {
		t.Fatal("overlay render phase failed")
	}
	if !handoffDone {
		t.Fatal("inference handoff was not requested")
	}
}

// TestRecordChrononArtifactMetricsPrefersItemLineageOverDuplicatedArtifact pins
// the double-count guard directly: the wire duplicates the first item's
// artifact onto RenderReference.Artifact, so an implementation that observed
// both would report 2 frames for a single-render run.
func TestRecordChrononArtifactMetricsPrefersItemLineageOverDuplicatedArtifact(t *testing.T) {
	first := &RenderArtifact{ID: "artifact-0", Backend: chrononVulkanBackend, RenderMS: 500, EncodeMS: 100, FrameCount: 50}
	second := &RenderArtifact{ID: "artifact-1", Backend: chrononVulkanBackend, RenderMS: 700, EncodeMS: 140, FrameCount: 70}
	ref := RenderReference{
		JobID:    "job-dup",
		Status:   "COMPLETED",
		Artifact: first, // the wire duplicate of items[0]
		Items: []OverlayItemRenderReference{
			{ItemID: "item-0", Artifact: first},
			{ItemID: "item-1", Artifact: second},
		},
	}

	require.Equal(t, []*RenderArtifact{first, second}, renderedArtifacts(ref))

	framesBefore := metricValue(t, observability.ChrononFramesRenderedTotal.WithLabelValues(chrononVulkanBackend))
	renderSamplesBefore := histogramSampleTotal(t, observability.ChrononRenderSeconds)

	recordChrononArtifactMetrics(ref)

	require.Equal(t, framesBefore+120, metricValue(t, observability.ChrononFramesRenderedTotal.WithLabelValues(chrononVulkanBackend)),
		"50 + 70 frames — the duplicated first-item artifact must not add another 50")
	require.Equal(t, renderSamplesBefore+2, histogramSampleTotal(t, observability.ChrononRenderSeconds))

	// A worker that reported no phase must not be observed at all: a zero would
	// drag the histogram down and hide the missing measurement.
	silentBefore := histogramSampleTotal(t, observability.ChrononRenderSeconds)
	recordChrononArtifactMetrics(RenderReference{Artifact: &RenderArtifact{ID: "no-telemetry", Backend: chrononVulkanBackend}})
	require.Equal(t, silentBefore, histogramSampleTotal(t, observability.ChrononRenderSeconds))
}

// TestRecordChrononArtifactMetricsLabelsUnknownBackend pins that the backend
// label is never the empty string: an unreported backend must not create a
// nameless series that dashboards silently drop.
func TestRecordChrononArtifactMetricsLabelsUnknownBackend(t *testing.T) {
	framesBefore := metricValue(t, observability.ChrononFramesRenderedTotal.WithLabelValues(unknownChrononBackend))
	recordChrononArtifactMetrics(RenderReference{Artifact: &RenderArtifact{ID: "no-backend", FrameCount: 12}})
	require.Equal(t, framesBefore+12, metricValue(t, observability.ChrononFramesRenderedTotal.WithLabelValues(unknownChrononBackend)))
}

// TestOverlayRenderPhaseRecordsPlanSizeEvenWithoutEnqueueContract keeps the
// skip contract honest: a run that does not render must not observe anything.
func TestOverlayRenderPhaseSkipRecordsNothing(t *testing.T) {
	runner := &Runner{log: zap.NewNop()}
	req := defaultTestRequest()
	req.Render.Enabled = true
	result := &GenerateResult{
		OverlayPlan: &capmodel.OverlayPlan{
			SchemaVersion: capmodel.SchemaVersionPlan, PlanID: "plan-skip", VideoID: "video-skip",
			Items: []capmodel.OverlayItem{{ID: "a"}},
		},
	}
	itemsSamplesBefore := histogramSampleTotal(t, observability.OverlayRenderItems)
	require.True(t, runner.runOverlayRenderPhase(context.Background(), "run-skip", req, ExecutionContext{}, 0, audioCompileState{}, result))
	require.Equal(t, itemsSamplesBefore, histogramSampleTotal(t, observability.OverlayRenderItems),
		"an unwired enqueuer renders nothing, so nothing may be measured")
}

// languageCapturingRenderEnqueuer records every submitted plan language and
// plan id. It is MUTEX-PROTECTED because the render fan-out submits from
// multiple worker goroutines: an unsynchronised append here would be a data race
// that `go test -race` must fail on.
type languageCapturingRenderEnqueuer struct {
	mu        sync.Mutex
	languages []string
	planIDs   []string
	delay     time.Duration
	inFlight  int
	maxInFlgt int
}

func (e *languageCapturingRenderEnqueuer) EnqueueChrononPlanItems(ctx context.Context, plan capmodel.OverlayPlan) (RenderReference, error) {
	return e.EnqueueChrononPlan(ctx, plan)
}

func (e *languageCapturingRenderEnqueuer) EnqueueChrononPlan(_ context.Context, plan capmodel.OverlayPlan) (RenderReference, error) {
	e.mu.Lock()
	e.languages = append(e.languages, plan.Language)
	e.planIDs = append(e.planIDs, plan.PlanID)
	e.inFlight++
	if e.inFlight > e.maxInFlgt {
		e.maxInFlgt = e.inFlight
	}
	delay := e.delay
	e.mu.Unlock()

	if delay > 0 {
		time.Sleep(delay)
	}

	e.mu.Lock()
	e.inFlight--
	e.mu.Unlock()
	return RenderReference{JobID: plan.PlanID, Status: "COMPLETED"}, nil
}

func (e *languageCapturingRenderEnqueuer) snapshot() ([]string, []string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]string(nil), e.languages...), append([]string(nil), e.planIDs...)
}

func (e *languageCapturingRenderEnqueuer) peakInFlight() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.maxInFlgt
}

func TestOverlayRenderPhaseRendersEveryLocalizedPlanInRequestOrder(t *testing.T) {
	enqueuer := &languageCapturingRenderEnqueuer{}
	runner := &Runner{overlayRenderEnqueuer: enqueuer, log: zap.NewNop()}
	result := &GenerateResult{
		OverlayPlan: &capmodel.OverlayPlan{
			SchemaVersion: capmodel.SchemaVersionPlan, PlanID: "run-en", VideoID: "video-en", Language: "en",
			Items: []capmodel.OverlayItem{{ID: "phrase-en"}},
		},
		LocalizedOverlayPlans: map[Language]*capmodel.OverlayPlan{
			"it": {SchemaVersion: capmodel.SchemaVersionPlan, PlanID: "run-it", VideoID: "video-it", Language: "it", Items: []capmodel.OverlayItem{{ID: "phrase-it"}}},
			"fr": {SchemaVersion: capmodel.SchemaVersionPlan, PlanID: "run-fr", VideoID: "video-fr", Language: "fr", Items: []capmodel.OverlayItem{{ID: "phrase-fr"}}},
		},
	}
	req := defaultTestRequest()
	req.SourceLanguage = "en"
	req.Languages = []Language{"it", "en", "fr"}
	req.Render.Enabled = true

	require.True(t, runner.runOverlayRenderPhase(context.Background(), "run-multilingual", req, ExecutionContext{}, 0, audioCompileState{}, result))

	// The fan-out makes submission ORDER non-deterministic by design; the SET of
	// rendered languages is what the contract pins. The durable result stays
	// deterministic because it is keyed by language.
	languages, planIDs := enqueuer.snapshot()
	require.ElementsMatch(t, []string{"en", "it", "fr"}, languages,
		"every requested language renders exactly once, source plan included")
	require.ElementsMatch(t, []string{"run-en", "run-it", "run-fr"}, planIDs)
	require.Equal(t, "run-en", result.OverlayRender.JobID)
	require.Equal(t, "run-it", result.LocalizedOverlayRenders["it"].JobID)
	require.Equal(t, "run-fr", result.LocalizedOverlayRenders["fr"].JobID)

	// A recovered run with the completed references already in its result must
	// reuse them rather than submit duplicate GPU work.
	require.True(t, runner.runOverlayRenderPhase(context.Background(), "run-multilingual", req, ExecutionContext{}, 0, audioCompileState{}, result))
	languages, _ = enqueuer.snapshot()
	require.Len(t, languages, 3, "a second pass must not re-submit already-certified renders")
}

// TestOverlayRenderPhaseFansOutLanguagesInParallel pins the wall-clock win that
// motivated the change: with the default width (2) and several languages whose
// renders each block, more than one render must be in flight at once. A serial
// implementation would report peak in-flight 1 and fail here.
func TestOverlayRenderPhaseFansOutLanguagesInParallel(t *testing.T) {
	enqueuer := &languageCapturingRenderEnqueuer{delay: 40 * time.Millisecond}
	runner := &Runner{overlayRenderEnqueuer: enqueuer, log: zap.NewNop()}
	require.Equal(t, DefaultOverlayRenderConcurrency, runner.overlayRenderWorkers())

	result := &GenerateResult{
		OverlayPlan: &capmodel.OverlayPlan{
			SchemaVersion: capmodel.SchemaVersionPlan, PlanID: "run-en", VideoID: "video-en", Language: "en",
			Items: []capmodel.OverlayItem{{ID: "phrase-en"}},
		},
		LocalizedOverlayPlans: map[Language]*capmodel.OverlayPlan{
			"it": {SchemaVersion: capmodel.SchemaVersionPlan, PlanID: "run-it", Language: "it", Items: []capmodel.OverlayItem{{ID: "p-it"}}},
			"de": {SchemaVersion: capmodel.SchemaVersionPlan, PlanID: "run-de", Language: "de", Items: []capmodel.OverlayItem{{ID: "p-de"}}},
			"fr": {SchemaVersion: capmodel.SchemaVersionPlan, PlanID: "run-fr", Language: "fr", Items: []capmodel.OverlayItem{{ID: "p-fr"}}},
		},
	}
	req := defaultTestRequest()
	req.SourceLanguage = "en"
	req.Languages = []Language{"it", "de", "fr"}
	req.Render.Enabled = true

	started := time.Now()
	require.True(t, runner.runOverlayRenderPhase(context.Background(), "run-parallel", req, ExecutionContext{}, 0, audioCompileState{}, result))
	elapsed := time.Since(started)

	require.Greater(t, enqueuer.peakInFlight(), 1,
		"at least two language renders must overlap; in-flight stayed at 1 (serial loop)")
	require.LessOrEqual(t, enqueuer.peakInFlight(), DefaultOverlayRenderConcurrency,
		"the fan-out must never exceed the configured width")
	// 4 plans × 40ms serial would be ≥160ms; two slots bring it under that.
	require.Less(t, elapsed, 160*time.Millisecond,
		"4 blocking renders must not be paid sequentially")

	// Determinism: every language still lands on its own key regardless of
	// completion order.
	require.Equal(t, "run-en", result.OverlayRender.JobID)
	require.Equal(t, "run-it", result.LocalizedOverlayRenders["it"].JobID)
	require.Equal(t, "run-de", result.LocalizedOverlayRenders["de"].JobID)
	require.Equal(t, "run-fr", result.LocalizedOverlayRenders["fr"].JobID)
}

// TestSetOverlayRenderConcurrency pins the operator surface: <= 0 restores the
// certified default, and an explicit value — including the single-slot serial
// baseline — is honored.
func TestSetOverlayRenderConcurrency(t *testing.T) {
	runner := &Runner{}
	runner.SetOverlayRenderConcurrency(0)
	require.Equal(t, DefaultOverlayRenderConcurrency, runner.overlayRenderWorkers())
	runner.SetOverlayRenderConcurrency(-4)
	require.Equal(t, DefaultOverlayRenderConcurrency, runner.overlayRenderWorkers())
	runner.SetOverlayRenderConcurrency(1)
	require.Equal(t, 1, runner.overlayRenderWorkers())
	runner.SetOverlayRenderConcurrency(3)
	require.Equal(t, 3, runner.overlayRenderWorkers())
}
