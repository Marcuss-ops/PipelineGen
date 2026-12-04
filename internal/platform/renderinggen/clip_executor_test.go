package renderinggen

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	cliprender "github.com/Marcuss-ops/PipelineGen/internal/capabilities/cliprender"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	renderqueue "github.com/Marcuss-ops/PipelineGen/internal/kernel/script/renderqueue"
	queueclient "github.com/Marcuss-ops/RenderingGen/queue/client"
)

type fakeClipQueue struct {
	submitted queueclient.Job
	// submittedRequireGPU records the tri-state policy the executor produced.
	// The queueclient.Job used by the older assertions does not carry it.
	submittedRequireGPU *bool
	result              queueclient.Job

	// Optional failure injection: when submitErr is set, Submit returns it
	// (e.g. renderqueue.ErrJobExists for a replayed job); when retryErr is set,
	// Retry returns it instead of clearing the failed state.
	submitErr error
	retryErr  error
	retries   int
}

func (f *fakeClipQueue) Submit(_ context.Context, job renderqueue.RenderQueueJob) error {
	f.submitted = queueclient.Job{ID: job.ID, JobType: job.JobType, RenderPlan: job.OverlaySpec}
	f.submittedRequireGPU = job.RequireGPU
	return f.submitErr
}

func (f *fakeClipQueue) Get(_ context.Context, _ string) (renderqueue.RenderQueueJob, error) {
	artifact, err := toScriptArtifact(f.result.Artifact)
	if err != nil {
		return renderqueue.RenderQueueJob{}, err
	}
	return renderqueue.RenderQueueJob{
		State:       string(f.result.State),
		OverlaySpec: f.result.RenderPlan,
		Artifact:    artifact,
		QueuedAt:    f.result.QueuedAt,
		StartedAt:   f.result.StartedAt,
		CompletedAt: f.result.CompletedAt,
	}, nil
}

func (f *fakeClipQueue) Retry(_ context.Context, _ string) error {
	f.retries++
	if f.retryErr != nil {
		return f.retryErr
	}
	f.result.State = queueclient.StatePending
	return nil
}

func validClipPlan(t *testing.T) cliprender.ClipRenderPlanV1 {
	t.Helper()
	sourcePath := t.TempDir() + "/source.mp4"
	sourceBytes := []byte("test source")
	if err := os.WriteFile(sourcePath, sourceBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	sourceHash := fmt.Sprintf("%x", sha256.Sum256(sourceBytes))
	plan := cliprender.ClipRenderPlanV1{
		Version:    cliprender.PlanVersion,
		RunID:      "clip-1",
		DurationMS: 1000,
		Source:     cliprender.PlanSource{AssetID: "source-asset-001", Path: sourcePath, SHA256: sourceHash},
		Background: &cliprender.PlanBackground{Mode: cliprender.BackgroundModeNone},
		Output:     cliprender.PlanOutput{ContractID: "VELOX_ASSEMBLY_READY_V1", Container: "mp4", VideoCodec: "h264", PixelFormat: "yuv420p", Width: 1920, Height: 1080, FPSNum: 24, FPSDen: 1},
		Audio:      cliprender.PlanAudio{Mode: cliprender.AudioModeCopyIfCompatible, Codec: "aac", SampleRate: 48000, Channels: 2},
		OutputPath: t.TempDir() + "/out.mp4",
	}
	if err := plan.Seal(); err != nil {
		t.Fatal(err)
	}
	return plan
}

// TestChunkPolicyChunksAudioPlans pins the ACTIVATED chunk policy
// (audio-aware assembly): a valid sealed plan carrying audio is now split —
// children render the video-only mapping and the family anchor muxes the
// source audio exactly once over the assembled video (see
// TestChunkProducerChildrenAreVideoOnlyAndAnchorOwnsAudio and
// docs/operations/TICKET-CHUNK-AUDIO-AWARE-ASSEMBLY.md). Audio is no longer a
// policy blocker, and a chunked plan addresses the assembly anchor, not the
// plain run id.
func TestChunkPolicyChunksAudioPlans(t *testing.T) {
	plan := validClipPlan(t) // sealed & valid: Audio.Mode = copy_if_compatible
	plan.DurationMS = int64((2 * time.Minute) / time.Millisecond)
	if err := plan.Seal(); err != nil {
		t.Fatalf("seal long clip plan: %v", err)
	}

	executor, err := NewClipRenderExecutor(&fakeClipQueue{})
	if err != nil {
		t.Fatal(err)
	}
	executor.SetChunking(time.Minute, 48, 2)

	if err := plan.Validate(); err != nil {
		t.Fatalf("fixture plan must be valid: %v", err)
	}
	requested, alignment, ok := executor.chunkPolicy(plan)
	if !ok {
		t.Fatal("audio plan must be chunked (audio-aware assembly): the old dormant guard is gone")
	}
	if requested != 2 || alignment != 48 {
		t.Fatalf("chunk plan = (%d windows, alignment %d), want (2, 48)", requested, alignment)
	}
	set, err := cliprender.BuildChunkSet(plan, requested, alignment)
	if err != nil {
		t.Fatalf("BuildChunkSet: %v", err)
	}
	if got := executor.RenderJobID(plan); got != set.AnchorJobID() {
		t.Fatalf("chunked plan must address the assembly anchor: got %q, want %q", got, set.AnchorJobID())
	}

	// The clip plan contract still requires an audio mode (the clip artifact
	// carries source audio), so a mode-less plan remains seal-invalid: the
	// family's audio owner is the anchor, never an audio-less plan document.
	// The policy itself no longer cares either way.
	videoOnly := plan
	videoOnly.Audio = cliprender.PlanAudio{}
	if err := videoOnly.Seal(); err != nil {
		t.Fatalf("seal mode-less plan: %v", err)
	}
	if err := videoOnly.Validate(); err == nil {
		t.Fatal("a plan with empty audio mode must fail seal validation")
	}
	if _, _, ok := executor.chunkPolicy(videoOnly); !ok {
		t.Fatal("audio mode must not be a chunk policy blocker")
	}
}

// TestChunkPolicyFallsBackToSingleJobForUnsupportedElements pins the
// fail-closed half of the policy: any element that needs the FullGraph path
// keeps the plan on a single job instead of producing chunks the assembler
// cannot concatenate.
func TestChunkPolicyFallsBackToSingleJobForUnsupportedElements(t *testing.T) {
	base := validClipPlan(t)
	base.DurationMS = int64((2 * time.Minute) / time.Millisecond)
	if err := base.Seal(); err != nil {
		t.Fatalf("seal long clip plan: %v", err)
	}
	executor, err := NewClipRenderExecutor(&fakeClipQueue{})
	if err != nil {
		t.Fatal(err)
	}
	executor.SetChunking(time.Minute, 48, 2)

	cases := []struct {
		name   string
		mutate func(*cliprender.ClipRenderPlanV1)
	}{
		{"watermark", func(p *cliprender.ClipRenderPlanV1) { p.Watermark = &cliprender.PlanWatermark{} }},
		{"background", func(p *cliprender.ClipRenderPlanV1) {
			p.Background = &cliprender.PlanBackground{Mode: cliprender.BackgroundModeBlurSource}
		}},
		{"overlay", func(p *cliprender.ClipRenderPlanV1) { p.Overlay = &cliprender.PlanOverlay{} }},
		{"burned subtitles", func(p *cliprender.ClipRenderPlanV1) {
			p.Subtitles = &cliprender.PlanSubtitles{Mode: cliprender.SubtitlesModeBurn}
		}},
		{"foreground scale", func(p *cliprender.ClipRenderPlanV1) { p.Output.ForegroundScalePercent = 92 }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			plan := base
			tc.mutate(&plan)
			if requested, alignment, ok := executor.chunkPolicy(plan); ok {
				t.Fatalf("unsupported element must keep one job, got (%d chunks, alignment %d)", requested, alignment)
			}
		})
	}
}

// TestClipRenderExecutorSubmitsOverlayPlanV1 verifies the critical contract:
// the submitted JSON carries schema_version="renderinggen.overlay-plan.v1",
// NOT a raw ClipRenderPlanV1 (which would be silently pass-through'd by the
// RenderingGen worker and corrupt the render pipeline).
func TestClipRenderExecutorSubmitsOverlayPlanV1(t *testing.T) {
	artifactBytes := []byte("0123456789")
	artifactHash := fmt.Sprintf("%x", sha256.Sum256(artifactBytes))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(artifactBytes)
	}))
	defer server.Close()
	q := &fakeClipQueue{result: queueclient.Job{State: queueclient.StateCompleted, Artifact: &queueclient.Artifact{
		ArtifactHash: artifactHash, ArtifactURL: server.URL + "/out.mp4", SizeBytes: int64(len(artifactBytes)),
		Width: 1920, Height: 1080, FPSNum: 24, FPSDen: 1, DurationUS: 1_000_000,
		Backend: "chronon_vulkan", CopyEligible: true,
		Codec: "h264", CodecProfile: "High", Container: "mov,mp4,m4a,3gp,3g2,mj2",
		PixelFormat: "yuv420p", AudioStreams: 1,
		OutputFacts: &queueclient.OutputFacts{
			Container: "mov,mp4,m4a,3gp,3g2,mj2", VideoCodec: "h264", VideoProfile: "High",
			PixelFormat: "yuv420p", Width: 1920, Height: 1080, FPSNum: 24, FPSDen: 1,
			VideoTimeBaseNum: 1, VideoTimeBaseDen: 12288, SARNum: 1, SARDen: 1,
			ColorRange: "tv", ColorSpace: "bt709", ColorTransfer: "bt709", ColorPrimaries: "bt709",
			KeyframeInterval: 48, AudioStreams: 1, AudioCodec: "aac",
		},
	}}}
	executor, err := NewClipRenderExecutor(q)
	if err != nil {
		t.Fatal(err)
	}
	plan := validClipPlan(t)
	if err := executor.Submit(context.Background(), plan); err != nil {
		t.Fatal(err)
	}
	outcome, err := executor.Settle(context.Background(), plan)
	if err != nil {
		t.Fatal(err)
	}
	if q.submitted.JobType != "render_segment" || q.submitted.ID != plan.RunID {
		t.Fatalf("submitted job metadata wrong: job_type=%q id=%q", q.submitted.JobType, q.submitted.ID)
	}

	// Decode as the overlay-plan wire type (NOT ClipRenderPlanV1).
	var overlay struct {
		SchemaVersion string `json:"schema_version"`
		PlanID        string `json:"plan_id"`
		VideoID       string `json:"video_id"`
		Width         int    `json:"width"`
		Height        int    `json:"height"`
		FPSNum        int    `json:"fps_num"`
		FPSDen        int    `json:"fps_den"`
		Source        struct {
			AssetID string `json:"asset_id"`
			SHA256  string `json:"sha256"`
		} `json:"source"`
	}
	if err := json.Unmarshal(q.submitted.RenderPlan, &overlay); err != nil {
		t.Fatalf("submitted plan is not valid JSON: %v", err)
	}
	if overlay.SchemaVersion != SemanticSchema {
		t.Errorf("schema_version = %q, want %q (raw ClipRenderPlanV1 would pass-through to Chronon broken)",
			overlay.SchemaVersion, SemanticSchema)
	}
	if overlay.PlanID != plan.RunID {
		t.Errorf("plan_id = %q, want %q", overlay.PlanID, plan.RunID)
	}
	if overlay.VideoID != plan.Source.AssetID {
		t.Errorf("video_id = %q, want %q", overlay.VideoID, plan.Source.AssetID)
	}
	if overlay.FPSNum != plan.Output.FPSNum || overlay.FPSDen != plan.Output.FPSDen {
		t.Errorf("fps = %d/%d, want %d/%d", overlay.FPSNum, overlay.FPSDen, plan.Output.FPSNum, plan.Output.FPSDen)
	}
	if overlay.Source.SHA256 != plan.Source.SHA256 {
		t.Errorf("source.sha256 = %q, want %q", overlay.Source.SHA256, plan.Source.SHA256)
	}

	// Verify local VPS path is NOT in the submitted JSON.
	if strings.Contains(string(q.submitted.RenderPlan), "/vps/local/source.mp4") {
		t.Error("submitted plan must NOT contain local VPS path — must use hash-addressed object-store key")
	}

	if outcome.Backend != cliprender.BackendChrononVulkan || outcome.SizeBytes != 10 {
		t.Fatalf("outcome = %+v", outcome)
	}
	// The certified structural facts must survive the adapter: they are the
	// only source for contract dimensions the local Rust probe cannot report
	// (codec profile above all).
	if outcome.Container != "mov,mp4,m4a,3gp,3g2,mj2" || outcome.VideoCodec != "h264" ||
		outcome.VideoProfile != "High" || outcome.PixelFormat != "yuv420p" || outcome.AudioStreams != 1 {
		t.Fatalf("certified structural facts lost in outcome: %+v", outcome)
	}
	// The complete fact set must survive the raw relay so the contract gate can
	// validate the dimensions the local probe cannot observe.
	if outcome.Facts == nil {
		t.Fatal("complete certified fact set lost in outcome")
	}
	if outcome.Facts.KeyframeInterval != 48 || outcome.Facts.VideoTimeBaseDen != 12288 ||
		outcome.Facts.SARNum != 1 || outcome.Facts.ColorSpace != "bt709" {
		t.Fatalf("complete certified fact set corrupted: %+v", outcome.Facts)
	}
}

// TestClipRenderExecutorAdmitsEquivalentPlanConflict pins the rerun recovery:
// the same content-addressed plan submitted by a NEW run carries a different
// parent_job_id, so the queue reports an unverified identity conflict. When the
// existing job holds an equivalent plan the render is already the one this
// call asks for, and Submit must attach to it instead of failing the run.
func TestClipRenderExecutorAdmitsEquivalentPlanConflict(t *testing.T) {
	plan := validClipPlan(t)
	rawPlan, err := MapClipPlanToOverlayPlan(plan)
	if err != nil {
		t.Fatalf("map plan: %v", err)
	}
	store := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK) // every content-addressed object is present
	}))
	defer store.Close()
	t.Setenv("RENDERINGGEN_STORE_URL", store.URL)

	q := &fakeClipQueue{
		submitErr: renderqueue.ErrRenderRequestConflict,
		result:    queueclient.Job{State: queueclient.StateCompleted, RenderPlan: rawPlan},
	}
	executor, err := NewClipRenderExecutor(q)
	if err != nil {
		t.Fatal(err)
	}
	if err := executor.Submit(context.Background(), plan); err != nil {
		t.Fatalf("equivalent completed plan must be admitted: %v", err)
	}
}

// TestClipRenderExecutorKeepsConflictForDifferentPlan is the negative control:
// a completed job whose plan differs is NOT this render, so the identity
// conflict must survive. Recovery is never "same id means same bytes".
func TestClipRenderExecutorKeepsConflictForDifferentPlan(t *testing.T) {
	plan := validClipPlan(t)
	store := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer store.Close()
	t.Setenv("RENDERINGGEN_STORE_URL", store.URL)

	q := &fakeClipQueue{
		submitErr: renderqueue.ErrRenderRequestConflict,
		result: queueclient.Job{
			State:      queueclient.StateCompleted,
			RenderPlan: []byte(`{"schema_version":"something.else"}`),
		},
	}
	executor, err := NewClipRenderExecutor(q)
	if err != nil {
		t.Fatal(err)
	}
	if err := executor.Submit(context.Background(), plan); !errors.Is(err, renderqueue.ErrRenderRequestConflict) {
		t.Fatalf("different plan must stay a conflict, got %v", err)
	}
}

// TestClipRenderExecutorAssetRefsAreHashAddressed verifies that asset logical
// paths use the content-addressed object-store format, not local VPS paths.
func TestClipRenderExecutorAssetRefsAreHashAddressed(t *testing.T) {
	const sha = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	plan := cliprender.ClipRenderPlanV1{
		Version:    cliprender.PlanVersion,
		RunID:      "clip-asset-test",
		Source:     cliprender.PlanSource{AssetID: "src", Path: "/var/lib/velox/clips/source.mp4", SHA256: sha},
		Background: &cliprender.PlanBackground{Mode: cliprender.BackgroundModeNone},
		Output:     cliprender.PlanOutput{ContractID: "C", Container: "mp4", VideoCodec: "h264", PixelFormat: "yuv420p", Width: 1920, Height: 1080, FPSNum: 30, FPSDen: 1},
		Audio:      cliprender.PlanAudio{Mode: cliprender.AudioModeCopyIfCompatible, Codec: "aac", SampleRate: 48000, Channels: 2},
		OutputPath: "/tmp/out.mp4",
	}
	if err := plan.Seal(); err != nil {
		t.Fatal(err)
	}
	refs, err := overlayPlanAssets(plan)
	if err != nil {
		t.Fatal(err)
	}
	if len(refs) == 0 {
		t.Fatal("no asset refs returned")
	}
	for _, ref := range refs {
		if strings.HasPrefix(ref.LogicalPath, "/") {
			t.Errorf("asset ref LogicalPath %q is a local path — must be hash-addressed (sha256/...)", ref.LogicalPath)
		}
		if !strings.HasPrefix(ref.LogicalPath, "assets/semantic/") {
			t.Errorf("asset ref LogicalPath %q is not a Chronon-mounted semantic path", ref.LogicalPath)
		}
		if !strings.Contains(ref.LogicalPath, "src/source.mp4") {
			t.Errorf("asset ref LogicalPath %q does not contain the source identity", ref.LogicalPath)
		}
	}
}

// repoRootDir walks up from the test's working directory until it finds the
// module root that carries the checked-in asset bundle. Tests that read
// "assets/fonts/..." must resolve it from the repository root: `go test`
// always runs with the package directory as the working directory, so a bare
// relative path made the fixture unreachable and the test failed for a reason
// unrelated to the behaviour under test.
func repoRootDir(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			if _, err := os.Stat(filepath.Join(dir, "assets", "fonts")); err == nil {
				return dir
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatalf("repository root with assets/fonts not found above %s", dir)
		}
		dir = parent
	}
}

func TestOverlayPlanAssetsShipsFontForBurnSubtitles(t *testing.T) {
	// The mapper reads the bundled font as a repository-relative path, which
	// only resolves when the process CWD is the repository root.
	t.Chdir(repoRootDir(t))
	plan := validClipPlan(t)
	assPath := t.TempDir() + "/subtitles.ass"
	assBytes := []byte("[Script Info]\n")
	if err := os.WriteFile(assPath, assBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	plan.Subtitles = &cliprender.PlanSubtitles{
		Mode:   cliprender.SubtitlesModeBurn,
		Path:   assPath,
		SHA256: fmt.Sprintf("%x", sha256.Sum256(assBytes)),
		Style:  &scriptpkg.VideoVisualStyleSpec{Font: "Montserrat"},
	}
	if err := plan.Seal(); err != nil {
		t.Fatal(err)
	}
	refs, err := overlayPlanAssets(plan)
	if err != nil {
		t.Fatal(err)
	}
	font, err := watermarkFontAsset()
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, ref := range refs {
		if ref.Hash == font.Hash && ref.LocalPath == font.LocalPath {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("burn subtitles must ship the selected font, refs=%+v", refs)
	}
}

func TestClipRenderExecutorRejectsMissingCertifiedArtifact(t *testing.T) {
	q := &fakeClipQueue{result: queueclient.Job{State: queueclient.StateCompleted}}
	executor, _ := NewClipRenderExecutor(q)
	plan := validClipPlan(t)
	if err := executor.Submit(context.Background(), plan); err != nil {
		t.Fatalf("Submit: %v", err)
	}
	if _, err := executor.Settle(context.Background(), plan); err == nil {
		t.Fatal("expected missing artifact to fail closed")
	}
}

func TestClipRenderExecutorRejectsNonChrononArtifact(t *testing.T) {
	q := &fakeClipQueue{result: queueclient.Job{State: queueclient.StateCompleted, Artifact: &queueclient.Artifact{
		ArtifactHash: "artifact-sha", ArtifactURL: "https://store/out.mp4", SizeBytes: 10,
		Backend: "ffmpeg_fallback",
	}}}
	executor, err := NewClipRenderExecutor(q)
	if err != nil {
		t.Fatal(err)
	}
	plan := validClipPlan(t)
	if err := executor.Submit(context.Background(), plan); err != nil {
		t.Fatalf("Submit: %v", err)
	}
	if _, err := executor.Settle(context.Background(), plan); err == nil {
		t.Fatal("expected non-Chronon artifact to fail closed")
	}
}

// storeRecorder is an in-memory object-store double that counts the HTTP
// verbs it sees so tests can prove the prefetch contract: HEAD probes only,
// PUT only for absent objects, and never a full-body GET.
type storeRecorder struct {
	mu        sync.Mutex
	present   map[string][]byte
	putBodies map[string][]byte
	heads     int
	puts      int
	gets      int
	uploaded  int64 // bytes received on PUT bodies
}

func (r *storeRecorder) handler(w http.ResponseWriter, req *http.Request) {
	// This double models the direct content-addressed surface only. The
	// pending staging route is exercised by its own dedicated fake; rejecting
	// it here makes prefetch exercise the documented 404 fallback instead of
	// silently counting a staging PUT as a direct object PUT.
	if strings.HasPrefix(req.URL.Path, "/objects/staging/") {
		http.NotFound(w, req)
		return
	}
	key := strings.TrimPrefix(req.URL.Path, "/objects/")
	r.mu.Lock()
	defer r.mu.Unlock()
	switch req.Method {
	case http.MethodHead:
		r.heads++
		if _, ok := r.present[key]; ok {
			w.WriteHeader(http.StatusOK)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	case http.MethodPut:
		r.puts++
		body, _ := io.ReadAll(req.Body)
		r.putBodies[key] = append([]byte(nil), body...)
		r.uploaded += int64(len(body))
		w.WriteHeader(http.StatusCreated)
	case http.MethodGet:
		r.gets++
		if data, ok := r.present[key]; ok {
			_, _ = w.Write(data)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

// TestPrefetchClipAssetsSkipsExistingObject pins the HEAD-before-PUT
// contract: when the content-addressed object is already staged, the source
// file is never re-read or re-uploaded — zero PUT bytes cross the wire.
func TestPrefetchClipAssetsSkipsExistingObject(t *testing.T) {
	plan := validClipPlan(t)
	refs, err := overlayPlanAssets(plan)
	if err != nil {
		t.Fatal(err)
	}
	sourceBytes, err := os.ReadFile(plan.Source.Path)
	if err != nil {
		t.Fatal(err)
	}
	rec := &storeRecorder{
		present:   map[string][]byte{plan.Source.SHA256: sourceBytes},
		putBodies: map[string][]byte{},
	}
	srv := httptest.NewServer(http.HandlerFunc(rec.handler))
	defer srv.Close()
	t.Setenv("RENDERINGGEN_STORE_URL", srv.URL)

	if err := prefetchClipAssets(context.Background(), plan, refs); err != nil {
		t.Fatalf("prefetch existing asset: %v", err)
	}
	if rec.puts != 0 || rec.uploaded != 0 {
		t.Fatalf("asset already present must not be uploaded: puts=%d uploaded_bytes=%d", rec.puts, rec.uploaded)
	}
	if rec.gets != 0 {
		t.Fatalf("prefetch must probe with HEAD, not GET (gets=%d)", rec.gets)
	}
	if rec.heads == 0 {
		t.Fatal("prefetch must probe the object store before uploading")
	}
}

// TestPrefetchClipAssetsStreamsMissingObject pins the streaming-upload path:
// an absent object is PUT once with exactly the source bytes as the request
// body (constant memory — never a full-file os.ReadFile buffer) and the
// declared Content-Length.
func TestPrefetchClipAssetsStreamsMissingObject(t *testing.T) {
	plan := validClipPlan(t)
	refs, err := overlayPlanAssets(plan)
	if err != nil {
		t.Fatal(err)
	}
	sourceBytes, err := os.ReadFile(plan.Source.Path)
	if err != nil {
		t.Fatal(err)
	}
	rec := &storeRecorder{present: map[string][]byte{}, putBodies: map[string][]byte{}}
	srv := httptest.NewServer(http.HandlerFunc(rec.handler))
	defer srv.Close()
	t.Setenv("RENDERINGGEN_STORE_URL", srv.URL)

	if err := prefetchClipAssets(context.Background(), plan, refs); err != nil {
		t.Fatalf("prefetch missing asset: %v", err)
	}
	if rec.puts != 1 || rec.uploaded != int64(len(sourceBytes)) {
		t.Fatalf("absent asset must be uploaded exactly once with its full bytes: puts=%d uploaded_bytes=%d want=%d", rec.puts, rec.uploaded, len(sourceBytes))
	}
	if got := rec.putBodies[plan.Source.SHA256]; !bytes.Equal(got, sourceBytes) {
		t.Fatalf("uploaded body does not match the source file: got %d bytes", len(got))
	}
	if rec.gets != 0 {
		t.Fatalf("prefetch must probe with HEAD, not GET (gets=%d)", rec.gets)
	}
}

// TestPrefetchClipAssetsDeduplicatesByContentAddress pins items 14/15: the
// same content address reachable from several plan slots (a font referenced
// by both the watermark and the burned subtitles) is probed and staged
// exactly ONCE, never once per reference.
func TestPrefetchClipAssetsDeduplicatesByContentAddress(t *testing.T) {
	plan := validClipPlan(t)
	refs, err := overlayPlanAssets(plan)
	if err != nil {
		t.Fatal(err)
	}
	if len(refs) == 0 {
		t.Fatal("expected at least one plan asset ref")
	}
	duplicated := append(append([]assetRef(nil), refs...), refs...)

	rec := &storeRecorder{present: map[string][]byte{}, putBodies: map[string][]byte{}}
	srv := httptest.NewServer(http.HandlerFunc(rec.handler))
	defer srv.Close()
	t.Setenv("RENDERINGGEN_STORE_URL", srv.URL)

	if err := prefetchClipAssets(context.Background(), plan, duplicated); err != nil {
		t.Fatalf("prefetch duplicated refs: %v", err)
	}
	if rec.puts != len(refs) || rec.heads != len(refs) {
		t.Fatalf("dedupe by content address: heads=%d puts=%d, want %d/%d (one probe+upload per unique digest)", rec.heads, rec.puts, len(refs), len(refs))
	}
}

// The event-driven wait used to be pinned here by a local test and a local
// fake queue. Both are DELETED with the local wait they exercised: the wait and
// its coverage now live with the port they belong to
// (scripts.TestQueueRenderEnqueuerUsesEventDrivenWait, which asserts the same
// properties — one WaitTerminal, zero Get probes, zero polling sleep — plus the
// absence of recorded polling).

// TestClipRenderExecutorPropagatesRetryError pins the retry-error contract:
// when a replayed job sits in FAILED and the queue rejects the Retry, the
// executor must surface the real retry failure instead of swallowing it and
// degrading into the generic "completed without certified artifact" timeout.
func TestClipRenderExecutorPropagatesRetryError(t *testing.T) {
	rec := &storeRecorder{present: map[string][]byte{}, putBodies: map[string][]byte{}}
	srv := httptest.NewServer(http.HandlerFunc(rec.handler))
	defer srv.Close()
	t.Setenv("RENDERINGGEN_STORE_URL", srv.URL)

	q := &fakeClipQueue{
		submitErr: renderqueue.ErrJobExists,
		result:    queueclient.Job{State: queueclient.StateFailed},
		retryErr:  errors.New("queue retry unavailable"),
	}
	executor, err := NewClipRenderExecutor(q)
	if err != nil {
		t.Fatal(err)
	}
	plan := validClipPlan(t)
	if err = executor.Submit(context.Background(), plan); err == nil {
		t.Fatal("expected the queue retry failure to propagate")
	}
	if !strings.Contains(err.Error(), "retry failed for clip-1") || !strings.Contains(err.Error(), "queue retry unavailable") {
		t.Fatalf("retry error lost its cause: %v", err)
	}
	if q.retries != 1 {
		t.Fatalf("Retry calls = %d, want 1", q.retries)
	}
}

// TestClipRenderExecutorSettleSplitsAdmissionWaitFromEngineService pins the
// attribution the clip.render report needed most: a settle wall that takes 40 s
// for a clip whose engine render is 8 s must be explainable. Two waits are
// summed into chronon_queue_wait_ms (the queue held the job with no free
// worker, plus the renderer's own prep->GPU lane rendezvous), and the engine
// service wall is projected from Chronon's own measurement.
func TestClipRenderExecutorSettleSplitsAdmissionWaitFromEngineService(t *testing.T) {
	queuedAt := time.Date(2026, 9, 13, 19, 59, 28, 342_453_000, time.UTC)
	startedAt := queuedAt.Add(4_247 * time.Millisecond)     // no free worker:  4.2 s
	completedAt := startedAt.Add(36_710 * time.Millisecond) // renderer service: 36.7 s
	q := &fakeClipQueue{result: queueclient.Job{
		State:       queueclient.StateCompleted,
		QueuedAt:    queuedAt,
		StartedAt:   startedAt,
		CompletedAt: completedAt,
		Artifact: &queueclient.Artifact{
			ArtifactHash: strings.Repeat("a", 64), ArtifactURL: "https://store/out.mp4",
			SizeBytes: 1024, Width: 1920, Height: 1080, FPSNum: 24, FPSDen: 1, DurationUS: 1_000_000,
			Backend: "chronon_vulkan", CopyEligible: true, Codec: "h264", CodecProfile: "High",
			Container: "mov,mp4,m4a,3gp,3g2,mj2", PixelFormat: "yuv420p", AudioStreams: 1,
			OutputFacts: &queueclient.OutputFacts{
				Container: "mov,mp4,m4a,3gp,3g2,mj2", VideoCodec: "h264", VideoProfile: "High",
				PixelFormat: "yuv420p", Width: 1920, Height: 1080, FPSNum: 24, FPSDen: 1,
				VideoTimeBaseNum: 1, VideoTimeBaseDen: 12288, SARNum: 1, SARDen: 1,
				ColorRange: "tv", ColorSpace: "bt709", ColorTransfer: "bt709", ColorPrimaries: "bt709",
				KeyframeInterval: 48, AudioStreams: 1, AudioCodec: "aac",
			},
			// The renderer's own measurements: the GPU admission wait is the
			// bucket that explains the difference between the renderer's
			// service wall and the daemon's measured render.
			Metrics: map[string]float64{
				"gpu_lane_wait_ms":        27_000,
				"chronon_job_job_wall_ms": 8_201,
				"probe_ms":                1_121,
				"publish_ms":              160,
			},
		},
	}}
	executor, err := NewClipRenderExecutor(q)
	if err != nil {
		t.Fatal(err)
	}
	outcome, err := executor.Settle(context.Background(), validClipPlan(t))
	if err != nil {
		t.Fatalf("Settle() error = %v", err)
	}
	if outcome.Metrics == nil {
		t.Fatal("Settle() returned no metrics")
	}
	// 4_247 ms queue admission + 27_000 ms GPU lane rendezvous.
	if got := int64(outcome.Metrics.ChrononQueueWaitMS); got != 31_247 {
		t.Errorf("chronon_queue_wait_ms = %d, want 31247 (queue wait + lane wait)", got)
	}
	if got := int64(outcome.Metrics.ChrononServiceMS); got != 8_201 {
		t.Errorf("chronon_service_ms = %d, want 8201 (Chronon job wall)", got)
	}
	if got := int64(outcome.Metrics.ProbeMS); got != 1_121 {
		t.Errorf("probe_ms = %d, want 1121 (renderer output probe)", got)
	}
	if got := int64(outcome.Metrics.RendererOutputFinalizeMS); got != 160 {
		t.Errorf("renderer_finalize_ms = %d, want 160 (renderer output finalize)", got)
	}
}

// TestClipRenderExecutorSettleLeavesAdmissionWaitUninstrumentedWithoutTimestamps
// pins the no-fake-availability rule: a queue that does not report lifecycle
// timestamps must leave the admission wait NOT_INSTRUMENTED rather than
// reporting a fabricated 0 ms of waiting.
func TestClipRenderExecutorSettleLeavesAdmissionWaitUninstrumentedWithoutTimestamps(t *testing.T) {
	q := &fakeClipQueue{result: queueclient.Job{
		State: queueclient.StateCompleted,
		Artifact: &queueclient.Artifact{
			ArtifactHash: strings.Repeat("a", 64), ArtifactURL: "https://store/out.mp4",
			SizeBytes: 1024, Width: 1920, Height: 1080, FPSNum: 24, FPSDen: 1, DurationUS: 1_000_000,
			Backend: "chronon_vulkan", CopyEligible: true, Codec: "h264", CodecProfile: "High",
			Container: "mov,mp4,m4a,3gp,3g2,mj2", PixelFormat: "yuv420p", AudioStreams: 1,
			OutputFacts: &queueclient.OutputFacts{
				Container: "mov,mp4,m4a,3gp,3g2,mj2", VideoCodec: "h264", VideoProfile: "High",
				PixelFormat: "yuv420p", Width: 1920, Height: 1080, FPSNum: 24, FPSDen: 1,
				VideoTimeBaseNum: 1, VideoTimeBaseDen: 12288, SARNum: 1, SARDen: 1,
				ColorRange: "tv", ColorSpace: "bt709", ColorTransfer: "bt709", ColorPrimaries: "bt709",
				KeyframeInterval: 48, AudioStreams: 1, AudioCodec: "aac",
			},
		},
	}}
	executor, err := NewClipRenderExecutor(q)
	if err != nil {
		t.Fatal(err)
	}
	outcome, err := executor.Settle(context.Background(), validClipPlan(t))
	if err != nil {
		t.Fatalf("Settle() error = %v", err)
	}
	if got := int64(outcome.Metrics.ChrononQueueWaitMS); got != cliprender.NotInstrumented {
		t.Errorf("chronon_queue_wait_ms = %d, want NOT_INSTRUMENTED when the queue reports no timestamps", got)
	}
}
