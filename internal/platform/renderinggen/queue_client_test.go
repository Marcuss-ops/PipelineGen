package renderinggen

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	cliprender "github.com/Marcuss-ops/PipelineGen/internal/capabilities/cliprender"
	kernelasset "github.com/Marcuss-ops/PipelineGen/internal/kernel/asset"
	renderqueue "github.com/Marcuss-ops/PipelineGen/internal/kernel/script/renderqueue"
	queueclient "github.com/Marcuss-ops/RenderingGen/queue/client"
)

func TestClientCapabilitiesReadsQueueInventory(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/capabilities" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`["overlay.effect.vignette"]`))
	}))
	defer server.Close()

	got, err := New(server.URL).Capabilities(context.Background())
	if err != nil {
		t.Fatalf("Capabilities() error = %v", err)
	}
	if len(got) != 1 || got[0] != "overlay.effect.vignette" {
		t.Fatalf("Capabilities() = %v, want [overlay.effect.vignette]", got)
	}
}

func TestToScriptArtifactKeepsSegmentCertificationIndependent(t *testing.T) {
	in := &queueclient.Artifact{ArtifactHash: "mirror", DriveFileID: "mirror-drive",
		OutputFacts: &queueclient.OutputFacts{BatchSegments: []queueclient.BatchSegmentFacts{{
			ItemID: "item", SHA256: strings.Repeat("a", 64), ArtifactURL: "http://store/item", SizeBytes: 123,
			FrameCount: 8, DurationUS: 800000, Width: 64, Height: 48, FirstFrameKeyframe: true,
			OutputFacts: &queueclient.OutputFacts{Container: "mp4", VideoCodec: "h264", FPSNum: 10, FPSDen: 1},
		}}}}
	out := mustScriptArtifact(t, in)
	if len(out.BatchSegments) != 1 {
		t.Fatal("segment lost")
	}
	ref := out.BatchSegments[0]
	if ref.ItemID != "item" || ref.Artifact.SHA256 != strings.Repeat("a", 64) || ref.Artifact.DriveFileID != "" || ref.Artifact.FPSNum != 10 || ref.Artifact.URL != "http://store/item" {
		t.Fatalf("segment inherited mirror identity or lost facts: %+v", ref.Artifact)
	}
	var facts queueclient.OutputFacts
	if err := json.Unmarshal(ref.Artifact.OutputFacts, &facts); err != nil || len(facts.BatchSegments) != 0 || facts.VideoCodec != "h264" {
		t.Fatalf("wrong per-segment facts: %+v %v", facts, err)
	}
}

func TestClientSubmitCreated(t *testing.T) {
	var gotBody json.RawMessage
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/jobs" || r.Method != http.MethodPost {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"id":"job-1"}`))
	}))
	defer srv.Close()

	client := New(srv.URL)
	if err := client.Submit(context.Background(), renderqueue.RenderQueueJob{ID: "job-1", JobType: "overlay.render"}); err != nil {
		t.Fatalf("submit: %v", err)
	}
	var body map[string]any
	if err := json.Unmarshal(gotBody, &body); err != nil {
		t.Fatalf("decode submitted body: %v", err)
	}
	if got, _ := body["job_type"].(string); got != "overlay.render" {
		t.Fatalf("wire job_type = %q, want exactly overlay.render", got)
	}
}

func TestClientSubmitExactReplayUsesQueueAtomicResult(t *testing.T) {
	var getCalls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"id":"job-1"}`))
			return
		}
		getCalls++
		http.Error(w, "GET must not classify submit replay", http.StatusInternalServerError)
	}))
	defer srv.Close()

	err := New(srv.URL).Submit(context.Background(), renderqueue.RenderQueueJob{ID: "job-1"})
	if !errors.Is(err, renderqueue.ErrJobExists) {
		t.Fatalf("atomic exact replay = %v, want ErrJobExists", err)
	}
	if getCalls != 0 {
		t.Fatalf("producer made %d GET calls after Queue confirmed replay", getCalls)
	}
}

func TestClientSubmitChangedIdentityFailsWithoutProducerRead(t *testing.T) {
	var getCalls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			http.Error(w, "idempotency_conflict: different immutable request", http.StatusConflict)
			return
		}
		getCalls++
		http.Error(w, "GET must not classify submit conflict", http.StatusInternalServerError)
	}))
	defer srv.Close()

	err := New(srv.URL).Submit(context.Background(), renderqueue.RenderQueueJob{ID: "job-1"})
	if !errors.Is(err, renderqueue.ErrRenderRequestConflict) || errors.Is(err, renderqueue.ErrJobExists) {
		t.Fatalf("changed identity error = %v, want only ErrRenderRequestConflict", err)
	}
	if getCalls != 0 {
		t.Fatalf("producer made %d GET calls after Queue reported a conflict", getCalls)
	}
}

func TestClientSubmitDuplicateIDFailsClosedWithoutProducerRead(t *testing.T) {
	var getCalls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			http.Error(w, "job_id_conflict: ID is owned by another request", http.StatusConflict)
			return
		}
		getCalls++
		http.Error(w, "GET must not classify submit conflict", http.StatusInternalServerError)
	}))
	defer srv.Close()
	err := New(srv.URL).Submit(context.Background(), renderqueue.RenderQueueJob{ID: "job-1"})
	if !errors.Is(err, renderqueue.ErrRenderRequestConflict) {
		t.Fatalf("duplicate ID error = %v, want ErrRenderRequestConflict", err)
	}
	if getCalls != 0 {
		t.Fatalf("producer made %d GET calls after Queue reported duplicate ID", getCalls)
	}
}

func TestClientSubmitBatchExactReplayUsesQueueAtomicResult(t *testing.T) {
	family := []renderqueue.RenderQueueJob{
		{ID: "anchor", JobType: "render.segment"},
		{ID: "chunk-0", JobType: "render.segment", ParentJobID: "anchor", ChunkIndex: 0, FrameRange: &renderqueue.RenderFrameRange{Start: 0, End: 48}},
	}
	var getCalls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && r.URL.Path == "/jobs/batch" {
			w.WriteHeader(http.StatusOK)
			return
		}
		getCalls++
		http.Error(w, "producer reads are forbidden", http.StatusInternalServerError)
	}))
	defer srv.Close()
	err := New(srv.URL).SubmitBatch(context.Background(), family)
	if !errors.Is(err, renderqueue.ErrJobExists) {
		t.Fatalf("atomic exact family replay = %v, want ErrJobExists", err)
	}
	if getCalls != 0 {
		t.Fatalf("producer made %d GET calls after Queue confirmed family replay", getCalls)
	}
}

func TestClientSubmitBatchChangedFamilyFailsWithoutProducerRead(t *testing.T) {
	family := []renderqueue.RenderQueueJob{
		{ID: "anchor", JobType: "render.segment"},
		{ID: "chunk-0", JobType: "render.segment", ParentJobID: "anchor", ChunkIndex: 0, FrameRange: &renderqueue.RenderFrameRange{Start: 0, End: 48}},
	}
	var getCalls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			http.Error(w, "idempotency_conflict: family differs", http.StatusConflict)
			return
		}
		getCalls++
		http.Error(w, "producer reads are forbidden", http.StatusInternalServerError)
	}))
	defer srv.Close()
	err := New(srv.URL).SubmitBatch(context.Background(), family)
	if !errors.Is(err, renderqueue.ErrRenderRequestConflict) {
		t.Fatalf("changed family error = %v, want ErrRenderRequestConflict", err)
	}
	if getCalls != 0 {
		t.Fatalf("producer made %d GET calls after Queue reported family conflict", getCalls)
	}
}

func TestClientSubmitBatchPrefetchesSharedAssetsOnce(t *testing.T) {
	assetHash := strings.Repeat("a", 64)
	assetWithoutSource := renderqueue.NewRenderQueueAsset(kernelasset.Ref{SHA256: assetHash, AssetID: "shared.mp4"}, "shared.mp4", "")
	assetWithSource := renderqueue.NewRenderQueueAsset(kernelasset.Ref{SHA256: assetHash, AssetID: "shared.mp4"}, "shared.mp4", "https://assets.example/shared.mp4")
	var calls int
	var prefetched []renderqueue.RenderQueueAsset
	prefetch := NewAssetPrefetcher(func(_ context.Context, assets []renderqueue.RenderQueueAsset) error {
		calls++
		prefetched = append(prefetched, assets...)
		return nil
	})
	var submitted bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/jobs/batch" || r.Method != http.MethodPost {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		submitted = true
		w.WriteHeader(http.StatusCreated)
	}))
	defer srv.Close()
	client := New(srv.URL)
	client.SetAssetPrefetcher(prefetch)
	family := []renderqueue.RenderQueueJob{
		{ID: "anchor", JobType: "render.segment", Assets: []renderqueue.RenderQueueAsset{assetWithoutSource}},
		{ID: "chunk-1", JobType: "render.segment", ParentJobID: "anchor", Assets: []renderqueue.RenderQueueAsset{assetWithoutSource}},
		{ID: "chunk-2", JobType: "render.segment", ParentJobID: "anchor", Assets: []renderqueue.RenderQueueAsset{assetWithSource}},
	}
	if err := client.SubmitBatch(context.Background(), family); err != nil {
		t.Fatalf("SubmitBatch: %v", err)
	}
	if calls != 1 || len(prefetched) != 1 || prefetched[0].Ref().SHA256 != assetHash {
		t.Fatalf("prefetch calls=%d assets=%d, want one call with one content address", calls, len(prefetched))
	}
	if got := prefetched[0].SourceURL; got != "https://assets.example/shared.mp4" {
		t.Fatalf("deduplicated asset source URL = %q, want hint merged from a later chunk", got)
	}
	if !submitted {
		t.Fatal("batch was not submitted after prefetch")
	}
}

func TestToScriptArtifactMapsCopyCertification(t *testing.T) {
	in := &queueclient.Artifact{
		ID:                 "art-1",
		Kind:               "video",
		StorageKey:         "overlay/2026/08/job-1/overlay.mp4",
		ArtifactURL:        "https://store/overlay.mp4",
		ArtifactHash:       "abc",
		ContentType:        "video/mp4",
		SizeBytes:          28382193,
		Width:              1920,
		Height:             1080,
		FPSNum:             30,
		FPSDen:             1,
		FrameCount:         546,
		DurationUS:         18200000,
		ProfileID:          "velox-h264-copy-v1",
		CopyEligible:       true,
		Codec:              "h264",
		CodecProfile:       "high",
		Container:          "mov,mp4,m4a,3gp,3g2,mj2",
		PixelFormat:        "yuv420p",
		AudioStreams:       1,
		ClosedGOP:          true,
		FirstFrameKeyframe: true,
	}
	got := mustScriptArtifact(t, in)
	if got == nil {
		t.Fatal("nil artifact")
	}
	if got.Container != in.Container || got.PixelFormat != in.PixelFormat || got.AudioStreams != in.AudioStreams {
		t.Fatalf("structural certification fields lost: container=%q pixel_format=%q audio_streams=%d", got.Container, got.PixelFormat, got.AudioStreams)
	}
	// The complete fact set is relayed verbatim as raw JSON (the shape is owned
	// by the rendering boundary), and must round-trip into the capability struct.
	in.OutputFacts = &queueclient.OutputFacts{VideoTimeBaseNum: 1, VideoTimeBaseDen: 12288, KeyframeInterval: 48}
	got = mustScriptArtifact(t, in)
	if len(got.OutputFacts) == 0 {
		t.Fatal("complete certified fact set was not relayed")
	}
	var facts cliprender.OutputFacts
	if err := json.Unmarshal(got.OutputFacts, &facts); err != nil {
		t.Fatalf("relayed facts are not decodable: %v", err)
	}
	if facts.KeyframeInterval != 48 || facts.VideoTimeBaseDen != 12288 {
		t.Fatalf("relayed facts corrupted: %+v", facts)
	}
	if got.ID != in.ID || got.SHA256 != in.ArtifactHash || got.ProfileID != in.ProfileID ||
		got.CopyEligible != in.CopyEligible || got.ClosedGOP != in.ClosedGOP ||
		got.FirstFrameKeyframe != in.FirstFrameKeyframe || got.Codec != in.Codec ||
		got.CodecProfile != in.CodecProfile || got.Width != in.Width ||
		got.Height != in.Height || got.FPSNum != in.FPSNum || got.FPSDen != in.FPSDen ||
		got.StorageKey != in.StorageKey || got.DurationUS != in.DurationUS ||
		got.FrameCount != in.FrameCount || got.SizeBytes != in.SizeBytes {
		t.Fatalf("artifact mapping lost fields: %+v", got)
	}
}

func TestToScriptArtifactRelaysImportItemIdentity(t *testing.T) {
	in := &queueclient.Artifact{
		Provenance: &queueclient.ArtifactProvenance{
			SchemaVersion: "renderinggen.artifact-provenance.v1",
			Protocol:      "renderinggen.overlay-import.v1",
			Producer:      "pipelinegen-map-v2",
			ItemIDs:       []string{"map-item-1"},
		},
	}
	got := mustScriptArtifact(t, in)
	var provenance queueclient.ArtifactProvenance
	if err := json.Unmarshal(got.Provenance, &provenance); err != nil {
		t.Fatalf("relayed provenance is invalid JSON: %v", err)
	}
	if provenance.Producer != "pipelinegen-map-v2" || len(provenance.ItemIDs) != 1 || provenance.ItemIDs[0] != "map-item-1" {
		t.Fatalf("import item identity lost across queue projection: %+v", provenance)
	}
}

func TestToScriptArtifactMapsAnalyticsFields(t *testing.T) {
	in := &queueclient.Artifact{
		ArtifactHash: "abc",
		Metrics:      map[string]float64{"render_ms": 900.9, "encode_ms": 300.1, "publish_ms": 12},
		DriveFileID:  "drive-file-1",
		DriveLink:    "https://drive.google.com/file/d/drive-file-1/view",
	}
	got := mustScriptArtifact(t, in)
	if got == nil {
		t.Fatal("nil artifact")
	}
	if got.RenderMS != 900 || got.EncodeMS != 300 {
		t.Fatalf("render/encode = %d/%d, want 900/300 (ms, rounded down)", got.RenderMS, got.EncodeMS)
	}
	if got.DriveFileID != "drive-file-1" || got.DriveLink != "https://drive.google.com/file/d/drive-file-1/view" {
		t.Fatalf("drive identity lost: %+v", got)
	}

	// Absent metrics map → zeros, never a panic.
	if none := mustScriptArtifact(t, &queueclient.Artifact{}); none.RenderMS != 0 || none.EncodeMS != 0 || none.DriveFileID != "" {
		t.Fatalf("empty artifact must map to zero analytics: %+v", none)
	}
}

func TestToScriptArtifactMapsRenderingGenPhaseTimings(t *testing.T) {
	in := &queueclient.Artifact{
		ArtifactHash: "abc",
		Metrics: map[string]float64{
			"render_ms":             900,
			"encode_ms":             300,
			"materialize_us":        420000,
			"overlay_compile_us":    15000,
			"probe_us":              25000,
			"sha256_us":             8000,
			"objectstore_upload_us": 31000,
			"drive_publish_ms":      240,
		},
	}
	got := mustScriptArtifact(t, in)
	if got == nil {
		t.Fatal("nil artifact")
	}
	if got.RenderMS != 900 || got.EncodeMS != 300 {
		t.Fatalf("render/encode = %d/%d, want 900/300", got.RenderMS, got.EncodeMS)
	}
	if got.MaterializeMS != 420 || got.PlanMS != 15 || got.ProbeMS != 25 || got.HashMS != 8 || got.UploadMS != 31 || got.DrivePublishMS != 240 {
		t.Fatalf("phase timings = %+v, want materialize=420 plan=15 probe=25 hash=8 upload=31 drive_publish=240", got)
	}

	// Millisecond keys win over microsecond keys when both are present.
	both := mustScriptArtifact(t, &queueclient.Artifact{Metrics: map[string]float64{"materialize_us": 500000, "materialize_ms": 999}})
	if both.MaterializeMS != 999 {
		t.Fatalf("ms key must win over us key: got %d", both.MaterializeMS)
	}

	// Missing phase keys stay zero (a missing measurement is never faked).
	none := mustScriptArtifact(t, &queueclient.Artifact{Metrics: map[string]float64{"render_ms": 10}})
	if none.MaterializeMS != 0 || none.PlanMS != 0 || none.ProbeMS != 0 || none.HashMS != 0 || none.UploadMS != 0 || none.DrivePublishMS != 0 {
		t.Fatalf("absent phases must map to zero: %+v", none)
	}
}

func TestClientGetDecodesArtifact(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/jobs/job-1" || r.Method != http.MethodGet {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"id":"job-1","state":"completed","artifact":{"id":"art-1","copy_eligible":true}}`))
	}))
	defer srv.Close()

	client := New(srv.URL)
	job, err := client.Get(context.Background(), "job-1")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if job.State != "completed" || job.Artifact == nil || job.Artifact.ID != "art-1" || !job.Artifact.CopyEligible {
		t.Fatalf("unexpected job: %+v", job)
	}
}

// TestMaterializeArtifactSendsObjectStoreToken pins the download side of the
// coordinated object-store auth: the certified artifact is served by the same
// protected store that accepted the upload, so the GET must carry the bearer
// token. Without it the store answers 401 after the GPU render already
// succeeded and the certified bytes are lost.
func TestMaterializeArtifactSendsObjectStoreToken(t *testing.T) {
	const token = "store-token"
	t.Setenv("OBJECTSTORE_TOKEN", token)
	payload := []byte("certified clip bytes")
	sum := sha256.Sum256(payload)
	hash := hex.EncodeToString(sum[:])
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer "+token {
			t.Errorf("Authorization = %q, want bearer token", got)
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		_, _ = w.Write(payload)
	}))
	defer srv.Close()

	out := filepath.Join(t.TempDir(), "result.mp4")
	if _, _, err := materializeArtifact(context.Background(), srv.URL+"/objects/"+hash, out, int64(len(payload)), hash); err != nil {
		t.Fatalf("materialize: %v", err)
	}
}

// TestMaterializeArtifactHashesStreamedBytes pins the single-pass download
// contract: the certified bytes are written to disk and hashed by the same
// copy, so the materialized file is byte-exact without a second read pass.
func TestMaterializeArtifactHashesStreamedBytes(t *testing.T) {
	payload := []byte("certified clip bytes")
	sum := sha256.Sum256(payload)
	hash := hex.EncodeToString(sum[:])
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/objects/"+hash {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(payload)
	}))
	defer srv.Close()

	out := filepath.Join(t.TempDir(), "result.mp4")
	certifiedSHA, certifiedSize, err := materializeArtifact(context.Background(), srv.URL+"/objects/"+hash, out, int64(len(payload)), hash)
	if err != nil {
		t.Fatalf("materialize: %v", err)
	}
	if certifiedSHA != hash || certifiedSize != int64(len(payload)) {
		t.Fatalf("certified digest/size = %q/%d, want %q/%d (the streaming pass must certify the bytes)", certifiedSHA, certifiedSize, hash, len(payload))
	}
	got, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("read materialized artifact: %v", err)
	}
	if string(got) != string(payload) {
		t.Fatalf("materialized bytes = %q, want %q", got, payload)
	}
}

// TestMaterializeArtifactRejectsSizeAndHashDrift pins the fail-closed
// verification even though hashing moved into the streaming copy.
func TestMaterializeArtifactRejectsSizeAndHashDrift(t *testing.T) {
	payload := []byte("certified clip bytes")
	sum := sha256.Sum256(payload)
	hash := hex.EncodeToString(sum[:])
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(payload)
	}))
	defer srv.Close()
	url := srv.URL + "/objects/" + hash

	if _, _, err := materializeArtifact(context.Background(), url, filepath.Join(t.TempDir(), "size.mp4"), int64(len(payload)+1), hash); err == nil {
		t.Fatal("size drift must fail closed")
	}
	if _, _, err := materializeArtifact(context.Background(), url, filepath.Join(t.TempDir(), "hash.mp4"), int64(len(payload)), strings.Repeat("0", 64)); err == nil {
		t.Fatal("hash drift must fail closed")
	}
}

// V28-01: materialization must publish atomically and never replace a
// different result already present at the destination path.
func TestMaterializeArtifactDoesNotReplaceDifferentDestination(t *testing.T) {
	payload := []byte("certified clip bytes")
	sum := sha256.Sum256(payload)
	hash := hex.EncodeToString(sum[:])
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(payload)
	}))
	defer srv.Close()

	out := filepath.Join(t.TempDir(), "variants", "v2", "variant.mp4")
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		t.Fatal(err)
	}
	existing := []byte("a different certified variant")
	if err := os.WriteFile(out, existing, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := materializeArtifact(context.Background(), srv.URL+"/objects/"+hash, out, int64(len(payload)), hash); err == nil {
		t.Fatal("materialize replaced a destination holding different bytes")
	}
	got, err := os.ReadFile(out)
	if err != nil || string(got) != string(existing) {
		t.Fatalf("destination mutated to %q/%v, want %q", got, err, existing)
	}
}

// V28-01: concurrent producers of the same variant converge on one complete
// file and never expose a temporary/partial file at the destination.
func TestMaterializeArtifactParallelSameVariant(t *testing.T) {
	payload := []byte("certified clip bytes for concurrent writers")
	sum := sha256.Sum256(payload)
	hash := hex.EncodeToString(sum[:])
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(payload)
	}))
	defer srv.Close()

	dir := t.TempDir()
	out := filepath.Join(dir, "variants", "v2", "parallel.mp4")
	const writers = 6
	var wg sync.WaitGroup
	errs := make(chan error, writers)
	for i := 0; i < writers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, _, err := materializeArtifact(context.Background(), srv.URL+"/objects/"+hash, out, int64(len(payload)), hash); err != nil {
				errs <- err
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("parallel materialize failed: %v", err)
	}
	got, err := os.ReadFile(out)
	if err != nil || string(got) != string(payload) {
		t.Fatalf("materialized bytes = %q/%v, want complete payload", got, err)
	}
	entries, err := os.ReadDir(filepath.Dir(out))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".part") {
			t.Fatalf("temporary part file left behind: %s", entry.Name())
		}
	}
}

// TestClientWaitTerminalMapsTerminalJob pins the adapter's event-driven wait:
// it calls the queue's job-status long poll (GET /jobs/{id}/wait) and maps the
// terminal job onto the capability's typed job, including the artifact.
func TestClientWaitTerminalMapsTerminalJob(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/jobs/job-1/wait" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"job-1","state":"completed","artifact":{"id":"art-1","artifact_hash":"abc","copy_eligible":true}}`))
	}))
	defer srv.Close()

	job, err := New(srv.URL).WaitTerminal(context.Background(), "job-1")
	if err != nil {
		t.Fatalf("wait terminal: %v", err)
	}
	if job.State != "completed" || job.Artifact == nil || job.Artifact.SHA256 != "abc" || !job.Artifact.CopyEligible {
		t.Fatalf("unexpected terminal job: %+v", job)
	}
}

func TestQueueAssetMappingPreservesSourceURL(t *testing.T) {
	input := []renderqueue.RenderQueueAsset{{
		SHA256:    "abc",
		URL:       "assets/semantic/person_matt.jpg",
		SourceURL: "https://cdn.example/matt.jpg",
	}}

	wire := toQueueAssets(input)
	if len(wire) != 1 || wire[0].LogicalPath != input[0].URL || wire[0].SourceURL != input[0].SourceURL {
		t.Fatalf("wire asset = %+v, source URL was not preserved", wire)
	}

	roundTrip := fromQueueAssets(wire)
	if len(roundTrip) != 1 || roundTrip[0].SourceURL != input[0].SourceURL {
		t.Fatalf("round-trip asset = %+v, source URL was not preserved", roundTrip)
	}
}

// TestToScriptJobCarriesQueueLifecycleTimestamps pins the wire projection the
// settle phase needs to attribute a remote render's wall: the queue owns
// queued/started/completed, and dropping them (as the projection used to) made
// "the job waited 4 s for a free worker" indistinguishable from render work.
func TestToScriptJobCarriesQueueLifecycleTimestamps(t *testing.T) {
	queuedAt := time.Date(2026, 9, 13, 19, 59, 28, 342_453_000, time.UTC)
	startedAt := queuedAt.Add(4 * time.Second)
	completedAt := startedAt.Add(37 * time.Second)
	got := mustScriptJob(t, queueclient.Job{
		ID:          "clip-1",
		State:       queueclient.StateCompleted,
		QueuedAt:    queuedAt,
		StartedAt:   startedAt,
		CompletedAt: completedAt,
	})
	if !got.QueuedAt.Equal(queuedAt) || !got.StartedAt.Equal(startedAt) || !got.CompletedAt.Equal(completedAt) {
		t.Fatalf("queue lifecycle timestamps lost: queued=%v started=%v completed=%v",
			got.QueuedAt, got.StartedAt, got.CompletedAt)
	}
	// A queue that reports nothing must stay zero-valued — never a synthesized
	// timestamp, which would fabricate a measurement out of thin air.
	blank := mustScriptJob(t, queueclient.Job{ID: "clip-2", State: queueclient.StatePending})
	if !blank.QueuedAt.IsZero() || !blank.StartedAt.IsZero() || !blank.CompletedAt.IsZero() {
		t.Fatalf("absent timestamps became %v/%v/%v", blank.QueuedAt, blank.StartedAt, blank.CompletedAt)
	}
}

// BenchmarkClientSubmit measures the submit path over a loopback queue:
// request encoding, HTTP POST, and the 201 response classification.
func BenchmarkClientSubmit(b *testing.B) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"id":"job-1"}`))
	}))
	defer srv.Close()

	client := New(srv.URL)
	job := renderqueue.RenderQueueJob{ID: "job-1", JobType: "overlay.render"}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := client.Submit(context.Background(), job); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkClientGet measures the poll primitive: GET /jobs/{id} and the
// queue-to-script projection of a completed artifact.
func BenchmarkClientGet(b *testing.B) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"id":"job-1","state":"completed","artifact":{"id":"art-1","copy_eligible":true}}`))
	}))
	defer srv.Close()

	client := New(srv.URL)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := client.Get(context.Background(), "job-1"); err != nil {
			b.Fatal(err)
		}
	}
}

func TestRetryCoalescesFailedJobAndRechecksState(t *testing.T) {
	var mu sync.Mutex
	posts := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/jobs/shared":
			state := "failed"
			if posts > 0 {
				state = "pending"
			}
			_ = json.NewEncoder(w).Encode(map[string]string{"id": "shared", "state": state})
		case r.Method == http.MethodPost && r.URL.Path == "/jobs/shared/retry":
			posts++
			w.WriteHeader(http.StatusOK)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	client := New(srv.URL)
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := client.Retry(context.Background(), "shared"); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if err := client.Retry(context.Background(), "shared"); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	if posts != 1 {
		t.Fatalf("retry POSTs=%d", posts)
	}
}
