// Package jobs (api/jobs) — handler_get_full_test.go.
//
// PR-ERROR-SURFACING regression test (2026-07-04).
//
// Pins the canonical contract that GET /api/jobs/{id}/full surfaces the
// canonical job.Error field at TOP-LEVEL, matching parity with the
// /api/jobs LIST endpoint (which already exposes each slice element's
// `error` JSON tag via internal/kernel/job/job.go::Job.Error).
//
// Pre-PR contract violation: the gin.H literal in handler.GetFull
// omitted the `error` field at top-level. Even when the DB column
// held a 123-char typed error string (e.g. "generation: postprocess
// failed: generation: entity extractor unavailable"), operators
// polling /full saw error=None (top-level) and had to fall back to
// the nested job.error path. Post-PR contract: top-level error is
// populated, mirror contract holds (top-level == nested job.error),
// and the canonical typed sentinel `scriptpkg.ErrScriptGenerationFailed`
// surfaces verbatim.
//
// Stub pattern mirrors the canonical fakeJobService pattern from
// internal/api/assets/storage/handler_test.go (8-method job.Service
// stub: Enqueue / Get / Cancel / List / IsTerminal / RegisterHandler /
// ListEvents / Retry).
package jobs

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	job "github.com/Marcuss-ops/PipelineGen/internal/kernel/job"
	kernobs "github.com/Marcuss-ops/PipelineGen/internal/kernel/observability"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// stubServiceForGetFull is the minimal job.Service stub that
// satisfies the 8-method signature. Mirrors internal/api/assets/storage/
// handler_test.go::fakeJobService verbatim (no Comments added); the
// difference is the Parameters on Get + ListEvents which feed the
// regression test scenarios below.
type stubServiceForGetFull struct {
	// outErr is the canonical job.Error value returned from Get().
	// Tests set this to drive the typed-sentinel / mismatch scenarios.
	outErr string

	// outStatus is the canonical job.Status value returned from Get().
	// Tests set this to drive the FAILED / SUCCEEDED / RUNNING scenarios.
	outStatus job.Status

	// outID / outType are returned from Get().
	outID   string
	outType string

	// eventsList / eventsErr feed the events slice via ListEvents().
	eventsList []job.Event
	eventsErr  error

	// outResult is the canonical job.Result payload returned from Get()
	// (surfaced verbatim as the /full `result` field).
	outResult json.RawMessage

	// outPayload is the original request payload. /full reads force_refresh
	// from it to label the timing projection cold or warm.
	outPayload json.RawMessage
}

func (s *stubServiceForGetFull) Enqueue(_ context.Context, _ *job.EnqueueRequest) (*job.Job, error) {
	return nil, nil
}
func (s *stubServiceForGetFull) Get(_ context.Context, _ string) (*job.Job, error) {
	return &job.Job{
		ID:      s.outID,
		Type:    s.outType,
		Status:  s.outStatus,
		Error:   s.outErr,
		Result:  s.outResult,
		Payload: s.outPayload,
	}, nil
}
func (s *stubServiceForGetFull) Cancel(_ context.Context, _ string) error { return nil }
func (s *stubServiceForGetFull) List(_ context.Context, _ job.Filter) ([]job.Job, error) {
	return nil, nil
}
func (s *stubServiceForGetFull) IsTerminal(_ job.Status) bool          { return false }
func (s *stubServiceForGetFull) RegisterHandler(_ string, _ any) error { return nil }
func (s *stubServiceForGetFull) ListEvents(_ context.Context, _ string) ([]job.Event, error) {
	return s.eventsList, s.eventsErr
}
func (s *stubServiceForGetFull) Retry(_ context.Context, _ string) (*job.Job, error) {
	return nil, nil
}

// Compile-time pin: stub MUST satisfy job.Service to be wired
// into JobsHandler.service (typed as job.Service via the
// domain/job alias). Surfaces signature drift at build time, not
// runtime panic.
var _ job.Service = (*stubServiceForGetFull)(nil)

// pushedType is the canonical job-type discriminator for script.generate
// jobs (lives canonical SSOT at internal/kernel/script/job_types.go,
// re-exported at internal/domain/job/job.go). Tests reference this
// constant directly instead of literal "script.generate" to maintain
// godlike/06 SSOT (one canonical owner per fact).
const pushedType = scriptpkg.TypeGenerate

// ── Regression tests for GetFull top-level error contract ─────────

// fullResponseEnvelope is the canonical wire-shape decoded in the
// regression tests below. Pre-PR contract (after Blocco C1-Step 13):
// gin.H literal enumerated id/type/status/progress/current_step/
// events/result/retryable/job — `error` was absent. Post-PR contract:
// adds top-level `error`.
type fullResponseEnvelope struct {
	ID          string          `json:"id"`
	Type        string          `json:"type"`
	Status      job.Status      `json:"status"`
	Progress    int             `json:"progress"`
	Error       string          `json:"error"`
	CurrentStep job.Status      `json:"current_step"`
	Events      []job.Event     `json:"events"`
	Result      json.RawMessage `json:"result"`
	Retryable   bool            `json:"retryable"`
	Job         *job.Job        `json:"job"`
}

// runGetFull wires the canonical handler to a stub service, mounts it on
// a fresh gin router, fires an httptest request, and decodes the JSON
// response into the envelope. Returns (env, raw response bytes).
func runGetFull(t *testing.T, stub *stubServiceForGetFull) (*fullResponseEnvelope, []byte, int) {
	t.Helper()

	gin.SetMode(gin.TestMode)
	h := NewJobsHandler(stub, nil, zap.NewNop())
	router := gin.New()
	rg := router.Group("/jobs")
	h.RegisterRoutes(rg)

	rec := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodGet, "/jobs/"+stub.outID+"/full", nil)
	router.ServeHTTP(rec, req)

	env := &fullResponseEnvelope{}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), env), "response should be valid JSON")
	return env, rec.Body.Bytes(), rec.Code
}

// TestGetFull_TopLevelErrorFieldPopulated is the load-bearing regression
// test. Pre-PR, the response body did NOT contain a top-level "error"
// key — even when the DB column held a 123-char error string, the
// response was empty at that path. Post-PR, this test fails loudly
// if any future change reverts the gin.H literal to omit `error`.
func TestGetFull_TopLevelErrorFieldPopulated(t *testing.T) {
	// var (not const) because scriptpkg.ErrScriptGenerationFailed.Error()
	// is a method call — not a compile-time constant. Computed once at
	// package init; the SSOT pin in TestGetFull_TypedSentinelVerbatimPresence
	// keeps the literal value in lockstep.
	var wantErr = scriptpkg.ErrScriptGenerationFailed.Error() +
		": generation: postprocess failed: generation: entity extractor unavailable"

	stub := &stubServiceForGetFull{
		outID:     "job-regression-1",
		outType:   pushedType,
		outStatus: job.StatusFailed,
		outErr:    wantErr,
	}
	env, body, code := runGetFull(t, stub)

	require.Equal(t, http.StatusOK, code)
	assert.Equal(t, wantErr, env.Error,
		"top-level `error` MUST equal job.Error verbatim (PR-ERROR-SURFACING contract)")
	assert.Contains(t, string(body), `"error":"`+wantErr+`"`,
		"raw response body MUST serialize top-level `error` JSON")

	t.Logf("top-level error propagated: %.80s...", env.Error)
}

// TestGetFull_TypedSentinelVerbatimPresence asserts that the canonical
// typed-error sentinel reaches the response payload as a substring.
// The probe text is derived from scriptpkg.ErrScriptGenerationFailed.Error()
// so the test stays in lockstep with the canonical sentinel at
// internal/kernel/script/generation_errors.go.
func TestGetFull_TypedSentinelVerbatimPresence(t *testing.T) {
	const sentinelPrefix = "generation: script generation failed" // matches ErrScriptGenerationFailed.Error()
	const phaseSentinelPrefix = "generation: postprocess failed"  // matches ErrPostprocessFailed.Error()
	const fullErr = sentinelPrefix + ": " + phaseSentinelPrefix + ": any-inner-error-message"

	stub := &stubServiceForGetFull{
		outID:     "job-regression-2",
		outType:   pushedType,
		outStatus: job.StatusFailed,
		outErr:    fullErr,
	}
	env, _, code := runGetFull(t, stub)
	require.Equal(t, http.StatusOK, code)

	// 1. Canonical umbrella-envelope sentinel prefix IS present verbatim
	//    in the top-level response (errors.Is walk prerequisite for
	//    operators/clients).
	assert.Contains(t, env.Error, sentinelPrefix,
		"top-level error MUST surface the canonical umbrella prelude (ErrScriptGenerationFailed)")

	// 2. Phase-level sentinel is ALSO present verbatim (granular walk).
	assert.Contains(t, env.Error, phaseSentinelPrefix,
		"top-level error MUST also preserve the phase-level sentinel for granular errors.Is")

	// 3. SSOT pin: scriptpkg.ErrScriptGenerationFailed string MUST NOT drift.
	assert.Equal(t, sentinelPrefix, scriptpkg.ErrScriptGenerationFailed.Error(),
		"scriptpkg.ErrScriptGenerationFailed string MUST NOT drift (SSOT lockstep)")
}

// TestGetFull_MirrorContract_TopLevelEqualsNested locks the contract
// that top-level .error and nested .job.error render the same JSON
// string — operators can paste either path into their tooling and
// get the canonical message. Pre-PR, .error was missing entirely;
// post-PR, both surfaces match.
func TestGetFull_MirrorContract_TopLevelEqualsNested(t *testing.T) {
	const wantErr = "script.generate: postprocess: typed-error-sentinel-propagation-test"

	stub := &stubServiceForGetFull{
		outID:     "job-regression-3",
		outType:   pushedType,
		outStatus: job.StatusFailed,
		outErr:    wantErr,
	}
	env, _, code := runGetFull(t, stub)
	require.Equal(t, http.StatusOK, code)
	require.NotNil(t, env.Job, "nested `job` envelope MUST remain (backward compat)")

	assert.Equal(t, wantErr, env.Error,
		"top-level .error MUST equal job.Error verbatim")
	assert.Equal(t, wantErr, env.Job.Error,
		"nested .job.error MUST equal job.Error verbatim (canonical kernel/job.Job.Error JSON tag)")

	assert.Equal(t, env.Error, env.Job.Error,
		"mirror contract: top-level .error MUST equal nested .job.error")
}

// TestGetFull_EmptyErrorOnSuccess confirms that an SUCCEEDED job with
// no error produces an empty top-level error string. The test fails if
// a future refactor accidentally defaults to "null" at the top-level
// when no error exists.
func TestGetFull_EmptyErrorOnSuccess(t *testing.T) {
	stub := &stubServiceForGetFull{
		outID:     "job-regression-4",
		outType:   pushedType,
		outStatus: job.StatusSucceeded,
		outErr:    "", // empty
	}
	env, body, code := runGetFull(t, stub)
	require.Equal(t, http.StatusOK, code)
	assert.Equal(t, "", env.Error, "empty job.Error MUST round-trip as empty top-level")
	assert.Contains(t, string(body), `"error":""`,
		"empty error MUST serialize as `\"error\":\"\"` (not absent — contract is field-present)")
}

// TestGetFull_ExposesTimingReferences pins the timing-bundle surface on
// the /full payload: a script.generate result whose scene binding carries
// a per-language VoiceoverTimingBinding must surface verbatim in the
// `result` field (the handler passes j.Result through untouched), while
// the word-level timing array stays in the published timing.json (never
// inlined in the binding).
func TestGetFull_ExposesTimingReferences(t *testing.T) {
	envelope := scriptpkg.GenerationEnvelopeResult{
		Version: scriptpkg.EnvelopeVersion,
		OK:      true,
		Items: []scriptpkg.GenerationEnvelopeItem{{
			ItemID: "item-1",
			Result: &scriptpkg.GenerationResult{
				Output: scriptpkg.ScriptOutput{SpecScene: scriptpkg.SpecSceneOutput{Version: 1, Scenes: []scriptpkg.SpecScene{{
					ID:   "scene-1",
					Text: "Il celebre incontro di Teano",
					Bindings: scriptpkg.SceneBindings{Voiceover: &scriptpkg.VoiceoverBinding{
						Status: "completed",
						Link:   "https://drive.google.com/file/d/audio-it/view",
						Timing: map[string]scriptpkg.VoiceoverTimingBinding{
							"it": {
								Status:       "completed",
								JSONLink:     "https://drive.google.com/file/d/timing-it/view",
								SRTLink:      "https://drive.google.com/file/d/subtitles-it-srt/view",
								VTTLink:      "https://drive.google.com/file/d/subtitles-it-vtt/view",
								BoundaryMode: "word",
								WordCount:    184,
								DurationUS:   18_342_000,
								TextSHA256:   "text-en",
								AudioSHA256:  "audio-en",
							},
						},
					}},
				}}},
				},
			}}},
		Summary: scriptpkg.GenerationEnvelopeSummary{Total: 1, Succeeded: 1},
	}
	raw, err := json.Marshal(envelope)
	require.NoError(t, err)

	stub := &stubServiceForGetFull{
		outID:     "job-timing-1",
		outType:   pushedType,
		outStatus: job.StatusSucceeded,
		outResult: raw,
	}
	env, body, code := runGetFull(t, stub)
	require.Equal(t, http.StatusOK, code)
	require.NotEmpty(t, env.Result, "/full must surface the job result payload")
	result := string(env.Result)
	assert.Contains(t, result, `"timing"`, "the result payload must expose the per-language timing map")
	assert.Contains(t, result, `"json_link"`, "the timing bundle must expose the timing.json link")
	assert.Contains(t, result, `"vtt_link"`, "the timing bundle must expose the VTT link")
	assert.Contains(t, result, `"duration_us"`, "the timing bundle must expose the duration")
	assert.NotContains(t, result, `"words"`, "the /full payload must NOT inline the word-level timing array")
	_ = body
}

// stubHistoryReader is the minimal HistoryReader stub that returns a
// canned run-report JSON for GetRunReport (the timing-diagnostics surface).
type stubHistoryReader struct {
	report       json.RawMessage
	scriptRun    *ScriptRunSnapshot
	scriptRunErr error
	err          error
}

func (s *stubHistoryReader) ListHistory(_ context.Context, _ HistoryFilter) ([]HistoryItem, error) {
	return nil, nil
}
func (s *stubHistoryReader) GetRunReport(_ context.Context, _ string) (json.RawMessage, error) {
	return s.report, s.err
}
func (s *stubHistoryReader) GetScriptRunSnapshot(_ context.Context, _ string) (*ScriptRunSnapshot, error) {
	return s.scriptRun, s.scriptRunErr
}

var _ HistoryReader = (*stubHistoryReader)(nil)
var _ ScriptRunReader = (*stubHistoryReader)(nil)

// runGetFullWithHistory wires the canonical handler with a stub service AND a
// history reader, then fires GET /api/jobs/{id}/full.
func runGetFullWithHistory(t *testing.T, stub *stubServiceForGetFull, history HistoryReader) []byte {
	t.Helper()

	gin.SetMode(gin.TestMode)
	h := NewJobsHandler(stub, nil, zap.NewNop())
	h.SetHistoryReader(history)
	router := gin.New()
	rg := router.Group("/jobs")
	h.RegisterRoutes(rg)

	rec := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodGet, "/jobs/"+stub.outID+"/full", nil)
	router.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	return rec.Body.Bytes()
}

// TestGetFull_ExposesTimingBreakdown pins the PR-SCRIPT-TIMING contract: the
// /full payload exposes a `timing` object derived from the canonical run
// report (wall, attributed/unattributed, bottleneck, per-stage and
// per-operation work) — never from job timestamps.
func TestGetFull_ExposesTimingBreakdown(t *testing.T) {
	report := kernobs.RunReport{
		WallTimeMs: 86721,
		Stages: []kernobs.StageReport{
			{Name: "source.resolve", Status: "completed", DurationMs: 1840},
			{Name: "script.plan", Status: "completed", DurationMs: 365},
			{Name: "script.engine", Status: "completed", DurationMs: 79320},
			{Name: "script.postprocess", Status: "completed", DurationMs: 2994},
			{Name: "persistence.sqlite", Status: "completed", DurationMs: 281},
			{Name: "audio_publish", Status: "completed", DurationMs: 918},
		},
		Operations: []kernobs.OperationReport{
			{Stage: "source.resolve", Component: "vector_search", Operation: "search", DurationMs: 420},
			{Stage: "source.resolve", Component: "sqlite", Operation: "hydrate", DurationMs: 690},
			{Stage: "script.engine", Component: "ollama", Operation: "generate", DurationMs: 78910},
			{Stage: "audio_publish", Component: "drive", Operation: "upload", DurationMs: 710},
		},
	}
	raw, err := json.Marshal(&report)
	require.NoError(t, err)

	stub := &stubServiceForGetFull{
		outID:     "job-timing-diag-1",
		outType:   pushedType,
		outStatus: job.StatusSucceeded,
	}
	body := runGetFullWithHistory(t, stub, &stubHistoryReader{report: raw})

	var envelope struct {
		Timing kernobs.TimingSummary `json:"timing"`
	}
	require.NoError(t, json.Unmarshal(body, &envelope))

	timing := envelope.Timing
	assert.Equal(t, int64(86721), timing.WallMs, "timing.wall_ms must equal the canonical run wall time")
	assert.Equal(t, "script.engine", timing.BottleneckStage, "bottleneck_stage must be the top-level max-duration stage")
	assert.Equal(t, "ollama.generate", timing.BottleneckOperation, "bottleneck_operation must be the dominant operation under the bottleneck stage")

	stageMs := make(map[string]int64, len(timing.Stages))
	for _, st := range timing.Stages {
		stageMs[st.Name] = st.DurationMs
	}
	assert.Equal(t, int64(1840), stageMs["source.resolve"], "source.resolve stage wall must surface")
	assert.Equal(t, int64(281), stageMs["persistence.sqlite"], "persistence.sqlite stage wall must surface")
	assert.Equal(t, int64(918), stageMs["audio_publish"], "audio_publish stage wall must surface")

	opWork := make(map[string]int64, len(timing.Operations))
	for _, op := range timing.Operations {
		opWork[op.Component+"."+op.Operation] = op.WorkMs
	}
	assert.Equal(t, int64(420), opWork["vector_search.search"], "vector_search.search work must surface")
	assert.Equal(t, int64(690), opWork["sqlite.hydrate"], "sqlite.hydrate work must surface")
	assert.Equal(t, int64(78910), opWork["ollama.generate"], "ollama.generate work must surface")
	assert.Equal(t, int64(710), opWork["drive.upload"], "drive.upload work must surface")
}

// TestGetFull_ExposesSceneCriticalPathAndWarmRunMode pins that /full projects
// the per-scene DAG chain and labels a force_refresh=false request as warm.
func TestGetFull_ExposesSceneCriticalPathAndWarmRunMode(t *testing.T) {
	base := time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC)
	report := kernobs.RunReport{
		WallTimeMs: 4000,
		SceneTimeline: &kernobs.SceneTimeline{Entries: []kernobs.SceneStageEntry{
			{SceneID: "scene-1", Stage: kernobs.SceneStageText, StartedAt: base, CompletedAt: base.Add(time.Second), WorkMs: 1000},
			{SceneID: "scene-1", Stage: kernobs.SceneStageTTS, StartedAt: base.Add(time.Second), CompletedAt: base.Add(3 * time.Second), WorkMs: 2000},
		}},
	}
	raw, err := json.Marshal(&report)
	require.NoError(t, err)
	stub := &stubServiceForGetFull{
		outID:      "job-dag-warm",
		outType:    pushedType,
		outStatus:  job.StatusSucceeded,
		outPayload: json.RawMessage(`{"version":3,"preset":"custom","force_refresh":false,"items":[{"id":"item-1"}]}`),
	}
	body := runGetFullWithHistory(t, stub, &stubHistoryReader{report: raw})

	var envelope struct {
		Timing struct {
			RunMode           string                     `json:"run_mode"`
			ForceRefresh      bool                       `json:"force_refresh"`
			SceneCriticalPath *kernobs.SceneCriticalPath `json:"scene_critical_path"`
		} `json:"timing"`
	}
	require.NoError(t, json.Unmarshal(body, &envelope))
	assert.Equal(t, "warm", envelope.Timing.RunMode, "force_refresh=false must label a warm run")
	assert.False(t, envelope.Timing.ForceRefresh)
	require.NotNil(t, envelope.Timing.SceneCriticalPath, "timing must expose the scene DAG chain")
	assert.Equal(t, int64(3000), envelope.Timing.SceneCriticalPath.TotalMs)
	require.Len(t, envelope.Timing.SceneCriticalPath.Chain, 2)
	assert.Equal(t, kernobs.SceneStageText, envelope.Timing.SceneCriticalPath.Chain[0].Stage)
	assert.Equal(t, kernobs.SceneStageTTS, envelope.Timing.SceneCriticalPath.Chain[1].Stage)
}

// TestGetFull_ForceRefreshMarksColdRunMode pins that a forced refresh is not
// confused with a warm run.
func TestGetFull_ForceRefreshMarksColdRunMode(t *testing.T) {
	report := kernobs.RunReport{WallTimeMs: 1000}
	raw, err := json.Marshal(&report)
	require.NoError(t, err)
	stub := &stubServiceForGetFull{
		outID:      "job-dag-cold",
		outType:    pushedType,
		outStatus:  job.StatusSucceeded,
		outPayload: json.RawMessage(`{"version":3,"preset":"custom","force_refresh":true,"items":[]}`),
	}
	body := runGetFullWithHistory(t, stub, &stubHistoryReader{report: raw})

	var envelope struct {
		Timing struct {
			RunMode      string `json:"run_mode"`
			ForceRefresh bool   `json:"force_refresh"`
		} `json:"timing"`
	}
	require.NoError(t, json.Unmarshal(body, &envelope))
	assert.Equal(t, "cold", envelope.Timing.RunMode)
	assert.True(t, envelope.Timing.ForceRefresh)
}

// TestTimingRunMode pins the accepted force_refresh locations and the
// unknown-payload behavior (empty mode, never a guessed warm run).
func TestTimingRunMode(t *testing.T) {
	cases := []struct {
		name       string
		payload    string
		wantMode   string
		wantForced bool
	}{
		{name: "missing", payload: "", wantMode: "", wantForced: false},
		{name: "invalid", payload: "{", wantMode: "", wantForced: false},
		{name: "warm root", payload: `{"force_refresh":false}`, wantMode: "warm", wantForced: false},
		{name: "cold root", payload: `{"force_refresh":true}`, wantMode: "cold", wantForced: true},
		{name: "cold item source", payload: `{"items":[{"source":{"force_refresh":true}}]}`, wantMode: "cold", wantForced: true},
		{name: "cold script params", payload: `{"items":[{"script_params":{"force_refresh":true}}]}`, wantMode: "cold", wantForced: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mode, forced := timingRunMode(json.RawMessage(tc.payload))
			assert.Equal(t, tc.wantMode, mode)
			assert.Equal(t, tc.wantForced, forced)
		})
	}
}

// TestGetFull_CoreReadyProjectsDurableScriptWithoutCompletingJob pins the
// availability projection on the exact endpoint clients poll: the canonical
// script is exposed while the broker job stays RUNNING and its result is not
// prematurely presented as complete.
func TestGetFull_CoreReadyProjectsDurableScriptWithoutCompletingJob(t *testing.T) {
	scriptResult := json.RawMessage(`{"output":{"text":"Script already available"},"scenes":[{"id":"scene-0","text":{"en":"Script already available"}}]}`)
	stub := &stubServiceForGetFull{
		outID:     "job-core-ready",
		outType:   pushedType,
		outStatus: job.StatusRunning,
		eventsList: []job.Event{{
			ID: "evt-render", JobID: "job-core-ready", Type: "artifact.publish", Message: "publishing required artifacts",
		}},
	}
	history := &stubHistoryReader{scriptRun: &ScriptRunSnapshot{
		RunID: "run-core-ready", Status: "RUNNING", CurrentStage: "CORE_READY", Result: scriptResult,
	}}
	body := runGetFullWithHistory(t, stub, history)

	var response struct {
		Status            job.Status      `json:"status"`
		CurrentStage      string          `json:"current_stage"`
		CurrentEventStage string          `json:"current_event_stage"`
		CoreReady         bool            `json:"core_ready"`
		ScriptRun         json.RawMessage `json:"script_run"`
		Script            json.RawMessage `json:"script"`
		Result            json.RawMessage `json:"result"`
	}
	require.NoError(t, json.Unmarshal(body, &response))
	assert.Equal(t, job.StatusRunning, response.Status,
		"CORE_READY is an availability milestone and must not complete the broker job")
	assert.Equal(t, "CORE_READY", response.CurrentStage)
	assert.Equal(t, "artifact.publish", response.CurrentEventStage,
		"the former event-derived stage remains available for existing diagnostics")
	assert.True(t, response.CoreReady)
	assert.JSONEq(t, "null", string(response.Result),
		"the broker result remains null until worker artifact publication is complete")

	var run struct {
		RunID        string          `json:"run_id"`
		Status       string          `json:"status"`
		CurrentStage string          `json:"current_stage"`
		Result       json.RawMessage `json:"result"`
	}
	require.NoError(t, json.Unmarshal(response.ScriptRun, &run))
	assert.Equal(t, "run-core-ready", run.RunID)
	assert.Equal(t, "RUNNING", run.Status)
	assert.Equal(t, "CORE_READY", run.CurrentStage)
	assert.JSONEq(t, `{"text":"Script already available"}`, string(response.Script), "the canonical durable output.text is available while artifacts are pending")
}

func TestGetFull_ProjectsDurableScriptFailureStageAndCode(t *testing.T) {
	stub := &stubServiceForGetFull{
		outID:     "job-render-failure",
		outType:   pushedType,
		outStatus: job.StatusFailed,
		outErr:    "generate job handler: durable run failed: stage=RENDERING_VIDEO code=LOCALIZED_RENDER_FAILED",
	}
	snapshot := &ScriptRunSnapshot{
		RunID: "run-render-failure", Status: "FAILED", CurrentStage: "FAILED",
		FailedStage: "RENDERING_VIDEO", ErrorCode: "LOCALIZED_RENDER_FAILED",
	}
	body := runGetFullWithHistory(t, stub, &stubHistoryReader{scriptRun: snapshot})
	var response struct {
		ScriptRun struct {
			CurrentStage string `json:"current_stage"`
			FailedStage  string `json:"failed_stage"`
			ErrorCode    string `json:"error_code"`
		} `json:"script_run"`
	}
	require.NoError(t, json.Unmarshal(body, &response))
	assert.Equal(t, "FAILED", response.ScriptRun.CurrentStage,
		"the terminal run stage remains distinct from the stage that failed")
	assert.Equal(t, "RENDERING_VIDEO", response.ScriptRun.FailedStage)
	assert.Equal(t, "LOCALIZED_RENDER_FAILED", response.ScriptRun.ErrorCode)
}

// TestGetFull_ProjectsRemoteFinalJobFromRunCheckpoint pins PERFLIVE-13: while
// the Master render is in flight the broker result is still empty, so the
// durable run checkpoint is the only place holding the remote handle. /full
// must project it instead of reporting an empty remote_final_job_id until the
// job completes.
func TestGetFull_ProjectsRemoteFinalJobFromRunCheckpoint(t *testing.T) {
	snapshot := &ScriptRunSnapshot{
		RunID:          "run-final-job",
		Status:         "RUNNING",
		CurrentStage:   "FINAL_JOB",
		Result:         json.RawMessage(`{"remote_final_job":{"job_id":"master-live","status":"RUNNING","timing":{"queue_ms":588000}}}`),
		RemoteFinalJob: json.RawMessage(`{"job_id":"master-live","status":"RUNNING","timing":{"queue_ms":588000}}`),
	}
	stub := &stubServiceForGetFull{
		outID:     "job-final-job-live",
		outType:   pushedType,
		outStatus: job.StatusRunning,
	}
	body := runGetFullWithHistory(t, stub, &stubHistoryReader{scriptRun: snapshot})

	var response struct {
		RemoteFinalJobID     string         `json:"remote_final_job_id"`
		RemoteFinalJobStatus string         `json:"remote_final_job_status"`
		RemoteFinalJobTiming map[string]any `json:"remote_final_job_timing"`
	}
	require.NoError(t, json.Unmarshal(body, &response))
	assert.Equal(t, "master-live", response.RemoteFinalJobID,
		"/full must expose the handle persisted in the run checkpoint, not only the terminal broker result")
	assert.Equal(t, "RUNNING", response.RemoteFinalJobStatus)
	assert.EqualValues(t, 588000, response.RemoteFinalJobTiming["queue_ms"],
		"/full must expose the measured queue phase with the live handle")
}

// TestGetFull_KeepsPublishedDeliveryOverALiveCheckpoint pins the DEMOL-03
// split on the mixed view: the checkpoint still reports the remote handle as
// RUNNING, but the terminal result already carries the outbox delivery
// receipt. /full must not regress drive_publication back to pending.
func TestGetFull_KeepsPublishedDeliveryOverALiveCheckpoint(t *testing.T) {
	snapshot := &ScriptRunSnapshot{
		RunID: "run-1", Status: "RUNNING", CurrentStage: "FINAL_JOB",
		RemoteFinalJob: json.RawMessage(`{"job_id":"master-1","status":"RUNNING"}`),
	}
	result := json.RawMessage(`{
		"items": [{"item_id": "item-1", "result": {
			"remote_final_job": {"job_id": "master-1", "status": "SUCCEEDED", "sha256": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "artifact_size_bytes": 1024},
			"drive_deliveries": {
				"job-1:final_video": {"artifact_id": "job-1:final_video", "kind": "video", "drive_file_id": "drive-video-1", "drive_link": "https://drive/file/video-1", "delivery_status": "completed"}
			}
		}}]
	}`)
	stub := &stubServiceForGetFull{
		outID:     "job-1",
		outType:   pushedType,
		outStatus: job.StatusSucceeded,
		outResult: result,
	}
	body := runGetFullWithHistory(t, stub, &stubHistoryReader{scriptRun: snapshot})

	var response struct {
		RenderStatus        string `json:"render_status"`
		DrivePublication    string `json:"drive_publication"`
		DriveFileID         string `json:"drive_file_id"`
		FinalVideoDelivered bool   `json:"final_video_delivered"`
	}
	require.NoError(t, json.Unmarshal(body, &response))
	assert.Equal(t, "rendered", response.RenderStatus)
	assert.Equal(t, "published", response.DrivePublication,
		"a live checkpoint must not overwrite the outbox-confirmed delivery")
	assert.Equal(t, "drive-video-1", response.DriveFileID)
	assert.True(t, response.FinalVideoDelivered)
}

// TestGetFull_TimingNullWithoutReport pins the shape-stability contract: the
// `timing` key is always present on /full (null when no history reader or no
// report exists) so polling clients never see a missing field.
func TestGetFull_TimingNullWithoutReport(t *testing.T) {
	stub := &stubServiceForGetFull{
		outID:     "job-timing-diag-2",
		outType:   pushedType,
		outStatus: job.StatusRunning,
	}

	// No history reader → timing must be null (not absent).
	gin.SetMode(gin.TestMode)
	h := NewJobsHandler(stub, nil, zap.NewNop())
	router := gin.New()
	rg := router.Group("/jobs")
	h.RegisterRoutes(rg)
	rec := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodGet, "/jobs/"+stub.outID+"/full", nil)
	router.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	var envelope struct {
		Timing *kernobs.TimingSummary `json:"timing"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &envelope))
	assert.Nil(t, envelope.Timing, "timing must be null when no run report is available")
	assert.Contains(t, rec.Body.String(), `"timing":null`, "timing key must serialize as null")
}

// TestGetFull_BackwardCompat_ExistingFieldsPreserved locks the
// pre-existing fields stay untouched by the contract pin. If a future
// refactor drops current_step / events / result / retryable / job,
// this test surfaces the regression.
func TestGetFull_BackwardCompat_ExistingFieldsPreserved(t *testing.T) {
	const wantErr = "regression-shape-test: error message"
	stub := &stubServiceForGetFull{
		outID:     "job-regression-5",
		outType:   pushedType,
		outStatus: job.StatusFailed,
		outErr:    wantErr,
		eventsList: []job.Event{
			{ID: "evt-1", JobID: "job-regression-5", Type: "started", Message: "begin"},
		},
	}
	env, body, code := runGetFull(t, stub)
	require.Equal(t, http.StatusOK, code)

	// Pre-existing fields preserved.
	assert.Equal(t, "job-regression-5", env.ID, "id preserved")
	assert.Equal(t, pushedType, env.Type, "type preserved")
	assert.Equal(t, job.StatusFailed, env.Status, "status preserved")
	assert.Equal(t, job.StatusFailed, env.CurrentStep,
		"current_step preserved (must mirror j.Status pre-PR contract)")
	require.Len(t, env.Events, 1, "events slice preserved")
	assert.Equal(t, "evt-1", env.Events[0].ID, "events content preserved")
	require.NotNil(t, env.Job, "embedded `job` envelope preserved")
	assert.Equal(t, "job-regression-5", env.Job.ID, "embedded job.id preserved")

	// AND: top-level error is now also present (PR-ERROR-SURFACING).
	assert.Equal(t, wantErr, env.Error, "top-level error ALSO present (PR-ERROR-SURFACING)")
	assert.Contains(t, string(body), "regression-shape-test",
		"raw body MUST contain the canonical regression marker for reader-skim verification")
}
