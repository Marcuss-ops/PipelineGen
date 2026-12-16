package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	capjobregistry "github.com/Marcuss-ops/PipelineGen/internal/capabilities/jobregistry"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/remote"
	job "github.com/Marcuss-ops/PipelineGen/internal/kernel/job"
	kernobs "github.com/Marcuss-ops/PipelineGen/internal/kernel/observability"
	instaeditcalendar "github.com/Marcuss-ops/PipelineGen/internal/platform/instaeditcalendar"
	"go.uber.org/zap"
)

type failingProgressBroker struct {
	*mockCancelBroker
	err error
}

func (b *failingProgressBroker) SetProgress(context.Context, string, int, string) error {
	return b.err
}

func TestWorkerProgressCalendarReportsIndependentlyAndIncludesSnapshot(t *testing.T) {
	received := make(chan instaeditcalendar.Progress, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/agent/calendar/events/by-job/job-progress":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"event_key":"event-progress"}`))
		case "/api/v1/agent/calendar/events/event-progress/progress":
			var update instaeditcalendar.Progress
			if err := json.NewDecoder(r.Body).Decode(&update); err != nil {
				t.Errorf("decode Calendar progress: %v", err)
			}
			received <- update
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"ok":true}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client, err := instaeditcalendar.NewClient(server.URL, "test-key")
	if err != nil {
		t.Fatal(err)
	}
	reporter, err := instaeditcalendar.NewReporter(client, t.TempDir(), time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	worker := &Worker{
		id: "worker-calendar", repo: &failingProgressBroker{
			mockCancelBroker: newMockCancelBroker(), err: errors.New("broker unavailable"),
		},
		calendarReporter: reporter, log: zap.NewNop(),
	}

	ctx, cancel := context.WithCancel(context.Background())
	reporterDone := make(chan struct{})
	go func() {
		defer close(reporterDone)
		_ = reporter.Run(ctx)
	}()
	defer func() {
		cancel()
		<-reporterDone
	}()

	phase := "RENDERING: render (RenderingGen → Chronon): completed"
	worker.reportJobProgress(context.Background(), &job.Job{ID: "job-progress", Type: job.TypeScriptGenerate}, 87, phase)

	var update instaeditcalendar.Progress
	select {
	case update = <-received:
	case <-time.After(2 * time.Second):
		t.Fatal("Calendar did not receive progress while the broker progress write failed")
	}
	if update.Kind != job.TypeScriptGenerate || update.Status != "RUNNING" {
		t.Fatalf("Calendar kind/status = %q/%q, want %q/RUNNING", update.Kind, update.Status, job.TypeScriptGenerate)
	}
	if update.Phase != phase || update.Progress == nil || *update.Progress != 87 {
		t.Fatalf("Calendar phase/progress = %q/%v, want %q/87", update.Phase, update.Progress, phase)
	}
	if update.Snapshot["job_id"] != "job-progress" || update.Snapshot["worker_id"] != "worker-calendar" || update.Snapshot["phase"] != phase {
		t.Fatalf("Calendar snapshot lacks workflow context: %#v", update.Snapshot)
	}
	if got := update.Snapshot["progress"]; got != float64(87) {
		t.Fatalf("snapshot progress = %#v, want 87", got)
	}
}

func TestExtractStagedArtifacts_HappyPath(t *testing.T) {
	// FASE 1 close-out: the happy-path fixture now sets Path on
	// every Required artefact so manifest.Validate() (gated inline
	// in extractStagedArtifacts per FASE 1 spec "the Required-empty-
	// path case → bloccare SUCCEEDED") accepts the manifest and
	// proceeds to the published-artifact projection. Pre-FASE-1
	// the short-circuit `manifest.Artifacts == 0 → []` reached
	// the projection unconditionally; the FASE 1 typed-error
	// gate short-circuits BEFORE Validate, so the projection
	// only runs against a Validate-passed manifest.
	manifest := &job.ArtifactManifest{
		SchemaVersion: job.SchemaVersionArtifactManifestV1,
		WorkflowID:    "wf-001",
		JobID:         "job_test_123:script_json",
		Artifacts: []job.Artifact{
			{
				ID:        "job_test_123:script_json",
				Kind:      job.ArtifactKindScriptJSON,
				Path:      "/tmp/pipelinegen/jobs/job_test_123/script.json",
				Filename:  "script.json",
				MIMEType:  "application/json",
				SizeBytes: 1024,
				SHA256:    "abc123",
				Required:  true,
			},
			{
				ID:        "job_test_123:script_text",
				Kind:      job.ArtifactKindScriptText,
				Path:      "/tmp/pipelinegen/jobs/job_test_123/script.txt",
				Filename:  "script.txt",
				MIMEType:  "text/plain",
				SizeBytes: 512,
				SHA256:    "def456",
				Required:  false,
			},
		},
	}

	result := map[string]any{
		job.ManifestKey: manifestToRawJSON(t, manifest),
	}

	raw, extractErr := extractStagedArtifacts(result, "script.generate")
	if extractErr != nil {
		t.Fatalf("expected nil err for valid manifest, got %v", extractErr)
	}

	if string(raw) == "[]" {
		t.Fatal("expected non-empty staged artifacts for a valid manifest")
	}

	var artifacts remote.StagedArtifacts
	if err := json.Unmarshal(raw, &artifacts); err != nil {
		t.Fatalf("failed to unmarshal staged artifacts: %v", err)
	}

	if len(artifacts) != 2 {
		t.Fatalf("expected 2 artifacts, got %d", len(artifacts))
	}

	// First artifact: required
	a := artifacts[0]
	if a.ArtifactID != "job_test_123:script_json" {
		t.Errorf("ArtifactID: got %q, want %q", a.ArtifactID, "job_test_123:script_json")
	}
	if a.Destination != "script" {
		t.Errorf("Destination: got %q, want script", a.Destination)
	}
	if a.Filename != "script.json" {
		t.Errorf("Filename: got %q, want %q", a.Filename, "script.json")
	}
	if a.MIMEType != "application/json" {
		t.Errorf("MIMEType: got %q, want %q", a.MIMEType, "application/json")
	}
	if a.SizeBytes != 1024 {
		t.Errorf("SizeBytes: got %d, want %d", a.SizeBytes, 1024)
	}
	if a.SHA256 != "abc123" {
		t.Errorf("SHA256: got %q, want %q", a.SHA256, "abc123")
	}
	if a.Path == "" || a.Filename != "script.json" || a.SizeBytes != 1024 {
		t.Errorf("local artifact projection incomplete: path=%q filename=%q size=%d", a.Path, a.Filename, a.SizeBytes)
	}

	// Source derived from job type prefix
	// Second artifact: optional
	b := artifacts[1]
	if b.Destination != "script" || b.Path == "" {
		t.Errorf("optional artifact projection incomplete: destination=%q path=%q", b.Destination, b.Path)
	}
}

// TestExtractStagedArtifacts_OverlayManifestHasSinglePublicationOwner pins
// that the certified worker manifest remains available for audit while the
// generic job finalizer does not upload a duplicate into the script tree.
// PipelineGen's dedicated overlay publisher owns the Drive upload.
func TestExtractStagedArtifacts_OverlayManifestHasSinglePublicationOwner(t *testing.T) {
	manifest := &job.ArtifactManifest{
		SchemaVersion: job.SchemaVersionArtifactManifestV1,
		WorkflowID:    "wf-overlay",
		JobID:         "job_overlay:overlay:001",
		Artifacts: []job.Artifact{
			{
				ID:        "job_overlay:overlay:001",
				Kind:      job.ArtifactKindOverlay,
				Path:      "/tmp/pipelinegen/jobs/job_overlay/overlay_001.mov",
				Filename:  "overlay_001.mov",
				MIMEType:  "video/quicktime",
				SizeBytes: 1234567,
				SHA256:    "deadbeef",
				Required:  true,
				ArtifactMetadata: map[string]any{
					"source":        "chronon",
					"drive_subpath": []string{"overlay"},
				},
			},
		},
	}

	raw, err := extractStagedArtifacts(map[string]any{job.ManifestKey: manifestToRawJSON(t, manifest)}, "overlay.render")
	if err != nil {
		t.Fatalf("extractStagedArtifacts: %v", err)
	}

	var artifacts remote.StagedArtifacts
	if err := json.Unmarshal(raw, &artifacts); err != nil {
		t.Fatalf("unmarshal staged artifacts: %v", err)
	}
	if len(artifacts) != 0 {
		t.Fatalf("generic finalizer staged %d overlay artifacts, want none", len(artifacts))
	}
}

// TestExtractStagedArtifacts_FinalAudioHasSinglePublicationOwner pins the
// master-audio single-owner contract: a final_audio entry that REFERENCES the
// master publishFinalAudio already published and registered (canonical
// audio_asset_id stamped at persist time) stays in the certified manifest for
// audit but is never re-staged — the generic finalizer must not upload a
// second Drive copy of the same bytes. An entry WITHOUT the reference keeps
// the generic staging path (the safety net for compositions that never ran
// the audio publisher).
func TestExtractStagedArtifacts_FinalAudioHasSinglePublicationOwner(t *testing.T) {
	finalAudio := func(id, assetID string) job.Artifact {
		meta := map[string]any{
			"final_audio_sha256": "sha-of-master",
			"audio_strategy":     "FINAL_AUDIO_COPY",
		}
		if assetID != "" {
			meta["audio_asset_id"] = assetID
			meta["drive_file_id"] = "drive-" + assetID
		}
		return job.Artifact{
			ID: id, Kind: job.ArtifactKindFinalAudio,
			Path: "/tmp/pipelinegen/jobs/job_master/output/final_audio.m4a", Filename: "final_audio.m4a",
			MIMEType: "audio/mp4", SizeBytes: 4096,
			SHA256: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", Required: true,
			ArtifactMetadata: meta,
		}
	}
	script := job.Artifact{
		ID: "job_master:script_json", Kind: job.ArtifactKindScriptJSON,
		Path: "/tmp/pipelinegen/jobs/job_master/output/script.json", Filename: "script.json",
		MIMEType: "application/json", SizeBytes: 42, SHA256: "abc", Required: true,
	}

	// Referenced master: staged list keeps ONLY the sidecar.
	manifest := &job.ArtifactManifest{
		SchemaVersion: job.SchemaVersionArtifactManifestV1,
		JobID:         "job_master",
		Artifacts:     []job.Artifact{script, finalAudio("asset-published", "asset-published")},
	}
	raw, err := extractStagedArtifacts(map[string]any{job.ManifestKey: manifestToRawJSON(t, manifest)}, "script.generate")
	if err != nil {
		t.Fatalf("extractStagedArtifacts: %v", err)
	}
	var artifacts remote.StagedArtifacts
	if err := json.Unmarshal(raw, &artifacts); err != nil {
		t.Fatalf("unmarshal staged artifacts: %v", err)
	}
	if len(artifacts) != 1 || artifacts[0].ArtifactID != "job_master:script_json" {
		t.Fatalf("referenced master re-staged: %+v, want only script_json", artifacts)
	}

	// An asset ID without the provider file ID is not proof of publication;
	// keep the generic staging path for incomplete/legacy references.
	manifest.Artifacts = []job.Artifact{script, finalAudio("asset-only", "asset-only")}
	delete(manifest.Artifacts[1].ArtifactMetadata, "drive_file_id")
	raw, err = extractStagedArtifacts(map[string]any{job.ManifestKey: manifestToRawJSON(t, manifest)}, "script.generate")
	if err != nil {
		t.Fatalf("extractStagedArtifacts: %v", err)
	}
	if err := json.Unmarshal(raw, &artifacts); err != nil {
		t.Fatalf("unmarshal staged artifacts: %v", err)
	}
	if len(artifacts) != 2 {
		t.Fatalf("asset-only master reference must keep the staging safety net, got %+v", artifacts)
	}

	// Unreferenced master: the safety-net staging path is preserved.
	manifest.Artifacts = []job.Artifact{script, finalAudio("job_master:final_audio", "")}
	raw, err = extractStagedArtifacts(map[string]any{job.ManifestKey: manifestToRawJSON(t, manifest)}, "script.generate")
	if err != nil {
		t.Fatalf("extractStagedArtifacts: %v", err)
	}
	if err := json.Unmarshal(raw, &artifacts); err != nil {
		t.Fatalf("unmarshal staged artifacts: %v", err)
	}
	if len(artifacts) != 2 {
		t.Fatalf("unreferenced master must keep the staging safety net, got %+v", artifacts)
	}
	if artifacts[1].ArtifactID != "job_master:final_audio" || artifacts[1].Destination != "voiceover" {
		t.Fatalf("unreferenced master staging = %+v, want destination voiceover", artifacts[1])
	}
}

// TestExtractStagedArtifacts_LanguageRoutingPreserved pins the language half of
// the same hop for the P0 destination-bug fix (Sept 2026): the language hint a
// producer stamped on the artifact (Artifact.DriveLanguage + the `language`
// metadata key) must survive the manifest→staged-reference projection, because
// the broker resolves the Drive destination from THAT reference. An artifact
// with no hint must not acquire one here either.
func TestExtractStagedArtifacts_LanguageRoutingPreserved(t *testing.T) {
	manifest := &job.ArtifactManifest{
		SchemaVersion: job.SchemaVersionArtifactManifestV1,
		JobID:         "job_lang",
		Artifacts: []job.Artifact{
			{
				ID: "job_lang:script_json", Kind: job.ArtifactKindScriptJSON,
				Path: "/tmp/pipelinegen/jobs/job_lang/output/script.json", Filename: "script.json",
				MIMEType: "application/json", SizeBytes: 42, SHA256: "abc", Required: true,
				DriveLanguage:    "en",
				ArtifactMetadata: map[string]any{"language": "en"},
			},
			{
				ID: "job_lang:image:0", Kind: job.ArtifactKindImage,
				Path: "/tmp/pipelinegen/jobs/job_lang/output/image.png", Filename: "image.png",
				MIMEType: "image/png", SizeBytes: 7, SHA256: "def", Required: false,
			},
		},
	}

	raw, err := extractStagedArtifacts(map[string]any{job.ManifestKey: manifestToRawJSON(t, manifest)}, "script.generate")
	if err != nil {
		t.Fatalf("extractStagedArtifacts: %v", err)
	}
	var artifacts remote.StagedArtifacts
	if err := json.Unmarshal(raw, &artifacts); err != nil {
		t.Fatalf("unmarshal staged artifacts: %v", err)
	}
	if len(artifacts) != 2 {
		t.Fatalf("expected 2 artifacts, got %d", len(artifacts))
	}
	if got := artifacts[0].DriveLanguage; got != "en" {
		t.Errorf("script_json DriveLanguage = %q, want en", got)
	}
	if got, _ := artifacts[0].ArtifactMetadata["language"].(string); got != "en" {
		t.Errorf("script_json metadata language = %q, want en", got)
	}
	if artifacts[0].Destination != "script" {
		t.Errorf("Destination = %q, want script", artifacts[0].Destination)
	}
	if got := artifacts[1].DriveLanguage; got != "" {
		t.Errorf("language-less artifact DriveLanguage = %q, want empty (never fabricated)", got)
	}
}

func TestExtractStagedArtifacts_NilResult(t *testing.T) {
	// FASE 1 close-out typed-error contract: a nil handler result
	// surfaces job.ErrArtifactManifestMissing — the spec mandates
	// "il manifest è assente ... bloccare ... SUCCEEDED". The
	// pre-FASE-1 empty-pass behaviour is retired.
	raw, extractErr := extractStagedArtifacts(nil, "script.generate")
	if extractErr == nil {
		t.Fatalf("expected typed ErrArtifactManifestMissing for nil result, got nil err (raw=%s)", string(raw))
	}
	if !errors.Is(extractErr, job.ErrArtifactManifestMissing) {
		t.Fatalf("expected errors.Is(extractErr, ErrArtifactManifestMissing), got %T: %v", extractErr, extractErr)
	}
	if raw != nil {
		t.Fatalf("expected nil json.RawMessage on error path, got %s", string(raw))
	}
}

func TestExtractStagedArtifacts_NoManifestKey(t *testing.T) {
	// FASE 1 close-out typed-error contract: handler result without
	// __artifact_manifest key surfaces job.ErrArtifactManifestMissing.
	result := map[string]any{
		"some_other_key": "value",
		"data":           map[string]any{"score": 0.95},
	}

	raw, extractErr := extractStagedArtifacts(result, "image.generate.google")
	if extractErr == nil {
		t.Fatalf("expected typed ErrArtifactManifestMissing for absent __artifact_manifest key, got nil err (raw=%s)", string(raw))
	}
	if !errors.Is(extractErr, job.ErrArtifactManifestMissing) {
		t.Fatalf("expected errors.Is(extractErr, ErrArtifactManifestMissing), got %T: %v", extractErr, extractErr)
	}
	if raw != nil {
		t.Fatalf("expected nil json.RawMessage on error path, got %s", string(raw))
	}
}

func TestExtractStagedArtifacts_EmptyArtifactsList(t *testing.T) {
	manifest := &job.ArtifactManifest{
		SchemaVersion: job.SchemaVersionArtifactManifestV1,
		WorkflowID:    "wf-001",
		JobID:         "job_test_empty",
		Artifacts:     []job.Artifact{},
	}

	result := map[string]any{
		job.ManifestKey: manifestToRawJSON(t, manifest),
	}

	raw, extractErr := extractStagedArtifacts(result, "script.generate")
	if extractErr != nil {
		t.Fatalf("expected nil err for empty manifest (back-compat: empty result OK), got %v", extractErr)
	}

	if string(raw) != "[]" {
		t.Fatalf("expected empty array for manifest with zero artifacts, got %s", string(raw))
	}
}

// TestExtractStagedArtifacts_DecodeFailure_TypedSentinel pins the
// FASE 1 close-out JSON-decode failure path. Renamed from
// TestExtractStagedArtifacts_MalformedManifest for clearer failure-
// attribution vs. the ValidateFailure_TypedSentinel below. The
// Decode-failure channel surfaces typed job.ErrArtifactManifestInvalid
// via the dual-%w form (godlike/06 SSOT: typed-sentinel wrap chained
// alongside the inner json error so errors.Is probes don't get a
// silent string-match devolution).
func TestExtractStagedArtifacts_DecodeFailure_TypedSentinel(t *testing.T) {
	result := map[string]any{
		job.ManifestKey: "not-valid-json",
	}

	raw, extractErr := extractStagedArtifacts(result, "books.process")
	if extractErr == nil {
		t.Fatalf("expected typed ErrArtifactManifestInvalid for malformed manifest, got nil err (raw=%s)", string(raw))
	}
	if !errors.Is(extractErr, job.ErrArtifactManifestInvalid) {
		t.Fatalf("expected errors.Is(extractErr, ErrArtifactManifestInvalid), got %T: %v", extractErr, extractErr)
	}
	if raw != nil {
		t.Fatalf("expected nil json.RawMessage on error path, got %s", string(raw))
	}
}

// TestExtractStagedArtifacts_ValidateFailure_TypedSentinel pins
// the FASE 1 close-out Validate-failure path. A manifest that
// DECODES cleanly (valid JSON, shape matches) but fails Validate
// (e.g. empty schema_version, empty id/kind) surfaces typed
// job.ErrArtifactManifestInvalid via the dual-%w form. The inner
// Validate-returned sentinel propagates via errors.Is chain
// traversal, so callers probing sub-mode sentinels (e.g. for
// required-empty-path) resolve identically.
//
// Distinct from TestExtractStagedArtifacts_DecodeFailure_TypedSentinel
// (which exercises JSON-decode failures) — both pin DIFFERENT
// failure channels of the FASE 1 typed-error contract.
func TestExtractStagedArtifacts_ValidateFailure_TypedSentinel(t *testing.T) {
	manifest := &job.ArtifactManifest{
		SchemaVersion: "", // empty schema_version violates Validate
		Artifacts: []job.Artifact{
			{
				ID: "x", Kind: job.ArtifactKindScriptJSON,
				Path: "/tmp/x", Filename: "x", Required: true,
			},
		},
	}

	result := map[string]any{
		job.ManifestKey: manifestToRawJSON(t, manifest),
	}

	raw, extractErr := extractStagedArtifacts(result, "script.generate")
	if extractErr == nil {
		t.Fatalf("expected typed ErrArtifactManifestInvalid for empty-schema_version manifest, got nil err (raw=%s)", string(raw))
	}
	if !errors.Is(extractErr, job.ErrArtifactManifestInvalid) {
		t.Fatalf("expected errors.Is(extractErr, ErrArtifactManifestInvalid) on Validate failure, got %T: %v", extractErr, extractErr)
	}
	if raw != nil {
		t.Fatalf("expected nil json.RawMessage on error path, got %s", string(raw))
	}
}

// TestExtractStagedArtifacts_RequiredMissingPath_ErrRequiredArtifactMissing
// pins the FASE 1 close-out typed-error chain: a handler that emits a
// syntactically-decodable manifest whose required-artifact entry has
// an empty Path fails the worker with the typed
// job.ErrArtifactManifestInvalid sentinel (the Validate-wrapped chain
// that ALSO surfaces job.ErrRequiredArtifactMissing via Go 1.20+
// dual-%w semantics). The worker path can errors.Is against either
// typed sentinel — the publisher-side
// domain/finalization.ErrRequiredArtifactMissing is reachable through
// the alias in internal/domain/job/artifact_errors.go.
func TestExtractStagedArtifacts_RequiredMissingPath_ErrRequiredArtifactMissing(t *testing.T) {
	manifest := &job.ArtifactManifest{
		SchemaVersion: job.SchemaVersionArtifactManifestV1,
		WorkflowID:    "wf_required_missing",
		JobID:         "job_required_missing",
		Artifacts: []job.Artifact{
			{
				ID:       "job_required_missing:script",
				Kind:     job.ArtifactKindScriptJSON,
				Path:     "", // EMPTY PATH for Required => invalid
				Filename: "script.json",
				Required: true,
			},
		},
	}

	result := map[string]any{
		job.ManifestKey: manifestToRawJSON(t, manifest),
	}

	raw, extractErr := extractStagedArtifacts(result, "script.generate")
	if extractErr == nil {
		t.Fatalf("expected typed ErrArtifactManifestInvalid for required-with-empty-path, got nil err (raw=%s)", string(raw))
	}
	if !errors.Is(extractErr, job.ErrArtifactManifestInvalid) {
		t.Fatalf("expected errors.Is(extractErr, ErrArtifactManifestInvalid) for missing-required-path case, got %T: %v", extractErr, extractErr)
	}
	if !errors.Is(extractErr, job.ErrRequiredArtifactMissing) {
		t.Fatalf("expected errors.Is(extractErr, ErrRequiredArtifactMissing) for missing-required-path case (dual-sentinel wrap), got %T: %v", extractErr, extractErr)
	}
	if raw != nil {
		t.Fatalf("expected nil json.RawMessage on error path, got %s", string(raw))
	}
}

// manifestToRawJSON marshals a manifest to json.RawMessage for use as a
// handler result value. Uses json.Marshal so job.Decode recognises it as
// a []byte payload and unmarshals it back into *ArtifactManifest.
func manifestToRawJSON(t *testing.T, m *job.ArtifactManifest) json.RawMessage {
	t.Helper()
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatalf("failed to marshal manifest: %v", err)
	}
	return json.RawMessage(b)
}

type jobRegistryRecorderFake struct {
	jobs      []capjobregistry.Job
	steps     []capjobregistry.Step
	metrics   []capjobregistry.Metric
	relations []capjobregistry.AssetRelation
	events    []capjobregistry.Event
}

func (f *jobRegistryRecorderFake) RecordJob(_ context.Context, j capjobregistry.Job) error {
	f.jobs = append(f.jobs, j)
	return nil
}
func (f *jobRegistryRecorderFake) UpdateJob(_ context.Context, j capjobregistry.Job) error {
	f.jobs = append(f.jobs, j)
	return nil
}
func (f *jobRegistryRecorderFake) RecordStep(_ context.Context, s capjobregistry.Step) error {
	f.steps = append(f.steps, s)
	return nil
}
func (f *jobRegistryRecorderFake) RecordMetric(_ context.Context, m capjobregistry.Metric) error {
	f.metrics = append(f.metrics, m)
	return nil
}
func (f *jobRegistryRecorderFake) RelateAsset(_ context.Context, a capjobregistry.AssetRelation) error {
	f.relations = append(f.relations, a)
	return nil
}
func (f *jobRegistryRecorderFake) AppendEvent(_ context.Context, e capjobregistry.Event) (int64, error) {
	f.events = append(f.events, e)
	return int64(len(f.events)), nil
}
func (f *jobRegistryRecorderFake) Stats(context.Context, string, string) (capjobregistry.Stats, error) {
	return capjobregistry.Stats{}, nil
}

func TestJobRegistryRecorder_RecordsCanonicalFinalizationAssetIDs(t *testing.T) {
	fake := &jobRegistryRecorderFake{}
	recorder := NewJobRegistryRecorder(fake, nil)
	recorder.RecordCanonicalOutputs(context.Background(), "job-canonical", "RENDERED", []string{"asset-1", "asset-2", ""})
	if len(fake.relations) != 2 {
		t.Fatalf("expected two canonical output relations, got %+v", fake.relations)
	}
	for i, relation := range fake.relations {
		if relation.JobID != "job-canonical" || relation.Relation != "RENDERED" || relation.Ordinal != i {
			t.Fatalf("unexpected canonical relation %d: %+v", i, relation)
		}
	}
}

func TestJobRegistryRecorder_PreservesPayloadAndRuntimeLineage(t *testing.T) {
	fake := &jobRegistryRecorderFake{}
	recorder := NewJobRegistryRecorder(fake, nil)
	started := time.Now().UTC().Add(-time.Second)
	j := &job.Job{ID: "job-ledger-test", Type: "script.generate", Status: job.StatusRunning, Revision: 3, Payload: json.RawMessage(`{"parent_job_id":"parent-1","input_assets":[{"asset_id":"input-1"}]}`), CreatedAt: started.Add(-time.Second), StartedAt: &started}
	stepID := recorder.Start(context.Background(), j, "worker-1", "attempt-1")
	report := &kernobs.RunReport{RunID: "run-1", JobID: j.ID, AttemptID: "attempt-1", Status: kernobs.StatusSucceeded, WallTimeMs: 42, QueueWaitMs: 7, Operations: []kernobs.OperationReport{{Operation: "whisper", DurationMs: 11, Items: 1, Bytes: 12}}}
	recorder.Finish(context.Background(), j, stepID, "worker-1", "attempt-1", "SUCCEEDED", []byte(`{"output_assets":[{"asset_id":"output-1"}]}`), nil, report)
	if len(fake.jobs) != 2 || fake.jobs[0].PayloadJSON != string(j.Payload) || fake.jobs[1].PayloadJSON != string(j.Payload) {
		t.Fatalf("payload was not preserved in both lifecycle writes: %+v", fake.jobs)
	}
	if len(fake.steps) != 1 || fake.steps[0].StepName != "worker.execution" {
		t.Fatalf("expected the single worker.execution step written at Finish, got %+v", fake.steps)
	}
	if len(fake.metrics) < 5 {
		t.Fatalf("expected runtime metrics, got %d", len(fake.metrics))
	}
	if len(fake.relations) != 2 || fake.relations[0].Relation != "INPUT" || fake.relations[1].Relation != "GENERATED" {
		t.Fatalf("lineage = %+v", fake.relations)
	}
	if len(fake.events) != 2 || fake.events[0].EventType != "JOB_CLAIMED" || fake.events[1].EventType != "JOB_COMPLETED" {
		t.Fatalf("events = %+v", fake.events)
	}
}

// TestJobRegistryRecorder_FinishAnchorsStartedAtToRunStart pins the
// telemetry anchoring fix: started_at and worker.execution.started_at
// must be the run's start (RunReport.StartedAt), not the claim (job.StartedAt),
// so completed_at − started_at reconciles with duration_ms (RunReport.WallTimeMs).
func TestJobRegistryRecorder_FinishAnchorsStartedAtToRunStart(t *testing.T) {
	fake := &jobRegistryRecorderFake{}
	recorder := NewJobRegistryRecorder(fake, nil)

	claim := time.Now().UTC().Add(-5 * time.Second)
	runStart := time.Now().UTC().Add(-4 * time.Second)
	j := &job.Job{ID: "job-anchor-finish", Type: "script.generate", Status: job.StatusRunning, Revision: 1, CreatedAt: claim.Add(-time.Second), StartedAt: &claim}

	report := &kernobs.RunReport{
		RunID:      "run-anchor-finish",
		JobID:      j.ID,
		AttemptID:  "attempt-anchor-finish",
		Status:     kernobs.StatusSucceeded,
		StartedAt:  runStart,
		FinishedAt: runStart.Add(3 * time.Second),
		WallTimeMs: 3000,
	}
	stepID := recorder.Start(context.Background(), j, "worker-1", "attempt-anchor-finish")
	recorder.Finish(context.Background(), j, stepID, "worker-1", "attempt-anchor-finish", "SUCCEEDED", nil, nil, report)

	wantStarted := runStart.UTC().Format(time.RFC3339Nano)
	if len(fake.jobs) != 2 {
		t.Fatalf("jobs writes = %d, want 2", len(fake.jobs))
	}
	if got := fake.jobs[1].StartedAt; got != wantStarted {
		t.Fatalf("started_at = %q, want run start %q (not claim)", got, wantStarted)
	}
	if got := fake.jobs[1].DurationMS; got != 3000 {
		t.Fatalf("duration_ms = %d, want 3000 (wall time)", got)
	}

	lastStep := fake.steps[len(fake.steps)-1]
	if lastStep.StepName != "worker.execution" {
		t.Fatalf("last step = %q, want worker.execution", lastStep.StepName)
	}
	if got := lastStep.StartedAt; got != wantStarted {
		t.Fatalf("worker.execution.started_at = %q, want run start %q (not claim)", got, wantStarted)
	}
	if got := lastStep.DurationMS; got != 3000 {
		t.Fatalf("worker.execution.duration_ms = %d, want 3000 (wall time)", got)
	}
}

// TestJobRegistryRecorder_StartAnchorsToRunFromContext pins the RUNNING-state
// anchoring: when a run is bound to the context, Start writes worker.execution
// and the job row with the run's start, not the claim — so the terminal upsert
// (which never overwrites started_at) preserves the correct anchor.
func TestJobRegistryRecorder_StartAnchorsToRunFromContext(t *testing.T) {
	fake := &jobRegistryRecorderFake{}
	recorder := NewJobRegistryRecorder(fake, nil)

	claim := time.Now().UTC().Add(-5 * time.Second)
	j := &job.Job{ID: "job-anchor-start", Type: "script.generate", Status: job.StatusRunning, Revision: 1, CreatedAt: claim.Add(-time.Second), StartedAt: &claim}

	obs := kernobs.NewRunObserver(nil)
	run := obs.StartRun(context.Background(), kernobs.RunInfo{JobID: j.ID, JobType: j.Type, AttemptID: "attempt-anchor-start"})
	runStart := run.Report().StartedAt.UTC().Format(time.RFC3339Nano)

	stepID := recorder.Start(kernobs.WithRun(context.Background(), run), j, "worker-1", "attempt-anchor-start")

	if got := fake.jobs[len(fake.jobs)-1].StartedAt; got != runStart {
		t.Fatalf("started_at = %q, want run start %q (not claim)", got, runStart)
	}
	// The worker.execution step row is written at Finish (so a deferred
	// attempt records zero rows); its started_at must still anchor to the run.
	if len(fake.steps) != 0 {
		t.Fatalf("Start must not write worker.execution rows before Finish; got %d", len(fake.steps))
	}
	recorder.Finish(context.Background(), j, stepID, "worker-1", "attempt-anchor-start", "SUCCEEDED", nil, nil, run.Report())
	if len(fake.steps) == 0 {
		t.Fatal("Finish did not write the worker.execution step")
	}
	step := fake.steps[len(fake.steps)-1]
	if got := step.StartedAt; got != runStart {
		t.Fatalf("worker.execution.started_at = %q, want run start %q (not claim)", got, runStart)
	}
}
