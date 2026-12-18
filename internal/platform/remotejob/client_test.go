package remotejob

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// The Master reports one row per destination. Without it a multi-channel job
// can only be summarised as "delivery succeeded", which hides the channel that
// is blocked while another published.
func TestResultCarriesPerDestinationDeliveries(t *testing.T) {
	var state jobEnvelope
	raw := `{"job_id":"master-job-1","status":"SUCCEEDED","artifact_url":"https://cdn/final.mp4","deliveries":[` +
		`{"delivery_id":"del_a","destination_id":"extdst_storie","status":"SUCCEEDED","remote_id":"yt_a","remote_url":"https://youtu.be/yt_a","attempt_count":1,"max_attempts":3,"completed_at":"2026-12-06T10:01:00Z"},` +
		`{"delivery_id":"del_b","destination_id":"extdst_documentari","status":"BLOCKED_AUTH","attempt_count":3,"max_attempts":3,"error_code":"blocked_auth","error_message":"channel disconnected"}]}`
	if err := json.Unmarshal([]byte(raw), &state); err != nil {
		t.Fatal(err)
	}
	result := resultFrom("master-job-1", state)
	if len(result.Deliveries) != 2 {
		t.Fatalf("deliveries = %+v, want one entry per destination", result.Deliveries)
	}
	first := result.Deliveries[0]
	if first.DestinationID != "extdst_storie" || first.Status != "SUCCEEDED" || first.RemoteURL != "https://youtu.be/yt_a" {
		t.Fatalf("published delivery = %+v", first)
	}
	second := result.Deliveries[1]
	if second.Status != "BLOCKED_AUTH" || second.ErrorCode != "blocked_auth" || second.ErrorMessage != "channel disconnected" {
		t.Fatalf("blocked delivery = %+v", second)
	}
	if second.MaxAttempts != 3 || second.AttemptCount != 3 {
		t.Fatalf("retry state lost: %+v", second)
	}
}

// A Master that wraps the job in a `job` object keeps the deliveries in the
// inner document; an older one exposes them at the top level. Both are read.
func TestResultReadsDeliveriesFromNestedAndOuterEnvelopes(t *testing.T) {
	nested := `{"job":{"job_id":"m","status":"SUCCEEDED","deliveries":[{"destination_id":"extdst_nested","status":"SUCCEEDED"}]}}`
	var inner jobEnvelope
	if err := json.Unmarshal([]byte(nested), &inner); err != nil {
		t.Fatal(err)
	}
	if got := resultFrom("m", unwrap(inner)); len(got.Deliveries) != 1 || got.Deliveries[0].DestinationID != "extdst_nested" {
		t.Fatalf("nested deliveries = %+v", got.Deliveries)
	}

	outer := `{"job":{"job_id":"m","status":"SUCCEEDED"},"deliveries":[{"destination_id":"extdst_outer","status":"PENDING"}]}`
	var wrapped jobEnvelope
	if err := json.Unmarshal([]byte(outer), &wrapped); err != nil {
		t.Fatal(err)
	}
	if got := resultFrom("m", unwrap(wrapped)); len(got.Deliveries) != 1 || got.Deliveries[0].DestinationID != "extdst_outer" {
		t.Fatalf("outer deliveries = %+v", got.Deliveries)
	}
}

func TestResultWithoutDeliveriesKeepsTheLegacyAggregate(t *testing.T) {
	result := resultFrom("m", jobEnvelope{Status: "SUCCEEDED", DeliveryStatus: "SUCCEEDED"})
	if result.Deliveries != nil {
		t.Fatalf("deliveries = %+v, want none from an older Master", result.Deliveries)
	}
	if result.DeliveryStatus != "SUCCEEDED" {
		t.Fatalf("legacy delivery status = %q", result.DeliveryStatus)
	}
}

// masterStub is the smallest Master double the phase tests need: it counts the
// PREPARE/FINALIZE calls and answers status reads from a script.
func masterStub(t *testing.T, statuses ...string) (*httptest.Server, *int, *int, *int) {
	t.Helper()
	prepares, finalizes, polls := 0, 0, 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/jobs/pre":
			prepares++
			w.WriteHeader(http.StatusAccepted)
			_, _ = w.Write([]byte(`{"job_id":"master-job-1"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/jobs/master-job-1/finalize":
			finalizes++
			w.WriteHeader(http.StatusAccepted)
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/jobs/master-job-1":
			status := "RUNNING"
			if polls < len(statuses) {
				status = statuses[polls]
			}
			polls++
			if status == "FAILED" {
				_, _ = w.Write([]byte(`{"job_id":"master-job-1","status":"FAILED","error":"render exploded"}`))
				return
			}
			_, _ = w.Write([]byte(`{"job_id":"master-job-1","status":"` + status + `"}`))
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	return server, &prepares, &finalizes, &polls
}

// TestSplitPhasesAttachWithoutResubmitting pins the split itself: PREPARE once,
// FINALIZE once, and then the poll phase can run any number of times against
// the SAME Master job. That is what makes the wait hand-off-able — a second
// PREPARE would create a second render.
func TestSplitPhasesAttachWithoutResubmitting(t *testing.T) {
	server, prepares, finalizes, polls := masterStub(t, "RUNNING", "RUNNING", "SUCCEEDED")
	defer server.Close()
	client := New(server.URL, "test-token")
	client.PollInterval = time.Millisecond
	client.PollTimeout = time.Second

	jobID, err := client.Prepare(context.Background(), map[string]any{"job_type": "scene.composite.v1"})
	if err != nil {
		t.Fatalf("Prepare: %v", err)
	}
	if jobID != "master-job-1" {
		t.Fatalf("Prepare job id = %q", jobID)
	}
	if err := client.Finalize(context.Background(), jobID, map[string]any{"runtime_assets": []any{}}); err != nil {
		t.Fatalf("Finalize: %v", err)
	}

	// One poll: the render is still running, and the caller keeps the handle.
	pending, err := client.Poll(context.Background(), jobID)
	if !errors.Is(err, ErrRemotePending) {
		t.Fatalf("Poll on a running job = %v, want ErrRemotePending", err)
	}
	if pending.JobID != jobID || pending.Status != "RUNNING" {
		t.Fatalf("pending result = %#v, want the job handle and the raw status", pending)
	}

	// Attach resumes the poll with no second submission.
	got, err := client.Attach(context.Background(), jobID, 5*time.Second)
	if err != nil {
		t.Fatalf("Attach: %v", err)
	}
	if got.Status != "SUCCEEDED" {
		t.Fatalf("Attach result = %#v", got)
	}
	if *prepares != 1 || *finalizes != 1 {
		t.Fatalf("PREPARE=%d FINALIZE=%d, want exactly one submission", *prepares, *finalizes)
	}
	if *polls < 3 {
		t.Fatalf("GET=%d, want the poll phase to have run every time", *polls)
	}
}

// TestAttachBudgetYieldsTheJobHandle pins the yield contract: a bounded attach
// returns the job handle and ErrRemotePending instead of throwing the handle
// away in a failure, and it returns when the budget expires rather than holding
// the caller's worker for the client's full poll timeout.
func TestAttachBudgetYieldsTheJobHandle(t *testing.T) {
	server, _, _, _ := masterStub(t, "RUNNING")
	defer server.Close()
	client := New(server.URL, "test-token")
	client.PollInterval = time.Millisecond
	client.PollTimeout = time.Hour

	started := time.Now()
	result, err := client.Attach(context.Background(), "master-job-1", 40*time.Millisecond)
	elapsed := time.Since(started)
	if !errors.Is(err, ErrRemotePending) {
		t.Fatalf("bounded Attach = %v, want ErrRemotePending", err)
	}
	if result.JobID != "master-job-1" || result.Status != "RUNNING" {
		t.Fatalf("yielded result = %#v, want the job handle preserved", result)
	}
	if elapsed > 5*time.Second {
		t.Fatalf("bounded Attach held the caller for %s, want about the 40ms budget", elapsed)
	}
}

// TestAttachQueueBudgetYieldsAJobThatNeverStarts pins the r9 failure mode: a
// job the Master never leases cannot finish, so a bounded wait must hand the
// handle back when the QUEUE budget expires instead of spending the whole
// render budget on it. The job id survives, so the next attempt resumes the
// same Master job rather than creating a second render.
func TestAttachQueueBudgetYieldsAJobThatNeverStarts(t *testing.T) {
	server, _, _, _ := masterStub(t, "PENDING")
	defer server.Close()
	client := New(server.URL, "test-token")
	client.PollInterval = time.Millisecond
	client.PollTimeout = time.Hour
	client.QueueTimeout = 40 * time.Millisecond

	started := time.Now()
	result, err := client.Attach(context.Background(), "master-job-1", 30*time.Second)
	elapsed := time.Since(started)
	if !errors.Is(err, ErrRemotePending) {
		t.Fatalf("queue-bounded Attach = %v, want ErrRemotePending", err)
	}
	if !strings.Contains(err.Error(), "queue budget") {
		t.Fatalf("error %q does not identify the queue budget", err)
	}
	if result.JobID != "master-job-1" {
		t.Fatalf("yielded result = %#v, want the job handle preserved", result)
	}
	if elapsed > 5*time.Second {
		t.Fatalf("queue-bounded Attach held the caller for %s, want about the 40ms queue budget", elapsed)
	}
}

// TestAttachQueueBudgetDoesNotCutAStartedRender pins the other half: once the
// Master reports started_at, the queue rule must not fire, even with a tiny
// budget. A started render is exactly the wait the long attach budget exists
// for.
func TestAttachQueueBudgetDoesNotCutAStartedRender(t *testing.T) {
	startedAt := time.Now().UTC().Add(-time.Second).Format(time.RFC3339Nano)
	polls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		polls++
		if polls < 3 {
			_, _ = w.Write([]byte(`{"job_id":"master-job-1","status":"RUNNING","started_at":"` + startedAt + `"}`))
			return
		}
		_, _ = w.Write([]byte(`{"job_id":"master-job-1","status":"SUCCEEDED","artifact_url":"http://master/final.mp4","started_at":"` + startedAt + `"}`))
	}))
	defer server.Close()
	client := New(server.URL, "test-token")
	client.PollInterval = time.Millisecond
	client.PollTimeout = 5 * time.Second
	client.QueueTimeout = time.Nanosecond

	got, err := client.Attach(context.Background(), "master-job-1", 5*time.Second)
	if err != nil {
		t.Fatalf("Attach on a started render: %v", err)
	}
	if got.Status != "SUCCEEDED" {
		t.Fatalf("Attach result = %#v, want the completed render", got)
	}
}

// prefetchStub answers the first `prefetchPolls` status reads with a job that
// has a start time and is still in the Master's prefetch phase, then SUCCEEDED.
// The timestamps are old on purpose: a resume must not measure the prefetch
// phase from the job's creation time.
func prefetchStub(t *testing.T, prefetchPolls int) *httptest.Server {
	t.Helper()
	created := time.Now().UTC().Add(-45 * time.Minute).Format(time.RFC3339Nano)
	startedAt := time.Now().UTC().Add(-44 * time.Minute).Format(time.RFC3339Nano)
	polls := 0
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		polls++
		if polls <= prefetchPolls {
			_, _ = w.Write([]byte(`{"job_id":"master-job-1","status":"RUNNING","started_at":"` + startedAt + `","created_at":"` + created + `","dispatch_status":"prefetch_queued"}`))
			return
		}
		_, _ = w.Write([]byte(`{"job_id":"master-job-1","status":"SUCCEEDED","artifact_url":"https://master/final.mp4","started_at":"` + startedAt + `","created_at":"` + created + `"}`))
	}))
}

// TestBoundedWaitYieldsWhileTheMasterStillPrefetches pins the r9 half of the
// queue rule for a job that HAS a start time: a bounded wait hands the handle
// back at the queue budget instead of holding the worker while the Master is
// still prefetching.
func TestBoundedWaitYieldsWhileTheMasterStillPrefetches(t *testing.T) {
	server := prefetchStub(t, 1_000)
	defer server.Close()
	client := New(server.URL, "test-token")
	client.PollInterval = time.Millisecond
	client.PollTimeout = time.Hour
	client.QueueTimeout = 20 * time.Millisecond

	started := time.Now()
	result, err := client.Attach(context.Background(), "master-job-1", 5*time.Second)
	if !errors.Is(err, ErrRemotePending) {
		t.Fatalf("bounded Attach on a prefetching job = %v, want ErrRemotePending", err)
	}
	if !strings.Contains(err.Error(), "queue budget") {
		t.Fatalf("error %q does not identify the queue budget", err)
	}
	if result.JobID != "master-job-1" {
		t.Fatalf("yielded result = %#v, want the job handle preserved", result)
	}
	if elapsed := time.Since(started); elapsed > 5*time.Second {
		t.Fatalf("bounded Attach held the caller for %s, want about the 20ms queue budget", elapsed)
	}
}

// TestResumeWaitOutlastsThePrefetchPhase pins the 2026-12-08 r4w failure: the
// resume wait (budget 0) must NOT re-apply the queue budget. The job carries an
// old created_at and is still prefetching, which is exactly the state that made
// every retry yield in under a second and spend the run's three attempts in
// ~20 s. The resume has to wait the prefetch out and reach the render's real
// outcome.
func TestResumeWaitOutlastsThePrefetchPhase(t *testing.T) {
	server := prefetchStub(t, 3)
	defer server.Close()
	client := New(server.URL, "test-token")
	client.PollInterval = time.Millisecond
	client.PollTimeout = 5 * time.Second
	client.QueueTimeout = time.Nanosecond

	got, err := client.Attach(context.Background(), "master-job-1", 0)
	if err != nil {
		t.Fatalf("resume Attach on a prefetching job = %v, want it to wait the prefetch out", err)
	}
	if got.Status != "SUCCEEDED" {
		t.Fatalf("resume Attach result = %#v, want the completed render", got)
	}
}

func TestPollWaitsForVerifiedDriveDelivery(t *testing.T) {
	polls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		polls++
		if polls == 1 {
			_, _ = w.Write([]byte(`{"job_id":"master-job-1","status":"SUCCEEDED","delivery_status":"RUNNING","artifact_url":"https://master/artifact","sha256":"` + strings.Repeat("a", 64) + `"}`))
			return
		}
		_, _ = w.Write([]byte(`{"job_id":"master-job-1","status":"SUCCEEDED","delivery_status":"SUCCEEDED","artifact_url":"https://drive.google.com/file/d/file-123/view","drive_file_id":"file-123","artifact_size_bytes":1234,"sha256":"` + strings.Repeat("a", 64) + `"}`))
	}))
	defer server.Close()
	client := New(server.URL, "test-token")
	first, err := client.Poll(context.Background(), "master-job-1")
	if !errors.Is(err, ErrRemotePending) || first.DeliveryStatus != "RUNNING" {
		t.Fatalf("first poll = %#v, %v; want pending delivery", first, err)
	}
	final, err := client.Poll(context.Background(), "master-job-1")
	if err != nil {
		t.Fatalf("final poll: %v", err)
	}
	if final.DeliveryStatus != "SUCCEEDED" || final.DriveFileID != "file-123" || final.ArtifactSizeBytes != 1234 || final.ArtifactURL != "https://drive.google.com/file/d/file-123/view" {
		t.Fatalf("final Drive receipt = %#v", final)
	}
}

// TestPollRenderDoesNotWaitForTheDelivery pins the optional contract: the
// Master reports SUCCEEDED as soon as the artifact exists and keeps uploading
// it afterwards, so a run that does not depend on the copy must be able to take
// the artifact and leave. The blocking Poll is unchanged.
func TestPollRenderDoesNotWaitForTheDelivery(t *testing.T) {
	polls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		polls++
		_, _ = w.Write([]byte(`{"job_id":"master-job-1","status":"SUCCEEDED","delivery_status":"RUNNING","artifact_url":"https://master/artifact","artifact_size_bytes":99,"sha256":"` + strings.Repeat("a", 64) + `"}`))
	}))
	defer server.Close()
	client := New(server.URL, "test-token")
	client.PollInterval = time.Millisecond

	render, err := client.PollRender(context.Background(), "master-job-1")
	if err != nil {
		t.Fatalf("PollRender on a rendered job with a pending delivery: %v", err)
	}
	if render.Status != "SUCCEEDED" || render.DeliveryStatus != "RUNNING" || render.DriveFileID != "" {
		t.Fatalf("render receipt = %#v, want the rendered composite and no Drive identity yet", render)
	}

	polls = 0
	blocking, err := client.Poll(context.Background(), "master-job-1")
	if !errors.Is(err, ErrRemotePending) || blocking.DeliveryStatus != "RUNNING" {
		t.Fatalf("blocking poll = %#v, %v; want the historical wait", blocking, err)
	}
}

// TestPollSeparatesTerminalFailureFromPending pins that a dead job is NOT
// reported as "still running": the two decisions need different handling, and
// only one of them is worth retrying.
func TestPollSeparatesTerminalFailureFromPending(t *testing.T) {
	server, _, _, _ := masterStub(t, "FAILED")
	defer server.Close()
	client := New(server.URL, "test-token")
	client.PollInterval = time.Millisecond

	result, err := client.Poll(context.Background(), "master-job-1")
	if err == nil {
		t.Fatal("Poll on a failed job returned no error")
	}
	if errors.Is(err, ErrRemotePending) {
		t.Fatalf("Poll on a failed job reported pending: %v", err)
	}
	if result.Status != "FAILED" || !strings.Contains(err.Error(), "render exploded") {
		t.Fatalf("result = %#v err = %v, want the terminal failure and its reason", result, err)
	}
}

func TestAttachRetriesTransientMasterPollFailure(t *testing.T) {
	polls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/v1/jobs/master-job-1" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
			return
		}
		polls++
		if polls == 1 {
			http.Error(w, `{"error":"temporary gateway failure"}`, http.StatusBadGateway)
			return
		}
		_, _ = w.Write([]byte(`{"job_id":"master-job-1","status":"SUCCEEDED"}`))
	}))
	defer server.Close()

	client := New(server.URL, "test-token")
	client.PollInterval = 20 * time.Millisecond
	client.PollTimeout = time.Second

	result, err := client.Attach(context.Background(), "master-job-1", time.Second)
	if err != nil {
		t.Fatalf("Attach after transient 502 = %v", err)
	}
	if result.Status != "SUCCEEDED" {
		t.Fatalf("Attach status = %q, want SUCCEEDED", result.Status)
	}
	if polls != 2 {
		t.Fatalf("poll requests = %d, want 2 (one transient 502, one successful poll)", polls)
	}
}

// TestAttachDecomposesQueueExecutionAndPollLag pins the phase decomposition the
// remote-final-job stage relies on: the Master's created_at/started_at/
// completed_at produce queue and execution, while the attach loop reports its
// own poll count and poll lag. Missing boundaries stay zero, never negative.
func TestAttachDecomposesQueueExecutionAndPollLag(t *testing.T) {
	now := time.Now().UTC()
	created := now.Add(-120 * time.Second).Format(time.RFC3339Nano)
	startedAt := now.Add(-100 * time.Second).Format(time.RFC3339Nano)
	completedAt := now.Add(-2 * time.Second).Format(time.RFC3339Nano)
	polls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/v1/jobs/master-job-1" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
			return
		}
		polls++
		switch polls {
		case 1:
			_, _ = w.Write([]byte(`{"job_id":"master-job-1","status":"QUEUED","created_at":"` + created + `"}`))
		case 2:
			_, _ = w.Write([]byte(`{"job_id":"master-job-1","status":"RUNNING","created_at":"` + created + `","started_at":"` + startedAt + `"}`))
		default:
			_, _ = w.Write([]byte(`{"job_id":"master-job-1","status":"SUCCEEDED","artifact_url":"http://master/final.mp4","created_at":"` + created + `","started_at":"` + startedAt + `","completed_at":"` + completedAt + `"}`))
		}
	}))
	defer server.Close()
	client := New(server.URL, "test-token")
	client.PollInterval = time.Millisecond
	client.PollTimeout = 5 * time.Second

	got, err := client.Attach(context.Background(), "master-job-1", 5*time.Second)
	if err != nil {
		t.Fatalf("Attach: %v", err)
	}
	if got.Status != "SUCCEEDED" {
		t.Fatalf("Attach result = %#v", got)
	}
	if got.Timing.QueueWait != 20*time.Second {
		t.Fatalf("queue wait = %s, want 20s (created_at → started_at)", got.Timing.QueueWait)
	}
	if got.Timing.Execution != 98*time.Second {
		t.Fatalf("execution = %s, want 98s (started_at → completed_at)", got.Timing.Execution)
	}
	if got.Timing.Polls != 3 {
		t.Fatalf("polls = %d, want 3", got.Timing.Polls)
	}
	if got.Timing.Wait <= 0 {
		t.Fatalf("wait = %s, want the attach wall", got.Timing.Wait)
	}
	if got.Timing.PollLag < time.Second {
		t.Fatalf("poll lag = %s, want the observed completion delay", got.Timing.PollLag)
	}
	if got.Timing.CreatedAt.IsZero() || !got.Timing.CreatedAt.Before(got.Timing.StartedAt) {
		t.Fatalf("Master boundaries were not parsed: created=%s started=%s", got.Timing.CreatedAt, got.Timing.StartedAt)
	}
}

// TestTimingWithoutMasterBoundariesStaysZero pins the fallback: a Master that
// exposes only a status cannot produce a phase, and an unstarted phase must not
// turn into a negative duration.
func TestTimingWithoutMasterBoundariesStaysZero(t *testing.T) {
	server, _, _, _ := masterStub(t, "SUCCEEDED")
	defer server.Close()
	client := New(server.URL, "test-token")
	client.PollInterval = time.Millisecond
	client.PollTimeout = time.Second
	got, err := client.Attach(context.Background(), "master-job-1", time.Second)
	if err != nil {
		t.Fatalf("Attach: %v", err)
	}
	if got.Timing.QueueWait != 0 || got.Timing.Execution != 0 || got.Timing.PollLag != 0 {
		t.Fatalf("timing = %#v, want zero phases when the Master reports none", got.Timing)
	}
	if got.Timing.Polls != 1 {
		t.Fatalf("polls = %d, want 1", got.Timing.Polls)
	}
}

func TestSubmitPerformsCompleteMasterHandoff(t *testing.T) {
	prepares, finalizes, gets := 0, 0, 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/jobs/pre":
			prepares++
			var payload map[string]any
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				t.Errorf("decode PREPARE payload: %v", err)
			}
			if payload["job_type"] != "scene.composite.v1" || payload["scenes"] == nil {
				t.Errorf("PREPARE payload = %#v, want scene plan", payload)
			}
			w.WriteHeader(http.StatusAccepted)
			_, _ = w.Write([]byte(`{"job_id":"master-job-1"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/jobs/master-job-1/finalize":
			finalizes++
			var payload map[string]any
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				t.Errorf("decode FINALIZE payload: %v", err)
			}
			if payload["runtime_assets"] == nil || payload["overlays"] == nil {
				t.Errorf("FINALIZE payload is missing runtime assets or overlays: %#v", payload)
			}
			w.WriteHeader(http.StatusAccepted)
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/jobs/master-job-1":
			gets++
			_, _ = w.Write([]byte(`{"job_id":"master-job-1","status":"SUCCEEDED"}`))
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client := New(server.URL, "test-token")
	client.PollInterval = time.Millisecond
	client.PollTimeout = time.Second
	got, err := client.Submit(context.Background(),
		map[string]any{"job_type": "scene.composite.v1", "scenes": []any{map[string]any{"stock": map[string]any{"drive_file_id": "stock-drive"}}}},
		map[string]any{"runtime_assets": []any{map[string]any{"role": "final_audio"}}, "overlays": []any{}},
	)
	if err != nil {
		t.Fatalf("Submit: %v", err)
	}
	if got.JobID != "master-job-1" || got.Status != "SUCCEEDED" {
		t.Fatalf("Submit result = %#v", got)
	}
	if prepares != 1 || finalizes != 1 || gets == 0 {
		t.Fatalf("request counts: PREPARE=%d FINALIZE=%d GET=%d, want one complete handoff and at least one poll", prepares, finalizes, gets)
	}
}

func TestPollReadsFlatMasterArtifactFields(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/v1/jobs/master-job-1" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`{"job_id":"master-job-1","status":"SUCCEEDED","artifact_url":"http://master/artifacts/final.mp4","sha256":"deadbeef"}`))
	}))
	defer server.Close()

	got, err := New(server.URL, "test-token").Poll(context.Background(), "master-job-1")
	if err != nil {
		t.Fatalf("Poll: %v", err)
	}
	if got.ArtifactURL != "http://master/artifacts/final.mp4" || got.SHA256 != "deadbeef" {
		t.Fatalf("Poll receipt = %#v, want the flat artifact URL and checksum", got)
	}
}

// TestWorkerTimingIsRelayed pins the worker-side split: the Master relays the
// worker's own phases verbatim, so a render's execution time can be attributed
// to download/decode/compose/encode/mux/upload instead of staying one number.
func TestWorkerTimingIsRelayed(t *testing.T) {
	body := `{
  "job_id": "job_worker_1",
  "status": "SUCCEEDED",
  "worker_id": "velox-worker-523925eb",
  "artifact_url": "https://objectstore/final.mp4",
  "sha256": "abc",
  "created_at": "2026-11-01T08:00:00Z",
  "started_at": "2026-11-01T08:00:30Z",
  "completed_at": "2026-11-01T08:05:00Z",
  "worker_timing": {
    "leased_at": "2026-11-01T08:00:30Z",
    "started_at": "2026-11-01T08:00:32Z",
    "finished_at": "2026-11-01T08:04:59Z",
    "download_ms": 1200,
    "decode_ms": 3400,
    "compose_ms": 182000,
    "encode_ms": 96000,
    "mux_ms": 900,
    "upload_ms": 14800,
    "frames": 6550,
    "encode_fps": 68.2
  }
}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(body))
	}))
	defer server.Close()
	client := New(server.URL, "test-token")
	got, err := client.Poll(context.Background(), "job_worker_1")
	if err != nil {
		t.Fatalf("Poll: %v", err)
	}
	if got.Timing.Worker.Compose != 182*time.Second || got.Timing.Worker.Encode != 96*time.Second {
		t.Fatalf("worker phases = %#v, want compose 182s encode 96s", got.Timing.Worker)
	}
	if got.Timing.Worker.Upload != 14800*time.Millisecond || got.Timing.Worker.Decode != 3400*time.Millisecond {
		t.Fatalf("worker transfer phases = %#v", got.Timing.Worker)
	}
	if got.Timing.Worker.Frames != 6550 || got.Timing.Worker.EncodeFPS != 68.2 {
		t.Fatalf("worker frames = %d fps = %v", got.Timing.Worker.Frames, got.Timing.Worker.EncodeFPS)
	}
	if !got.Timing.Worker.StartedAt.Equal(time.Date(2026, 11, 1, 8, 0, 32, 0, time.UTC)) {
		t.Fatalf("worker started_at = %s", got.Timing.Worker.StartedAt)
	}
}

// TestWorkerTimingSurvivesTheJobWrapper pins the older-Master shape: the status
// object is nested while worker_timing stays at the top level. Dropping it there
// would silently lose the only worker-side telemetry.
func TestWorkerTimingSurvivesTheJobWrapper(t *testing.T) {
	body := `{
  "job": {"job_id": "job_wrapped", "status": "SUCCEEDED"},
  "worker_timing": {"encode_ms": 4200, "frames": 120}
}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(body))
	}))
	defer server.Close()
	client := New(server.URL, "test-token")
	got, err := client.Poll(context.Background(), "job_wrapped")
	if err != nil {
		t.Fatalf("Poll: %v", err)
	}
	if got.Timing.Worker.Encode != 4200*time.Millisecond || got.Timing.Worker.Frames != 120 {
		t.Fatalf("worker timing = %#v, want the top-level block kept", got.Timing.Worker)
	}
}

// TestMalformedWorkerTimingStaysUnknown pins the observability contract: a
// garbled or negative worker report is "not reported", never an error and never
// a negative duration that would corrupt the total.
func TestMalformedWorkerTimingStaysUnknown(t *testing.T) {
	cases := []string{
		`{"status":"SUCCEEDED","worker_timing":"nope"}`,
		`{"status":"SUCCEEDED","worker_timing":{"encode_ms":-5000,"upload_ms":-1}}`,
	}
	for _, body := range cases {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(body))
		}))
		client := New(server.URL, "test-token")
		got, err := client.Poll(context.Background(), "job_bad")
		server.Close()
		if err != nil {
			t.Fatalf("Poll(%s): %v", body, err)
		}
		if got.Timing.Worker.Encode < 0 || got.Timing.Worker.Upload < 0 || got.Timing.Worker.EncodeReported || got.Timing.Worker.UploadReported {
			t.Fatalf("worker timing(%s) = %#v, want no negative phase", body, got.Timing.Worker)
		}
	}
}

func TestWorkerTimingKeepsNullDistinctFromMeasuredZero(t *testing.T) {
	body := `{"status":"SUCCEEDED","worker_timing":{"started_at":"2026-11-01T08:00:00Z","download_ms":null,"decode_ms":0,"frames":null}}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(body)) }))
	defer server.Close()
	got, err := New(server.URL, "test-token").Poll(context.Background(), "job-null-timing")
	if err != nil {
		t.Fatal(err)
	}
	worker := got.Timing.Worker
	if worker.DownloadReported || !worker.DecodeReported || worker.Decode != 0 || worker.FramesReported {
		t.Fatalf("worker timing lost null-versus-zero evidence: %+v", worker)
	}
}

// TestBoundPollGapCapsTheStartedWait pins the poll_lag ceiling: r75 measured
// 1,93 s over 11 polls at a 3 s interval, all of it after the Master had
// already started the render. A queued job cannot finish, so its long gap costs
// nothing and is kept; a started one is observed at least once per second.
func TestBoundPollGapCapsTheStartedWait(t *testing.T) {
	started := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	if got := boundPollGap(3*time.Second, started); got != startedPollInterval {
		t.Fatalf("started gap = %v, want the %v ceiling", got, startedPollInterval)
	}
	if got := boundPollGap(3*time.Second, time.Time{}); got != 3*time.Second {
		t.Fatalf("queued gap = %v, want the configured interval kept", got)
	}
	if got := boundPollGap(250*time.Millisecond, started); got != 250*time.Millisecond {
		t.Fatalf("a faster configured interval was widened to %v", got)
	}
}

// TestPollClassifiesMissingJobAsGone pins the VeloxEditiingg #47 fixture:
// polling a 404 identity must yield the typed JobGoneError — terminal for that
// id, distinct from a stale lease and from a transient Master failure — so no
// consumer can bury the answer in prose parsing.
func TestPollClassifiesMissingJobAsGone(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "job not found", http.StatusNotFound)
	}))
	defer server.Close()
	client := New(server.URL, "test-token")
	client.PollInterval = time.Millisecond

	_, err := client.Poll(context.Background(), "reaped-job")
	var gone *JobGoneError
	if !errors.As(err, &gone) || gone.JobID != "reaped-job" {
		t.Fatalf("poll 404 error = %v, want JobGoneError naming the identity", err)
	}
	if !errors.Is(err, ErrRemoteJobGone) {
		t.Fatalf("poll 404 must unwrap to ErrRemoteJobGone: %v", err)
	}
	if errors.Is(err, ErrRemoteTransient) {
		t.Fatalf("a missing job must never classify as transient: %v", err)
	}
	if errors.Is(err, ErrRemotePending) {
		t.Fatalf("a missing job must never classify as pending: %v", err)
	}

	// A 5xx on the same endpoint stays transient: the job may still exist.
	flaky := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "overloaded", http.StatusServiceUnavailable)
	}))
	defer flaky.Close()
	transient := New(flaky.URL, "test-token")
	transient.PollInterval = time.Millisecond
	if _, err := transient.Poll(context.Background(), "master-job-1"); !errors.Is(err, ErrRemoteTransient) {
		t.Fatalf("poll 503 error = %v, want ErrRemoteTransient", err)
	}
}
