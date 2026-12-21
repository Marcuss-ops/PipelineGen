package scriptgeneration

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	capmodel "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays/model"

	capabilityaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	kernelaudio "github.com/Marcuss-ops/PipelineGen/internal/kernel/audio"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
	mediadomain "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/script/finaljob"
)

func TestFinalJobObjectPublicationChecksAvailabilityOnce(t *testing.T) {
	const body = "known object bytes"
	sha := digest.SHA256String(body)
	var heads, puts atomic.Int32
	var present atomic.Bool
	store := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/objects/"+sha {
			http.Error(w, "unexpected object", http.StatusNotFound)
			return
		}
		switch r.Method {
		case http.MethodHead:
			heads.Add(1)
			if !present.Load() {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Length", fmt.Sprint(len(body)))
		case http.MethodPut:
			puts.Add(1)
			data, err := io.ReadAll(r.Body)
			if err != nil || string(data) != body {
				http.Error(w, "incorrect bytes", http.StatusBadRequest)
				return
			}
			present.Store(true)
			w.WriteHeader(http.StatusCreated)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	defer store.Close()
	t.Setenv("RENDERINGGEN_STORE_URL", store.URL)
	t.Setenv("OBJECTSTORE_PUBLIC_URL", "https://objects.example")
	t.Setenv("OBJECTSTORE_SIGNING_SECRET", strings.Repeat("s", 32))
	t.Setenv("OBJECTSTORE_TOKEN", "")
	path := filepath.Join(t.TempDir(), "fragment")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	present.Store(true)
	ref, err := PublishFinalJobLocalObjectVerified(context.Background(), "fragment", path, sha, int64(len(body)))
	if err != nil || ref["asset_id"] != sha || heads.Load() != 1 {
		t.Fatalf("existing object: ref=%v err=%v HEADs=%d", ref, err, heads.Load())
	}
	present.Store(false)
	heads.Store(0)
	if _, err := PublishFinalJobLocalObjectVerified(context.Background(), "fragment", path, sha, int64(len(body))); err != nil {
		t.Fatal(err)
	}
	if heads.Load() != 2 || puts.Load() != 1 {
		t.Fatalf("upload: HEADs=%d PUTs=%d, want 2 and 1", heads.Load(), puts.Load())
	}
}

// TestFinalJobLocalPublicationUsesCertifiedIdentity pins the verified entry
// point's contract: the caller has already named these exact bytes, so the
// publisher must upload them without re-reading the local file to hash it.
// The permissive fake store accepts the body; a re-hash would reject it before
// the PUT. The real store remains the authoritative content-address check.
func TestFinalJobLocalPublicationUsesCertifiedIdentity(t *testing.T) {
	body := []byte("local bytes whose identity the caller already certified")
	sha := digest.SHA256String("a different identity accepted only by the fake store")
	var heads, puts atomic.Int32
	var present atomic.Bool
	store := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/objects/"+sha {
			http.NotFound(w, r)
			return
		}
		switch r.Method {
		case http.MethodHead:
			heads.Add(1)
			if !present.Load() {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Length", fmt.Sprint(len(body)))
		case http.MethodPut:
			puts.Add(1)
			_, _ = io.Copy(io.Discard, r.Body)
			present.Store(true)
			w.WriteHeader(http.StatusCreated)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	defer store.Close()
	t.Setenv("RENDERINGGEN_STORE_URL", store.URL)
	t.Setenv("OBJECTSTORE_PUBLIC_URL", "https://objects.example")
	t.Setenv("OBJECTSTORE_SIGNING_SECRET", strings.Repeat("s", 32))
	t.Setenv("OBJECTSTORE_TOKEN", "")
	path := filepath.Join(t.TempDir(), "fragment")
	if err := os.WriteFile(path, body, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := PublishFinalJobLocalObjectVerified(context.Background(), "fragment", path, sha, int64(len(body))); err != nil {
		t.Fatalf("verified publication: %v", err)
	}
	if puts.Load() != 1 || heads.Load() != 2 {
		t.Fatalf("PUTs=%d HEADs=%d, want 1 and 2 (probe, upload, verification)", puts.Load(), heads.Load())
	}
}

// TestFinalJobLocalObjectProbeMissIsNotRepeated pins the other half of the
// publication contract: when the availability probe misses and the local bytes
// cannot be certified, the rejection happens after ONE HEAD and before any PUT.
// The old path repeated the probe inside the upload helper, paying two
// round-trips to learn the same absence.
func TestFinalJobLocalObjectProbeMissIsNotRepeated(t *testing.T) {
	var heads, puts atomic.Int32
	store := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodHead:
			heads.Add(1)
			http.NotFound(w, r)
		case http.MethodPut:
			puts.Add(1)
			w.WriteHeader(http.StatusCreated)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	defer store.Close()
	t.Setenv("RENDERINGGEN_STORE_URL", store.URL)
	t.Setenv("OBJECTSTORE_PUBLIC_URL", "https://objects.example")
	t.Setenv("OBJECTSTORE_SIGNING_SECRET", strings.Repeat("s", 32))
	t.Setenv("OBJECTSTORE_TOKEN", "")

	path := filepath.Join(t.TempDir(), "fragment")
	if err := os.WriteFile(path, []byte("not the certified bytes"), 0o600); err != nil {
		t.Fatal(err)
	}
	sha := digest.SHA256String("the certified bytes")
	if _, err := PublishFinalJobLocalObject(context.Background(), "fragment", path, sha, int64(len("the certified bytes"))); err == nil {
		t.Fatal("local publication accepted bytes that do not match the certificate")
	}
	if heads.Load() != 1 || puts.Load() != 0 {
		t.Fatalf("HEADs=%d PUTs=%d, want 1 and 0", heads.Load(), puts.Load())
	}
}

type finalJobPayloadResolver struct{}

func finalJobTestRuntimeAsset(values map[string]any) finaljob.RuntimeAssetV1 {
	asset, err := finaljob.RuntimeAssetFromMap(values)
	if err != nil {
		panic(err)
	}
	return asset
}

func (finalJobPayloadResolver) ResolveFinalJobAsset(context.Context, string) (FinalJobRuntimeAssetV1, error) {
	return finalJobTestRuntimeAsset(map[string]any{"asset_id": "drive-asset", "drive_file_id": "drive-asset", "url": "velox-drive://drive-asset", "sha256": strings.Repeat("b", 64), "size_bytes": int64(20), "duration_ms": int64(2000)}), nil
}

func certifiedPhraseVideoArtifact() *RenderArtifact {
	return &RenderArtifact{
		ID: "phrase-video", Kind: "video", DriveFileID: "phrase-drive-id",
		SHA256: strings.Repeat("c", 64), MimeType: "video/mp4", SizeBytes: 500,
		DurationUS: 5_000_000, FrameCount: 120, FPSNum: 24, FPSDen: 1, CopyEligible: true,
	}
}

// manifestContentHash returns distinct canonical content hashes for fixture
// manifest entries (the model enforces one content one overlay).
func manifestContentHash(seed int) string {
	return fmt.Sprintf("%064x", seed+1)
}

// manifestOverlayRender builds the RenderReference the manifest-timeline path
// produces: ONE certified timeline artifact plus the typed manifest, with one
// identity row per voice (no per-item artifacts).
func manifestOverlayRender(items []capmodel.OverlayItem, artifact *RenderArtifact) *RenderReference {
	entries := make([]capmodel.OverlayManifestEntry, 0, len(items))
	rows := make([]OverlayItemRenderReference, 0, len(items))
	for index, item := range items {
		entries = append(entries, capmodel.OverlayManifestEntry{
			ItemID: item.ID, Track: index,
			InUS: item.StartUSValue(), OutUS: item.EndUSValue(),
			ContentHash: manifestContentHash(index),
		})
		rows = append(rows, OverlayItemRenderReference{ItemID: item.ID, JobID: "manifest-job", Status: "SUCCEEDED", BatchID: "manifest-batch"})
	}
	manifest := capmodel.OverlayManifest{
		SchemaVersion:  capmodel.SchemaVersionManifest,
		PlanID:         "plan-manifest",
		VideoID:        "run-manifest",
		TimelineSHA256: strings.ToLower(strings.TrimSpace(artifact.SHA256)),
		Entries:        entries,
	}
	return &RenderReference{JobID: "manifest-job", Status: "SUCCEEDED", Artifact: artifact, Items: rows, Manifest: &manifest}
}

func decodeFinalJobPlanForTest(t *testing.T, payload map[string]any) finalJobCompiledPlan {
	t.Helper()
	raw, ok := payload["compiled_render_plan_json"].(string)
	if !ok || raw == "" {
		t.Fatalf("compiled_render_plan_json = %#v, want a non-empty v2 plan", payload["compiled_render_plan_json"])
	}
	var plan finalJobCompiledPlan
	if err := json.Unmarshal([]byte(raw), &plan); err != nil {
		t.Fatalf("decode compiled render plan: %v", err)
	}
	return plan
}

// concreteStockBinding models the stockpipeline handoff: one selected Drive
// asset and the exact scene window. The Producer never chooses the file or the
// window; it only carries these fields into the plan.
func concreteStockBinding(id string, startMS, endMS int64) *scriptpkg.StockBinding {
	return &scriptpkg.StockBinding{
		AssetID: id, DriveLink: "https://drive.google.com/file/d/" + id + "/view",
		StartMs: startMS, EndMs: endMS, DurationMs: endMS - startMS,
	}
}

func phraseOnlyFinalJobResult(sceneID string) *GenerateResult {
	artifact := certifiedPhraseVideoArtifact()
	item := capmodel.OverlayItem{ID: "phrase-item", SceneID: sceneID, Kind: "text_phrase", TemplateID: "IMPORTANT_PHRASE", Text: "Garlasco, provincia di Pavia.", StartUS: 0, DurationUS: 5_000_000}
	return &GenerateResult{

		Scenes:        []Scene{{ID: sceneID, Text: map[Language]string{"it": "Garlasco, provincia di Pavia."}}},
		OverlayPlan:   &capmodel.OverlayPlan{SchemaVersion: capmodel.SchemaVersionPlan, PlanID: "plan-phrase", VideoID: "run-phrase", Width: 1920, Height: 1080, FPSNum: 24, FPSDen: 1, Items: []capmodel.OverlayItem{item}},
		OverlayRender: manifestOverlayRender([]capmodel.OverlayItem{item}, artifact), AudioOutput: AudioOutput{CanonicalTimeline: &capabilityaudio.CanonicalTimeline{DurationUS: 5_000_000, Segments: []capabilityaudio.TimelineSegment{{ID: sceneID, DurationUS: 5_000_000}}},
			FinalAudio: certifiedFinalAudio(5000)},
	}
}

func TestBuildFinalJobPayloadsUsesPublishedPhraseVideoForPhraseOnlyScene(t *testing.T) {
	result := phraseOnlyFinalJobResult("scene-phrase")
	pre, finalize, err := BuildFinalJobPayloads(context.Background(), "run-phrase", GenerateRequest{Title: "Garlasco", SourceLanguage: "it"}, result, finalJobPayloadResolver{})
	if err != nil {
		t.Fatalf("BuildFinalJobPayloads: %v", err)
	}
	plan := decodeFinalJobPlanForTest(t, pre)
	if len(plan.VideoTracks) != 1 || len(plan.VideoTracks[0].Segments) != 1 {
		t.Fatalf("compiled phrase plan tracks = %#v, want one phrase-video segment", plan.VideoTracks)
	}
	segment := plan.VideoTracks[0].Segments[0]
	if segment.AssetID != "phrase-video" || segment.FrameCount != 120 || segment.SourceInUS != 0 {
		t.Fatalf("compiled phrase segment = %+v, want the certified 5s timeline video", segment)
	}
	var phraseAsset *finalJobPlanAsset
	for i := range plan.Assets {
		if plan.Assets[i].AssetID == "phrase-video" {
			phraseAsset = &plan.Assets[i]
			break
		}
	}
	if phraseAsset == nil || phraseAsset.SHA256 != strings.Repeat("c", 64) {
		t.Fatalf("compiled phrase assets = %+v, want certified phrase-video identity", plan.Assets)
	}
	assets := finalize["runtime_assets"].([]any)
	roles := map[string]int{}
	for _, raw := range assets {
		roles[raw.(map[string]any)["role"].(string)]++
	}
	if roles["clip"] != 1 || roles["final_audio"] != 1 || roles["overlay_timeline"] != 1 {
		t.Fatalf("runtime_assets = %#v, want phrase video, final audio, and its timeline reference", assets)
	}
	runtimePayload := finalize["runtime_payload"].(map[string]any)
	overlays := runtimePayload["overlays"].([]any)
	if len(overlays) != 0 {
		t.Fatalf("finalize overlays = %#v, want consumed phrase video omitted to avoid rendering its animation twice", overlays)
	}
	manifest, ok := runtimePayload["overlay_manifest"].(map[string]any)
	if !ok {
		t.Fatalf("finalize overlay_manifest = %#v, want the typed manifest document", runtimePayload["overlay_manifest"])
	}
	if entries := manifest["entries"].([]any); len(entries) != 0 {
		t.Fatalf("manifest entries = %#v, want the consumed phrase omitted from placement", entries)
	}
}

func TestBuildFinalJobPayloadsDropsFullyReplacedStockFromRuntimeAssets(t *testing.T) {
	result := phraseOnlyFinalJobResult("scene-phrase")
	result.Scenes[0].Stock = concreteStockBinding("drive-asset-5000", 0, 5000)
	pre, finalize, err := BuildFinalJobPayloads(context.Background(), "run-phrase", GenerateRequest{
		Title: "Garlasco", SourceLanguage: "it",
	}, result, finalJobPayloadResolver{})
	if err != nil {
		t.Fatalf("BuildFinalJobPayloads: %v", err)
	}
	plan := decodeFinalJobPlanForTest(t, pre)
	if len(plan.VideoTracks) != 1 || len(plan.VideoTracks[0].Segments) != 1 || plan.VideoTracks[0].Segments[0].AssetID != "phrase-video" {
		t.Fatalf("video plan = %+v, want the phrase replacement only", plan.VideoTracks)
	}
	for _, asset := range plan.Assets {
		if strings.HasPrefix(asset.AssetID, "drive-asset") {
			t.Fatalf("covered stock remains in compiled plan assets: %+v", plan.Assets)
		}
	}
	runtimeAssets, ok := finalize["runtime_assets"].([]any)
	if !ok {
		t.Fatalf("runtime_assets = %#v, want an array", finalize["runtime_assets"])
	}
	for _, raw := range runtimeAssets {
		asset, ok := raw.(map[string]any)
		if !ok {
			t.Fatalf("runtime asset has type %T", raw)
		}
		if strings.HasPrefix(finalJobStringValue(asset["asset_id"]), "drive-asset") {
			t.Fatalf("covered stock remains in runtime asset prefetch set: %#v", runtimeAssets)
		}
	}
}

func TestFinalJobPhraseVideoRejectsUncertifiedArtifact(t *testing.T) {
	result := phraseOnlyFinalJobResult("scene-phrase")
	result.OverlayRender.Artifact = &RenderArtifact{ID: "incomplete", DriveFileID: "phrase-drive-id", MimeType: "video/mp4", CopyEligible: false}
	_, _, err := BuildFinalJobPayloads(context.Background(), "run-phrase", GenerateRequest{Title: "Garlasco", SourceLanguage: "it"}, result, finalJobPayloadResolver{})
	if err == nil || !strings.Contains(err.Error(), "not a certified downloadable video") {
		t.Fatalf("BuildFinalJobPayloads error = %v, want fail-closed uncertified phrase video", err)
	}
}

func TestFinalJobPhraseVideoWithoutPublishedTimelineStillFailsClosed(t *testing.T) {
	result := phraseOnlyFinalJobResult("scene-phrase")
	result.OverlayRender.Artifact = nil
	_, _, err := BuildFinalJobPayloads(context.Background(), "run-phrase", GenerateRequest{Title: "Garlasco", SourceLanguage: "it"}, result, finalJobPayloadResolver{})
	if err == nil || !strings.Contains(err.Error(), "no certified timeline artifact") {
		t.Fatalf("BuildFinalJobPayloads error = %v, want missing timeline artifact rejection", err)
	}
}

func TestFinalJobOverlayHandoffConsumedPhraseDoesNotDuplicateTheVideo(t *testing.T) {
	result := phraseOnlyFinalJobResult("scene-phrase")
	consumed := map[string]struct{}{"phrase-item": {}}
	overlays, manifestWire, err := finalJobOverlayHandoff(context.Background(), result, consumed, false)
	if err != nil {
		t.Fatalf("finalJobOverlayHandoff: %v", err)
	}
	if len(overlays) != 0 {
		t.Fatalf("final overlays = %#v, want consumed phrase omitted", overlays)
	}
	entries := manifestWire["entries"].([]any)
	if len(entries) != 0 {
		t.Fatalf("manifest entries = %#v, want the consumed phrase omitted from placement", entries)
	}
}

func TestFinalJobOverlayHandoffStillRejectsUncoveredItems(t *testing.T) {
	result := phraseOnlyFinalJobResult("scene-phrase")
	result.OverlayPlan.Items = append(result.OverlayPlan.Items, capmodel.OverlayItem{ID: "other-item", SceneID: "scene-phrase", Kind: "text_phrase", TemplateID: "IMPORTANT_PHRASE", Text: "Altra frase", StartUS: 0, DurationUS: 5_000_000})
	_, _, err := finalJobOverlayHandoff(context.Background(), result, map[string]struct{}{"phrase-item": {}}, false)
	if err == nil || !strings.Contains(err.Error(), `overlay "other-item" has no manifest entry`) {
		t.Fatalf("finalJobOverlayHandoff error = %v, want missing manifest entry rejection", err)
	}
}

func TestEnforceFinalJobMinimumSceneDurationBorrowsFromEarlierScene(t *testing.T) {
	scenes := typedRemoteScenes([]map[string]any{
		{"duration_seconds": 2.0},
		{"duration_seconds": 0.016},
	})

	if err := enforceFinalJobMinimumSceneDuration(scenes, 100); err != nil {
		t.Fatalf("enforceFinalJobMinimumSceneDuration: %v", err)
	}
	if got := scenes[0].DurationSeconds; got != 1.916 {
		t.Fatalf("preceding scene duration = %v, want 1.916", got)
	}
	if got := scenes[1].DurationSeconds; got != 0.1 {
		t.Fatalf("short scene duration = %v, want 0.1", got)
	}
	if got := scenes[0].DurationSeconds + scenes[1].DurationSeconds; got != 2.016 {
		t.Fatalf("adjusted total duration = %v, want 2.016", got)
	}
}

func TestTrimFinalJobSceneTailFitsVideoWithinFinalAudio(t *testing.T) {
	scenes := typedRemoteScenes([]map[string]any{{"duration_seconds": 1.0}, {"duration_seconds": 0.5}})
	if err := trimFinalJobSceneTail(scenes, 8, 100); err != nil {
		t.Fatalf("trimFinalJobSceneTail: %v", err)
	}
	if got := finalJobSceneDurationMS(scenes); got != 1492 {
		t.Fatalf("video duration = %dms, want 1492ms after trimming the 8ms surplus", got)
	}
	if got := scenes[1].DurationSeconds; got != 0.492 {
		t.Fatalf("last scene duration = %v, want 0.492s", got)
	}
}

func TestFinalJobManifestAdmitsOverlappingEntriesWithTracks(t *testing.T) {
	// Two date cards on the SAME window: the pure-manifest wire admits them
	// (both read from one artifact, so placement is idempotent) and the baked
	// z-order (track) is authoritative. The per-item handoff had to move the
	// second card out of the way for mode=replace; that scheduling is gone.
	items := []capmodel.OverlayItem{
		{ID: "date-tick", SceneID: "scene-1", Kind: "number", TemplateID: "TIMELINE_DATE_CARD", Text: "28 settembre", StartUS: 5_000_000, DurationUS: 5_000_000},
		{ID: "date-month", SceneID: "scene-1", Kind: "number", TemplateID: "TIMELINE_DATE_CARD", Text: "28 settembre 2026", StartUS: 5_000_000, DurationUS: 5_000_000},
	}
	artifact := &RenderArtifact{ID: "timeline-artifact", DriveFileID: "timeline-drive", SHA256: strings.Repeat("d", 64), SizeBytes: 100, FrameCount: 480}
	result := &GenerateResult{

		OverlayPlan:   &capmodel.OverlayPlan{FPSNum: 24, FPSDen: 1, Items: items},
		OverlayRender: manifestOverlayRender(items, artifact), AudioOutput: AudioOutput{CanonicalTimeline: &capabilityaudio.CanonicalTimeline{Segments: []capabilityaudio.TimelineSegment{{ID: "scene-1", TimelineStartUS: 0, DurationUS: 20_000_000}}}},
	}
	overlays, manifestWire, err := finalJobOverlayHandoff(context.Background(), result, nil, false)
	if err != nil {
		t.Fatalf("finalJobOverlayHandoff: %v", err)
	}
	if len(overlays) != 0 {
		t.Fatalf("final overlays = %#v, want no dedicated replace rows", overlays)
	}
	entries := manifestWire["entries"].([]any)
	if len(entries) != 2 {
		t.Fatalf("manifest entries = %d, want both date cards", len(entries))
	}
	for index, raw := range entries {
		entry := raw.(map[string]any)
		if entry["in_us"] != int64(5_000_000) || entry["out_us"] != int64(10_000_000) {
			t.Fatalf("entry %d window = %v-%v, want the rendered 5s-10s placement preserved", index, entry["in_us"], entry["out_us"])
		}
		if entry["track"] != index {
			t.Fatalf("entry %d track = %v, want z-order %d", index, entry["track"], index)
		}
	}
}

func TestFinalJobManifestKeepsRenderedWindowPastCertifiedBaseEnd(t *testing.T) {
	// A last date card can extend a little past the certified base (its scene
	// was planned against a longer source). The manifest documents the
	// RENDERED placement verbatim — clamping the emitted window would desync
	// the receipt from the artifact — and the projection clamps the tail to
	// the certified base on the worker (contract §3). An entry that STARTS
	// past the base is still fail-closed.
	item := capmodel.OverlayItem{ID: "last-date", SceneID: "scene-1", Kind: "number", StartUS: 29_939_000_000 / 24, DurationUS: 5_000_000}
	artifact := &RenderArtifact{ID: "timeline-artifact", DriveFileID: "timeline-drive", SHA256: strings.Repeat("a", 64), SizeBytes: 100, FrameCount: 719_808}
	result := &GenerateResult{
		// floor to complete frames at 24 fps
		OverlayPlan:   &capmodel.OverlayPlan{FPSNum: 24, FPSDen: 1, Items: []capmodel.OverlayItem{item}},
		OverlayRender: manifestOverlayRender([]capmodel.OverlayItem{item}, artifact), AudioOutput: AudioOutput{FinalAudio: &FinalAudioReference{DurationMS: 1_249_708}},
	}
	_, manifestWire, err := finalJobOverlayHandoff(context.Background(), result, nil, false)
	if err != nil {
		t.Fatalf("finalJobOverlayHandoff: %v", err)
	}
	entry := manifestWire["entries"].([]any)[0].(map[string]any)
	if got := entry["out_us"]; got != item.EndUSValue() {
		t.Fatalf("entry out_us = %v, want the rendered window %d preserved (worker clamps the tail)", got, item.EndUSValue())
	}
}

func TestFinalJobRejectsDedicatedRowsThatCannotFitBesideComposition(t *testing.T) {
	// A dedicated-path map keeps its own replace clip, so it must never share
	// a frame with composition frames (those belong to the timeline artifact).
	// When the scene has no free window left, the handoff fails closed before
	// any remote attempt.
	phrase := capmodel.OverlayItem{ID: "date-a", SceneID: "scene-1", Kind: "number", StartUS: 0, DurationUS: 5_000_000}
	mapItem := capmodel.OverlayItem{ID: "map-a", SceneID: "scene-1", Kind: "dynamic_map", StartUS: 0, DurationUS: 5_000_000, Map: &capmodel.MapOverlay{}}
	timeline := &RenderArtifact{ID: "timeline-artifact", DriveFileID: "timeline-drive", SHA256: strings.Repeat("f", 64), SizeBytes: 100, FrameCount: 120}
	mapArtifact := &RenderArtifact{ID: "map-artifact", DriveFileID: "map-drive", SHA256: strings.Repeat("g", 64), SizeBytes: 100, FrameCount: 120}
	result := &GenerateResult{

		OverlayPlan:   &capmodel.OverlayPlan{FPSNum: 24, FPSDen: 1, Items: []capmodel.OverlayItem{phrase, mapItem}},
		OverlayRender: manifestOverlayRender([]capmodel.OverlayItem{phrase}, timeline), AudioOutput: AudioOutput{CanonicalTimeline: &capabilityaudio.CanonicalTimeline{Segments: []capabilityaudio.TimelineSegment{{ID: "scene-1", TimelineStartUS: 0, DurationUS: 5_000_000}}}},
	}
	result.OverlayRender.Items = append(result.OverlayRender.Items, OverlayItemRenderReference{ItemID: "map-a", Status: "SUCCEEDED", Artifact: mapArtifact})
	_, _, err := finalJobOverlayHandoff(context.Background(), result, nil, false)
	if err == nil || !strings.Contains(err.Error(), `cannot fit a non-overlapping 120-frame window in scene "scene-1"`) {
		t.Fatalf("finalJobOverlayHandoff error = %v, want local no-space rejection", err)
	}
}

func TestEnforceFinalJobMinimumSceneDurationFailsWhenNoTimeCanBeBorrowed(t *testing.T) {
	scenes := typedRemoteScenes([]map[string]any{{"duration_seconds": 0.016}})
	if err := enforceFinalJobMinimumSceneDuration(scenes, 100); err == nil {
		t.Fatal("expected a short single-scene timeline to be rejected")
	}
}

func TestBuildFinalJobPayloadsRequiresPublishedOverlayAssets(t *testing.T) {
	result := &GenerateResult{

		Scenes: []Scene{{ID: "scene-1", Stock: concreteStockBinding("drive-asset-1000", 0, 1000)}},
		OverlayPlan: &capmodel.OverlayPlan{
			SchemaVersion: capmodel.SchemaVersionPlan, PlanID: "plan-1", VideoID: "run-1",
			Width: 1920, Height: 1080, FPSNum: 24, FPSDen: 1,
			Items: []capmodel.OverlayItem{{ID: "phrase-overlay", SceneID: "scene-1", TemplateID: "phrase", StartMs: 100, EndMs: 500}},
		}, AudioOutput: AudioOutput{CanonicalTimeline: &capabilityaudio.CanonicalTimeline{DurationUS: 1_000_000, Segments: []capabilityaudio.TimelineSegment{{ID: "scene-1", DurationUS: 1_000_000}}},
			FinalAudio: &FinalAudioReference{AssetID: "audio-1", DriveLink: "https://drive.google.com/file/d/audio-drive-id/view", FinalAudioSHA256: strings.Repeat("a", 64), SizeBytes: 12, DurationMS: 1000, Codec: "aac", Profile: "LC", SampleRate: 48000, Channels: 2, ChannelLayout: "stereo", FinalMix: true, CopyEligible: true}},
	}
	_, _, err := BuildFinalJobPayloads(context.Background(), "run-1", GenerateRequest{Title: "A story", SourceLanguage: "pt"}, result, finalJobPayloadResolver{})
	if err == nil || !strings.Contains(err.Error(), "no published overlay render artifacts") {
		t.Fatalf("BuildFinalJobPayloads error = %v, want missing published overlay error", err)
	}
}

func TestBuildFinalJobPayloadsStockOnlyNeverFallsBackToClip(t *testing.T) {
	result := &GenerateResult{

		Scenes: []Scene{{ID: "scene-1", Clip: &ClipReference{ID: "yt_wrong_clip"}}}, AudioOutput: AudioOutput{CanonicalTimeline: &capabilityaudio.CanonicalTimeline{DurationUS: 1000_000, Segments: []capabilityaudio.TimelineSegment{{ID: "scene-1", DurationUS: 1000_000}}},
			FinalAudio: certifiedFinalAudio(1000)},
	}
	_, _, err := BuildFinalJobPayloads(context.Background(), "run-1", GenerateRequest{Title: "A story", SourceLanguage: "pt", MediaMode: scriptpkg.MediaModeStockOnly}, result, finalJobPayloadResolver{})
	if err == nil || !strings.Contains(err.Error(), "stock_only scene") {
		t.Fatalf("BuildFinalJobPayloads error = %v, want fail-closed stock-only routing", err)
	}
}

// TestBuildFinalJobPayloadsAllStockClipsRouteToStockFolder pins the
// used-as-stock video contract: a scene whose clips are ALL stock-marked
// has no certified clip render, so its video MUST come from its stock folder
// binding — the compiled render plan carries that visual, never a clip fallback.
func TestBuildFinalJobPayloadsAllStockClipsRouteToStockFolder(t *testing.T) {
	result := &GenerateResult{

		Scenes: []Scene{{
			ID:    "scene-1",
			Clips: []*ClipReference{{ID: "stock-clip", AsStock: true, DurationUS: 10_000_000}},
			Stock: concreteStockBinding("drive-asset", 0, 2000),
		}}, AudioOutput: AudioOutput{CanonicalTimeline: &capabilityaudio.CanonicalTimeline{DurationUS: 2_000_000, Segments: []capabilityaudio.TimelineSegment{{ID: "scene-1", DurationUS: 2_000_000}}},
			FinalAudio: certifiedFinalAudio(2000)},
	}
	pre, _, err := BuildFinalJobPayloads(context.Background(), "run-1", GenerateRequest{Title: "A story", SourceLanguage: "pt"}, result, finalJobPayloadResolver{})
	if err != nil {
		t.Fatalf("BuildFinalJobPayloads: %v", err)
	}
	plan := decodeFinalJobPlanForTest(t, pre)
	if len(plan.VideoTracks) != 1 || len(plan.VideoTracks[0].Segments) != 1 || plan.VideoTracks[0].Segments[0].AssetID != "drive-asset" {
		t.Fatalf("compiled stock segments = %+v, want one whole 2s stock-folder visual and no clip fallback", plan.VideoTracks)
	}
}

// TestBuildFinalJobPayloadsKeepsTruncatedWholeFileWindowMasterOwned pins the
// stockpipeline's 500 ms tail trim: the materialized binding is shorter than
// the file it selects and still travels as a Master-owned Drive source. The
// Producer never downloads, cuts or re-encodes stock windows locally.
func TestBuildFinalJobPayloadsKeepsTruncatedWholeFileWindowMasterOwned(t *testing.T) {
	result := &GenerateResult{

		Scenes: []Scene{{ID: "scene-1", Stock: concreteStockBinding("drive-asset-4086", 0, 3586)}}, AudioOutput: AudioOutput{CanonicalTimeline: &capabilityaudio.CanonicalTimeline{DurationUS: 1_000_000, Segments: []capabilityaudio.TimelineSegment{{ID: "scene-1", DurationUS: 1_000_000}}},
			FinalAudio: certifiedFinalAudio(1000)},
	}
	_, finalize, err := BuildFinalJobPayloads(context.Background(), "run-1", GenerateRequest{Title: "A story", SourceLanguage: "pt"}, result, finalJobPayloadResolver{})
	if err != nil {
		t.Fatalf("BuildFinalJobPayloads: %v", err)
	}
	roles := map[string]int{}
	for _, raw := range finalize["runtime_assets"].([]any) {
		asset := raw.(map[string]any)
		if finalJobStringValue(asset["asset_id"]) == "drive-asset-4086" {
			roles[finalJobStringValue(asset["role"])]++
		}
	}
	if roles["stock"] != 1 || roles["clip"] != 0 {
		t.Fatalf("truncated whole-file stock roles = %#v, want the Master-owned Drive source", roles)
	}
}

// TestBuildFinalJobPayloadsSendsLongerStockSceneToMaster pins the ownership
// boundary under the CS27-05 contract: a stock scene longer than its clip stays
// Master-owned, declared as contiguous frame-exact repetitions of the bound
// window. The Master loops nothing implicitly; the Producer never downloads,
// cuts or re-encodes the window locally.
func TestBuildFinalJobPayloadsSendsLongerStockSceneToMaster(t *testing.T) {
	result := &GenerateResult{

		Scenes: []Scene{{ID: "scene-1", Stock: concreteStockBinding("drive-asset-2000", 0, 2000)}}, AudioOutput: AudioOutput{CanonicalTimeline: &capabilityaudio.CanonicalTimeline{DurationUS: 3_000_000, Segments: []capabilityaudio.TimelineSegment{{ID: "scene-1", DurationUS: 3_000_000}}},
			FinalAudio: certifiedFinalAudio(3000)},
	}
	pre, finalize, err := BuildFinalJobPayloads(context.Background(), "run-1", GenerateRequest{Title: "A story", SourceLanguage: "pt"}, result, finalJobPayloadResolver{})
	if err != nil {
		t.Fatalf("BuildFinalJobPayloads: %v", err)
	}
	plan := decodeFinalJobPlanForTest(t, pre)
	segments := plan.VideoTracks[0].Segments
	if len(segments) != 2 {
		t.Fatalf("stock segments = %d (%+v), want the bound window repeated over the 3s scene", len(segments), segments)
	}
	wantFrames := []int64{48, 24}
	wantSourceUS := []int64{2_000_000, 1_000_000}
	var covered int64
	for i, segment := range segments {
		if segment.AssetID != "drive-asset-2000" || segment.FrameCount != wantFrames[i] || segment.SourceDurationUS != wantSourceUS[i] {
			t.Fatalf("stock segment %d = %+v, want %d frame-exact frames over %dus", i, segment, wantFrames[i], wantSourceUS[i])
		}
		if segment.TimelineStartFrame != covered {
			t.Fatalf("stock segment %d starts at frame %d, want the contiguous %d", i, segment.TimelineStartFrame, covered)
		}
		covered += segment.FrameCount
	}
	if covered != 72 {
		t.Fatalf("stock segments cover %d frames, want the 72-frame 3s scene", covered)
	}
	roles := map[string]int{}
	for _, raw := range finalize["runtime_assets"].([]any) {
		asset := raw.(map[string]any)
		if finalJobStringValue(asset["asset_id"]) == "drive-asset-2000" {
			roles[finalJobStringValue(asset["role"])]++
		}
	}
	if roles["stock"] != 1 || roles["clip"] != 0 {
		t.Fatalf("long stock runtime roles = %#v, want the Master-owned Drive source", roles)
	}
}

// TestBuildFinalJobPayloadsLeavesPartialStockWindowsToMaster pins the other
// half of the escape hatch: a stock binding that selects a partial window is
// not the millisecond-rounded whole-file case, so it keeps travelling as a
// Master-owned Drive source.
func TestBuildFinalJobPayloadsLeavesPartialStockWindowsToMaster(t *testing.T) {
	result := &GenerateResult{

		Scenes: []Scene{{ID: "scene-1", Stock: concreteStockBinding("drive-asset-2000", 0, 500)}}, AudioOutput: AudioOutput{CanonicalTimeline: &capabilityaudio.CanonicalTimeline{DurationUS: 1_000_000, Segments: []capabilityaudio.TimelineSegment{{ID: "scene-1", DurationUS: 1_000_000}}},
			FinalAudio: certifiedFinalAudio(1000)},
	}
	_, finalize, err := BuildFinalJobPayloads(context.Background(), "run-1", GenerateRequest{Title: "A story", SourceLanguage: "pt"}, result, finalJobPayloadResolver{})
	if err != nil {
		t.Fatalf("BuildFinalJobPayloads: %v", err)
	}
	roles := map[string]int{}
	for _, raw := range finalize["runtime_assets"].([]any) {
		asset := raw.(map[string]any)
		if finalJobStringValue(asset["asset_id"]) == "drive-asset-2000" {
			roles[finalJobStringValue(asset["role"])]++
		}
	}
	if roles["stock"] != 1 || roles["clip"] != 0 {
		t.Fatalf("partial stock runtime roles = %#v, want the Master-owned Drive source", roles)
	}
}

// TestBuildFinalJobPayloadsAllStockClipsWithoutFolderFailsClosed pins the
// fail-closed half: an all-stock-marked scene with no stock folder binding
// has NO visual source at all (no certified render exists by contract), so
// the build must refuse it instead of handing the worker an uncomposable
// scene.
func TestBuildFinalJobPayloadsAllStockClipsWithoutFolderFailsClosed(t *testing.T) {
	result := &GenerateResult{

		Scenes: []Scene{{
			ID:    "scene-1",
			Clips: []*ClipReference{{ID: "stock-clip", AsStock: true, DurationUS: 10_000_000}},
		}}, AudioOutput: AudioOutput{CanonicalTimeline: &capabilityaudio.CanonicalTimeline{DurationUS: 2_000_000, Segments: []capabilityaudio.TimelineSegment{{ID: "scene-1", DurationUS: 2_000_000}}},
			FinalAudio: certifiedFinalAudio(2000)},
	}
	_, _, err := BuildFinalJobPayloads(context.Background(), "run-1", GenerateRequest{Title: "A story", SourceLanguage: "pt"}, result, finalJobPayloadResolver{})
	if err == nil || !strings.Contains(err.Error(), "has only stock-marked clips") {
		t.Fatalf("BuildFinalJobPayloads error = %v, want fail-closed all-stock routing", err)
	}
}

// TestFinalJobIntermediateClipWindowsNeverClassifiesStockAudio pins the
// overlay-publication half: a scene whose ONLY clip intents are
// stock-stamped is never reclassified as an intermediate clip window, so
// replace-mode overlays keep covering its stock video. An ordinary clip
// scene in the same shape IS classified (control).
func TestFinalJobIntermediateClipWindowsNeverClassifiesStockAudio(t *testing.T) {
	stockIntent := capabilityaudio.AudioIntent{Mode: capabilityaudio.AudioClip, ClipAssetID: "stock-clip", SourceInUS: 0, SourceDurationUS: 2_000_000, TimelineOffsetUS: 0, TimelineDurationUS: 2_000_000, UseOriginalAudio: true, StockOriginalAudio: true}
	ordinaryIntent := capabilityaudio.AudioIntent{Mode: capabilityaudio.AudioClip, ClipAssetID: "clip-1", SourceInUS: 0, SourceDurationUS: 2_000_000, TimelineOffsetUS: 0, TimelineDurationUS: 2_000_000, UseOriginalAudio: true}
	voiceover := capabilityaudio.AudioIntent{Mode: capabilityaudio.AudioVoiceover, VoiceoverAssetID: "vo-1", SourceDurationUS: 2_000_000, TimelineOffsetUS: 0, TimelineDurationUS: 2_000_000}
	stockResult := &GenerateResult{AudioOutput: AudioOutput{CanonicalTimeline: &capabilityaudio.CanonicalTimeline{DurationUS: 4_000_000, Segments: []capabilityaudio.TimelineSegment{
		{ID: "scene-0", Index: 0, TimelineStartUS: 0, DurationUS: 2_000_000, AudioIntents: []capabilityaudio.AudioIntent{voiceover}},
		{ID: "scene-1", Index: 1, TimelineStartUS: 2_000_000, DurationUS: 2_000_000, AudioIntents: []capabilityaudio.AudioIntent{voiceover, stockIntent}},
	}}}}
	if windows := finalJobIntermediateClipWindows(stockResult); len(windows) != 0 {
		t.Fatalf("stock-audio scene classified as intermediate clip window: %+v", windows)
	}
	ordinaryResult := &GenerateResult{AudioOutput: AudioOutput{CanonicalTimeline: &capabilityaudio.CanonicalTimeline{DurationUS: 4_000_000, Segments: []capabilityaudio.TimelineSegment{
		{ID: "scene-0", Index: 0, TimelineStartUS: 0, DurationUS: 2_000_000, AudioIntents: []capabilityaudio.AudioIntent{voiceover}},
		{ID: "scene-1", Index: 1, TimelineStartUS: 2_000_000, DurationUS: 2_000_000, AudioIntents: []capabilityaudio.AudioIntent{voiceover, ordinaryIntent}},
	}}}}
	windows := finalJobIntermediateClipWindows(ordinaryResult)
	if len(windows) != 1 || windows["scene-1"].StartUS != 2_000_000 {
		t.Fatalf("ordinary clip scene must stay classified, got %+v", windows)
	}
}

func (finalJobPayloadResolver) ListFinalJobStockFolder(context.Context, string) ([]FinalJobStockFile, error) {
	return []FinalJobStockFile{
		{ID: "drive-asset", Name: "stock-2000.mp4"},
		{ID: "drive-asset-5000", Name: "stock-5000.mp4"},
		{ID: "drive-asset-3900", Name: "stock-3900.mp4"},
		{ID: "drive-asset-1000", Name: "stock-1000.mp4"},
		{ID: "drive-asset-10000", Name: "stock-10000.mp4"},
		{ID: "drive-asset-15000", Name: "stock-15000.mp4"},
		{ID: "drive-asset-12000", Name: "stock-12000.mp4"},
	}, nil
}

// ResolveFinalJobStockAsset offers one whole file per common scene duration.
// The production adapter reads these durations from the saved media registry;
// the fixture does the same by parsing the id suffix.
func (finalJobPayloadResolver) ResolveFinalJobStockAsset(_ context.Context, id string) (FinalJobRuntimeAssetV1, error) {
	durationMS := int64(2000)
	sha := strings.Repeat("b", 64)
	if id == "obama-stock-db-clip" {
		// The locally-rendered stock fixture keeps the source binding's
		// registry metadata, but its visual is replaced by the Chronon render.
		durationMS = 5_000
		sha = digest.SHA256String(id)
	} else if id != "drive-asset" {
		suffix := id[strings.LastIndex(id, "-")+1:]
		value, err := strconv.ParseInt(suffix, 10, 64)
		if err != nil || value <= 0 {
			return FinalJobRuntimeAssetV1{}, fmt.Errorf("unknown stock fixture %q", id)
		}
		durationMS = value
		sha = digest.SHA256String(id)
	}
	return finalJobTestRuntimeAsset(map[string]any{
		"asset_id": id, "drive_file_id": id, "url": "velox-drive://" + id,
		"sha256": sha, "size_bytes": int64(20 + durationMS), "duration_ms": durationMS,
	}), nil
}

func (finalJobPayloadResolver) FinalJobPublishedFileSize(context.Context, string) (int64, error) {
	return 7_000_000, nil
}

// TestFinalJobAudioInputRestoresClipAudioAtFinalJobGain pins the 2026-09-30
// clip-audio fix: the remote final-job projection keeps AudioClip intents and
// stamps the restored-mix gain instead of dropping them. The delivered video
// therefore mixes the clip's original audio under narration, and the original
// GenerateResult stays untouched.
func TestFinalJobAudioInputRestoresClipAudioAtFinalJobGain(t *testing.T) {
	result := GenerateResult{Scenes: []Scene{{
		ID: "scene-1", Audio: capabilityaudio.AudioIntent{Mode: capabilityaudio.AudioClip, ClipAssetID: "stock-clip"},
		AudioIntents: []capabilityaudio.AudioIntent{
			{Mode: capabilityaudio.AudioClip, ClipAssetID: "stock-clip"},
		},
		Voiceover: map[Language]AudioReference{"pt": {ID: "vo-pt", FilePath: "/tmp/vo.mp3"}},
	}}}
	compiled := finalJobAudioInput(result, "pt")
	intents := compiled.Scenes[0].AudioIntents
	if len(intents) != 2 {
		t.Fatalf("final-job audio intents = %#v, want the restored clip plus the voiceover", intents)
	}
	var clipIntent *capabilityaudio.AudioIntent
	var voIntent *capabilityaudio.AudioIntent
	for i := range intents {
		switch intents[i].Mode {
		case capabilityaudio.AudioClip:
			clipIntent = &intents[i]
		case capabilityaudio.AudioVoiceover:
			voIntent = &intents[i]
		}
	}
	if clipIntent == nil || clipIntent.ClipAssetID != "stock-clip" {
		t.Fatalf("clip intent was dropped: %#v", intents)
	}
	if clipIntent.GainDB != kernelaudio.FinalJobRestoredClipGainDB {
		t.Fatalf("restored clip gain = %v, want %v", clipIntent.GainDB, kernelaudio.FinalJobRestoredClipGainDB)
	}
	if voIntent == nil || voIntent.VoiceoverAssetID != "vo-pt" {
		t.Fatalf("voiceover intent missing or wrong: %#v", intents)
	}
	if result.Scenes[0].AudioIntents[0].GainDB != 0 {
		t.Fatal("finalJobAudioInput mutated the original scene intents")
	}
	if result.Scenes[0].Audio.Mode != capabilityaudio.AudioClip || result.Scenes[0].Audio.GainDB != 0 {
		t.Fatal("finalJobAudioInput mutated the original scene")
	}
}

func TestFinalJobAudioInputPreservesSilentFixedMediaWithoutAddingClipAudio(t *testing.T) {
	result := GenerateResult{Scenes: []Scene{{
		ID:            "scene-intro",
		ExecutionMode: scriptpkg.SceneExecutionFixedMedia,
		FixedPlayback: &scriptpkg.FixedPlaybackPolicy{
			AudioMode:  scriptpkg.FixedPlaybackSilence,
			SourceInMS: 0, SourceOutMS: 5_000,
		},
		Clip: &ClipReference{ID: "intro-clip", SourceInMS: 0, SourceOutMS: 5_000},
		AudioIntents: []capabilityaudio.AudioIntent{{
			Mode: capabilityaudio.AudioSilence, TimelineDurationUS: 5_000_000,
		}},
	}}}

	projected := finalJobAudioInput(result, "it")
	intents := projected.Scenes[0].AudioIntents
	if len(intents) != 1 || intents[0].Mode != capabilityaudio.AudioSilence {
		t.Fatalf("silent fixed-media audio intents = %#v, want only silence", intents)
	}
	if intents[0].ClipAssetID != "" {
		t.Fatalf("silent fixed-media intent retained a clip asset: %#v", intents[0])
	}
}

func TestFinalJobAudioInputAddsIntermediateClipAudioBesideVoiceover(t *testing.T) {
	result := GenerateResult{Scenes: []Scene{{
		ID: "scene-middle", Clip: &ClipReference{
			ID: "middle-clip", DurationUS: 12_000_000, AudioPath: "/tmp/middle.mp4",
			SourceInMS: 2_000, SourceOutMS: 8_000,
		},
		Voiceover: map[Language]AudioReference{"pt": {ID: "vo-pt", FilePath: "/tmp/vo.m4a", Duration: 6}},
	}}}
	projected := finalJobAudioInput(result, "pt")
	intents := projected.Scenes[0].AudioIntents
	if len(intents) != 2 {
		t.Fatalf("intermediate clip audio intents = %#v, want clip audio and voiceover", intents)
	}
	var clip, voiceover *capabilityaudio.AudioIntent
	for i := range intents {
		switch intents[i].Mode {
		case capabilityaudio.AudioClip:
			clip = &intents[i]
		case capabilityaudio.AudioVoiceover:
			voiceover = &intents[i]
		}
	}
	if clip == nil || clip.ClipAssetID != "middle-clip" || clip.SourceInUS != 2_000_000 || clip.SourceDurationUS != 6_000_000 || !clip.UseOriginalAudio {
		t.Fatalf("intermediate clip audio window = %#v", clip)
	}
	if clip.GainDB != kernelaudio.FinalJobRestoredClipGainDB {
		t.Fatalf("intermediate clip gain = %v, want %v", clip.GainDB, kernelaudio.FinalJobRestoredClipGainDB)
	}
	if voiceover == nil || voiceover.VoiceoverAssetID != "vo-pt" {
		t.Fatalf("intermediate scene voiceover missing: %#v", intents)
	}
	_, plan, _, _, err := CompileCanonicalAudioPlanAudioOnly(projected, "pt", capabilityaudio.DefaultAudioProfile())
	if err != nil {
		t.Fatalf("compile final-job audio master: %v", err)
	}
	if len(eventsForRole(plan, capabilityaudio.TrackClipAudio)) != 1 || len(eventsForRole(plan, capabilityaudio.TrackVoiceover)) != 1 {
		t.Fatalf("compiled intermediate mix must contain both source clip and voiceover tracks: %#v", plan.Tracks)
	}
}

func TestFinalJobAudioInputLeavesStockScenesVisualOnly(t *testing.T) {
	result := GenerateResult{Scenes: []Scene{{
		ID: "scene-stock", Clip: &ClipReference{ID: "source-clip", DurationUS: 10_000_000},
		Stock:     &scriptpkg.StockBinding{AssetID: "stock-video"},
		Voiceover: map[Language]AudioReference{"pt": {ID: "vo-pt", FilePath: "/tmp/vo.m4a"}},
	}}}
	projected := finalJobAudioInput(result, "pt")
	for _, intent := range projected.Scenes[0].AudioIntents {
		if intent.Mode == capabilityaudio.AudioClip {
			t.Fatalf("stock-selected scene inherited source clip audio: %#v", intent)
		}
	}
}

// TestFinalJobAudioInputStockClipJoinsAtFullVolume pins the used-as-stock
// audio contract (payload stock_clip_ids): a stock-marked clip with no
// intent yet gains an AudioClip intent at FULL original volume (GainDB 0 +
// StockOriginalAudio) beside the generated voiceover — never dropped, never
// attenuated — even though the scene's visual comes from a stock folder.
func TestFinalJobAudioInputStockClipJoinsAtFullVolume(t *testing.T) {
	result := GenerateResult{Scenes: []Scene{{
		ID: "scene-stock", Clips: []*ClipReference{
			{ID: "stock-clip", AsStock: true, DurationUS: 10_000_000, AudioPath: "/tmp/stock.mp4", SourceInMS: 1_000, SourceOutMS: 6_000},
		},
		Stock:     &scriptpkg.StockBinding{FolderID: "folder-1"},
		Voiceover: map[Language]AudioReference{"pt": {ID: "vo-pt", FilePath: "/tmp/vo.m4a", Duration: 6}},
	}}}
	projected := finalJobAudioInput(result, "pt")
	intents := projected.Scenes[0].AudioIntents
	var clip, voiceover *capabilityaudio.AudioIntent
	for i := range intents {
		switch intents[i].Mode {
		case capabilityaudio.AudioClip:
			clip = &intents[i]
		case capabilityaudio.AudioVoiceover:
			voiceover = &intents[i]
		}
	}
	if clip == nil || clip.ClipAssetID != "stock-clip" {
		t.Fatalf("stock clip audio was dropped: %#v", intents)
	}
	if !clip.UseOriginalAudio || !clip.StockOriginalAudio {
		t.Fatalf("stock clip must stay an original-audio stream: %#v", clip)
	}
	if clip.GainDB != 0 {
		t.Fatalf("stock clip gain = %v, want full original volume (0)", clip.GainDB)
	}
	if clip.SourceInUS != 1_000_000 || clip.SourceDurationUS != 5_000_000 {
		t.Fatalf("stock clip window = [%d,%d), want the source window", clip.SourceInUS, clip.SourceInUS+clip.SourceDurationUS)
	}
	if voiceover == nil || voiceover.VoiceoverAssetID != "vo-pt" {
		t.Fatalf("scene voiceover must ride beside stock audio: %#v", intents)
	}
}

// TestFinalJobAudioInputStockIntentKeepsFullVolume pins the re-stamp path:
// a stock-marked clip that already carries an AudioClip intent (e.g. with a
// local-lane duck gain) is re-stamped to full volume + StockOriginalAudio
// instead of receiving the restored-mix gain.
func TestFinalJobAudioInputStockIntentKeepsFullVolume(t *testing.T) {
	result := GenerateResult{Scenes: []Scene{{
		ID:    "scene-stock",
		Clips: []*ClipReference{{ID: "stock-clip", AsStock: true, DurationUS: 10_000_000}},
		AudioIntents: []capabilityaudio.AudioIntent{
			{Mode: capabilityaudio.AudioClip, ClipAssetID: "stock-clip", SourceInUS: 0, SourceDurationUS: 5_000_000, TimelineOffsetUS: 0, TimelineDurationUS: 5_000_000, UseOriginalAudio: true, GainDB: kernelaudio.DuckClipBaseGainDB},
		},
		Voiceover: map[Language]AudioReference{"pt": {ID: "vo-pt", FilePath: "/tmp/vo.m4a", Duration: 6}},
	}}}
	projected := finalJobAudioInput(result, "pt")
	var clip *capabilityaudio.AudioIntent
	for i := range projected.Scenes[0].AudioIntents {
		if projected.Scenes[0].AudioIntents[i].Mode == capabilityaudio.AudioClip {
			clip = &projected.Scenes[0].AudioIntents[i]
		}
	}
	if clip == nil {
		t.Fatalf("stock clip intent was dropped: %#v", projected.Scenes[0].AudioIntents)
	}
	if !clip.StockOriginalAudio {
		t.Fatalf("stock clip intent must be stamped StockOriginalAudio: %#v", clip)
	}
	if clip.GainDB != 0 {
		t.Fatalf("stock clip gain = %v, want full original volume (0), not the restored-mix gain %v", clip.GainDB, kernelaudio.FinalJobRestoredClipGainDB)
	}
}

// TestFinalJobAudioInputStockSurvivesVoiceoverOnlyMaster is the end-to-end
// proof: projection → canonical timeline → global VOICEOVER_ONLY compile.
// The stock event must survive at full volume with the voiceover intact,
// while an ordinary clip in the same run is removed by the policy.
func TestFinalJobAudioInputStockSurvivesVoiceoverOnlyMaster(t *testing.T) {
	result := GenerateResult{Scenes: []Scene{
		{
			ID: "scene-ordinary", Index: 0,
			Clip:      &ClipReference{ID: "ordinary-clip", DurationUS: 10_000_000, AudioPath: "/tmp/ord.mp4", SourceInMS: 0, SourceOutMS: 5_000},
			Voiceover: map[Language]AudioReference{"pt": {ID: "vo-ord", FilePath: "/tmp/vo-ord.m4a", Duration: 5}},
		},
		{
			ID: "scene-stock", Index: 1,
			Clips:     []*ClipReference{{ID: "stock-clip", AsStock: true, DurationUS: 10_000_000, AudioPath: "/tmp/stock.mp4", SourceInMS: 0, SourceOutMS: 5_000}},
			Stock:     &scriptpkg.StockBinding{FolderID: "folder-1"},
			Voiceover: map[Language]AudioReference{"pt": {ID: "vo-stock", FilePath: "/tmp/vo-stock.m4a", Duration: 5}},
		},
	}}
	projected := finalJobAudioInput(result, "pt")
	timeline, _, _, _, err := CompileCanonicalAudioPlanAudioOnly(projected, "pt", capabilityaudio.DefaultAudioProfile())
	if err != nil {
		t.Fatalf("compile projected timeline: %v", err)
	}
	plan, err := capabilityaudio.CompileWithMixPolicy(timeline, capabilityaudio.DefaultAudioProfile(), kernelaudio.MixVoiceoverOnly)
	if err != nil {
		t.Fatalf("compile VOICEOVER_ONLY master: %v", err)
	}
	clips := eventsForRole(plan, capabilityaudio.TrackClipAudio)
	if len(clips) != 1 || clips[0].AssetID != "stock-clip" {
		t.Fatalf("VO-only master clip events = %+v, want only the stock clip", clips)
	}
	if clips[0].GainDB != 0 || !clips[0].StockOriginalAudio {
		t.Fatalf("stock event must stay at full volume: %+v", clips[0])
	}
	if voices := eventsForRole(plan, capabilityaudio.TrackVoiceover); len(voices) != 2 {
		t.Fatalf("both scene voiceovers must survive, got %+v", voices)
	}
}

func TestRestoreFinalJobFixedMediaAfterAudioProjection(t *testing.T) {
	result := &GenerateResult{Scenes: []Scene{{ID: "scene-intro", ExecutionMode: scriptpkg.SceneExecutionFixedMedia}}}
	projected := finalJobAudioInput(*result, "pt")
	if projected.Scenes[0].ExecutionMode.IsFixedMedia() {
		t.Fatal("audio projection should not retain the source-audio firewall")
	}
	timeline := &capabilityaudio.CanonicalTimeline{Segments: []capabilityaudio.TimelineSegment{{ID: "scene-intro"}}}
	restoreFinalJobFixedMedia(result, timeline)
	if !timeline.Segments[0].FixedMedia {
		t.Fatal("fixed-media marker was not restored for the remote payload")
	}
}

// certifiedFinalAudio is the published FINAL_AUDIO_COPY mix every final_job
// build requires, shared by the clip-only cases below.
func certifiedFinalAudio(durationMS int64) *FinalAudioReference {
	return &FinalAudioReference{
		AssetID: "audio-1", DriveLink: "https://drive.google.com/file/d/audio-drive-id/view",
		FinalAudioSHA256: strings.Repeat("a", 64), SizeBytes: 12, DurationMS: durationMS,
		Codec: "aac", Profile: "LC", SampleRate: 48000, Channels: 2, ChannelLayout: "stereo", FinalMix: true, CopyEligible: true,
	}
}

// TestBuildFinalJobPayloadsClipOnlyScenesSendTheCertifiedRenderedClip pins the
// clip-only handoff contract: the runtime receives the clip THIS pipeline
// produced (certified localized render, background + watermark + burnt
// subtitles already applied), and the unmodified source clip from the media
// library never reaches the payload.
func TestBuildFinalJobPayloadsClipOnlyScenesSendTheCertifiedRenderedClip(t *testing.T) {
	result := &GenerateResult{

		Scenes: []Scene{{ID: "scene-1", Clip: &ClipReference{ID: "yt_source_clip"}, Text: map[Language]string{"en": "Dolly lands the hotel joke."}}},
		LocalizedRenders: []LocalizedRenderResult{{
			SceneID: "scene-1", Language: "en", ClipID: "yt_source_clip", Status: "UPLOADED",
			AssetID: "derived-render-1", DriveFileID: "render-drive-1", DriveLink: "https://drive.google.com/file/d/render-drive-1/view",
			SHA256: strings.Repeat("d", 64), DurationMS: 12_000, RenderSource: "fresh_gpu",
		}}, AudioOutput: AudioOutput{CanonicalTimeline: &capabilityaudio.CanonicalTimeline{
			DurationUS: 30_000_000,
			Segments: []capabilityaudio.TimelineSegment{{
				ID: "scene-1", DurationUS: 30_000_000,
				Video:        capabilityaudio.VideoSegment{AssetID: "yt_source_clip"},
				AudioIntents: []capabilityaudio.AudioIntent{{Mode: capabilityaudio.AudioClip, ClipAssetID: "yt_source_clip", SourceDurationUS: 12_000_000, UseOriginalAudio: true}},
			}},
		},
			FinalAudio: certifiedFinalAudio(30_000)},
	}
	pre, finalize, err := BuildFinalJobPayloads(context.Background(), "run-1", GenerateRequest{Title: "Dolly", SourceLanguage: "en"}, result, finalJobPayloadResolver{})
	if err != nil {
		t.Fatalf("BuildFinalJobPayloads: %v", err)
	}
	plan := decodeFinalJobPlanForTest(t, pre)
	if len(plan.VideoTracks) != 1 || len(plan.VideoTracks[0].Segments) != 3 {
		t.Fatalf("compiled video segments = %+v, want three chunks filling the 30s scene", plan.VideoTracks)
	}
	segments := plan.VideoTracks[0].Segments
	if segments[0].AssetID != "derived-render-1" || segments[1].AssetID != "derived-render-1" || segments[2].AssetID != "derived-render-1" || segments[0].FrameCount != 288 || segments[1].FrameCount != 288 || segments[2].FrameCount != 144 {
		t.Fatalf("compiled clip segments = %+v, want 12s/12s/6s from the certified rendered clip", segments)
	}
	assets, ok := finalize["runtime_assets"].([]any)
	if !ok {
		t.Fatalf("runtime_assets = %#v, want a list", finalize["runtime_assets"])
	}
	clipRole := 0
	for _, raw := range assets {
		asset := raw.(map[string]any)
		if asset["role"] == "clip" {
			clipRole++
			if asset["asset_id"] != "derived-render-1" || asset["sha256"] != strings.Repeat("d", 64) {
				t.Errorf("runtime clip asset = %#v, want the certified rendered clip identity", asset)
			}
		}
	}
	if clipRole != 1 {
		t.Fatalf("runtime clip assets = %d, want 1", clipRole)
	}
	encoded, err := json.Marshal(map[string]any{"pre": pre, "finalize": finalize})
	if err != nil {
		t.Fatalf("marshal payloads: %v", err)
	}
	if bytes.Contains(encoded, []byte("yt_source_clip")) {
		t.Fatalf("payload still carries the unmodified source clip: %s", encoded)
	}
}

func TestBuildFinalJobPayloadsKeepsStockSourceUntouched(t *testing.T) {
	const sceneID = "scene-stock-vo"
	const sourceAsset = "obama-stock-db-clip"
	result := &GenerateResult{

		Scenes: []Scene{{
			ID: sceneID, Text: map[Language]string{"en": "Obama explains the decision and its historical context."},
			Voiceover: map[Language]AudioReference{"en": {ID: "voiceover-1"}},
			Stock:     concreteStockBinding(sourceAsset, 0, 5_000),
		}},
		LocalizedRenders: []LocalizedRenderResult{{
			SceneID: sceneID, Language: "en", ClipID: sourceAsset, Status: "UPLOADED",
			AssetID: "chronon-rendered-stock", DriveFileID: "chronon-drive-id",
			SHA256: strings.Repeat("e", 64), DurationMS: 12_000,
		}}, AudioOutput: AudioOutput{CanonicalTimeline: &capabilityaudio.CanonicalTimeline{
			DurationUS: 5_000_000,
			Segments: []capabilityaudio.TimelineSegment{{
				ID: sceneID, DurationUS: 5_000_000,
				AudioIntents: []capabilityaudio.AudioIntent{{Mode: capabilityaudio.AudioVoiceover, TimelineDurationUS: 5_000_000}},
			}},
		},
			FinalAudio: certifiedFinalAudio(5_000)},
	}
	pre, finalize, err := BuildFinalJobPayloads(context.Background(), "run-stock", GenerateRequest{
		Title: "Obama", SourceLanguage: "en", Render: scriptpkg.VideoRenderSpec{Enabled: true},
	}, result, finalJobPayloadResolver{})
	if err != nil {
		t.Fatalf("BuildFinalJobPayloads: %v", err)
	}
	plan := decodeFinalJobPlanForTest(t, pre)
	if len(plan.VideoTracks) != 1 || len(plan.VideoTracks[0].Segments) != 1 || plan.VideoTracks[0].Segments[0].AssetID != sourceAsset {
		t.Fatalf("compiled stock visual = %+v, want unchanged selected asset %q", plan.VideoTracks, sourceAsset)
	}
	for _, asset := range plan.Assets {
		if asset.AssetID == "chronon-rendered-stock" {
			t.Fatalf("localized stock render replaced original source: %+v", asset)
		}
	}
	for _, raw := range finalize["runtime_assets"].([]any) {
		if asset := raw.(map[string]any); asset["asset_id"] == "chronon-rendered-stock" {
			t.Fatalf("localized stock render replaced original source in runtime assets: %#v", asset)
		}
	}
}

// TestBuildFinalJobPayloadsClipOnlySceneWithoutRenderFailsClosed pins that a
// clip-only scene with no certified render fails the build instead of quietly
// handing the runtime the unmodified source clip.
func TestBuildFinalJobPayloadsClipOnlySceneWithoutRenderFailsClosed(t *testing.T) {
	result := &GenerateResult{

		Scenes: []Scene{{ID: "scene-1", Clip: &ClipReference{ID: "yt_source_clip"}, Text: map[Language]string{"en": "Dolly lands the hotel joke."}}}, AudioOutput: AudioOutput{CanonicalTimeline: &capabilityaudio.CanonicalTimeline{
			DurationUS: 12_000_000,
			Segments:   []capabilityaudio.TimelineSegment{{ID: "scene-1", DurationUS: 12_000_000, Video: capabilityaudio.VideoSegment{AssetID: "yt_source_clip"}}},
		},
			FinalAudio: certifiedFinalAudio(12_000)},
	}
	_, _, err := BuildFinalJobPayloads(context.Background(), "run-1", GenerateRequest{Title: "Dolly", SourceLanguage: "en"}, result, finalJobPayloadResolver{})
	if err == nil || !strings.Contains(err.Error(), "refusing to hand the unmodified source clip") {
		t.Fatalf("BuildFinalJobPayloads error = %v, want the fail-closed clip-only error", err)
	}
	if !strings.Contains(err.Error(), "phrase-only fallback did not apply") {
		t.Fatalf("BuildFinalJobPayloads error = %v, want the phrase-fallback reason for the missing clip", err)
	}
}

func TestBuildFinalJobPayloadsAllowsExplicitCertifiedSourceClipFallback(t *testing.T) {
	result := &GenerateResult{
		Scenes: []Scene{{ID: "scene-1", Clip: &ClipReference{ID: "yt_source_clip"}, Text: map[Language]string{"en": "Dolly lands the hotel joke."}}},
		AudioOutput: AudioOutput{CanonicalTimeline: &capabilityaudio.CanonicalTimeline{
			DurationUS: 12_000_000,
			Segments:   []capabilityaudio.TimelineSegment{{ID: "scene-1", DurationUS: 12_000_000, Video: capabilityaudio.VideoSegment{AssetID: "yt_source_clip"}}},
		}, FinalAudio: certifiedFinalAudio(12_000)},
	}
	pre, _, err := BuildFinalJobPayloads(context.Background(), "run-1", GenerateRequest{
		Title: "Dolly", SourceLanguage: "en", AllowOriginalSourceClipFallback: true,
	}, result, finalJobPayloadResolver{})
	if err != nil {
		t.Fatalf("BuildFinalJobPayloads with certified source fallback: %v", err)
	}
	plan := decodeFinalJobPlanForTest(t, pre)
	if len(plan.VideoTracks) != 1 || len(plan.VideoTracks[0].Segments) == 0 || plan.VideoTracks[0].Segments[0].AssetID != "drive-asset" {
		t.Fatalf("video track = %+v, want repeated placements of the resolved source clip", plan.VideoTracks)
	}
}

// fixedMediaSourcePayloadResolver returns the physical source duration for the
// intro clips. The shared fixture resolver returns 2s for every asset; using it
// here would make the plan shorter than the canonical audio.
type fixedMediaSourcePayloadResolver struct{ finalJobPayloadResolver }

func (fixedMediaSourcePayloadResolver) ResolveFinalJobAsset(ctx context.Context, id string) (FinalJobRuntimeAssetV1, error) {
	if strings.HasPrefix(id, "intro-source-clip-") {
		return finalJobTestRuntimeAsset(map[string]any{"asset_id": id, "drive_file_id": id, "url": "velox-drive://" + id,
			"sha256": digest.SHA256String(id), "size_bytes": int64(20), "duration_ms": int64(5000)}), nil
	}
	return finalJobPayloadResolver{}.ResolveFinalJobAsset(ctx, id)
}

// TestBuildFinalJobPayloadsFixedMediaPrefersTheCertifiedRenderedClip pins that a
// fixed (intro/outro) clip also prefers its certified render, while a fixed
// section declared without a render keeps the library asset.
func TestBuildFinalJobPayloadsFixedMediaPrefersTheCertifiedRenderedClip(t *testing.T) {
	result := &GenerateResult{

		// The fixed section carries no generated scene of its own; the guard
		// only requires the run to have produced scenes at all.
		Scenes: []Scene{
			{ID: "scene-intro", ExecutionMode: scriptpkg.SceneExecutionFixedMedia, Clips: []*ClipReference{
				{ID: "intro-source-clip-1", SourceInMS: 0, SourceOutMS: 5000},
				{ID: "intro-source-clip-2", SourceInMS: 0, SourceOutMS: 5000},
				{ID: "intro-source-clip-3", SourceInMS: 0, SourceOutMS: 5000},
			}},
			{ID: "scene-body", Stock: &scriptpkg.StockBinding{FolderID: "folder-1"}},
		},
		LocalizedRenders: []LocalizedRenderResult{
			{SceneID: "scene-intro", Language: "en", ClipID: "intro-source-clip-1", PlacementIndex: 0, SourceInUS: 0, SourceOutUS: 5_000_000, Status: "UPLOADED", AssetID: "derived-intro-render-1", DriveFileID: "intro-render-drive-1", SHA256: strings.Repeat("e", 64), DurationMS: 5_000},
			{SceneID: "scene-intro", Language: "en", ClipID: "intro-source-clip-2", PlacementIndex: 1, SourceInUS: 0, SourceOutUS: 5_000_000, Status: "UPLOADED", AssetID: "derived-intro-render-2", DriveFileID: "intro-render-drive-2", SHA256: strings.Repeat("f", 64), DurationMS: 5_000},
			{SceneID: "scene-intro", Language: "en", ClipID: "intro-source-clip-3", PlacementIndex: 2, SourceInUS: 0, SourceOutUS: 5_000_000, Status: "UPLOADED", AssetID: "derived-intro-render-3", DriveFileID: "intro-render-drive-3", SHA256: strings.Repeat("c", 64), DurationMS: 5_000},
		}, AudioOutput: AudioOutput{CanonicalTimeline: &capabilityaudio.CanonicalTimeline{
			DurationUS: 15_000_000,
			Segments: []capabilityaudio.TimelineSegment{{
				ID: "scene-intro", DurationUS: 15_000_000, FixedMedia: true,
				AudioIntents: []capabilityaudio.AudioIntent{
					{Mode: capabilityaudio.AudioClip, ClipAssetID: "intro-source-clip-1", SourceDurationUS: 5_000_000, TimelineDurationUS: 5_000_000},
					{Mode: capabilityaudio.AudioClip, ClipAssetID: "intro-source-clip-2", SourceDurationUS: 5_000_000, TimelineDurationUS: 5_000_000},
					{Mode: capabilityaudio.AudioClip, ClipAssetID: "intro-source-clip-3", SourceDurationUS: 5_000_000, TimelineDurationUS: 5_000_000},
				},
			}},
		},
			FinalAudio: certifiedFinalAudio(15_000)},
	}
	pre, _, err := BuildFinalJobPayloads(context.Background(), "run-1", GenerateRequest{Title: "Dolly", SourceLanguage: "en"}, result, fixedMediaSourcePayloadResolver{})
	if err != nil {
		t.Fatalf("BuildFinalJobPayloads: %v", err)
	}
	plan := decodeFinalJobPlanForTest(t, pre)
	if len(plan.VideoTracks) != 1 || len(plan.VideoTracks[0].Segments) != 3 {
		t.Fatalf("compiled fixed-media segments = %+v, want three 5s cuts", plan.VideoTracks)
	}
	segments := plan.VideoTracks[0].Segments
	if segments[0].AssetID != "derived-intro-render-1" || segments[1].AssetID != "derived-intro-render-2" || segments[2].AssetID != "derived-intro-render-3" {
		t.Fatalf("compiled fixed-media assets = %+v, want the three certified rendered intro clips", segments)
	}
	for _, segment := range segments {
		if segment.FrameCount != 120 {
			t.Errorf("fixed-media frame count = %d, want 120 frames (5s)", segment.FrameCount)
		}
	}
}

// TestFinalJobAudioInputKeepsProtectedFixedMediaAtUnity pins the audio fix for
// fixed-media hooks: they are editorial sound, not a restored-mix bed, so the
// final-job projection must not stamp them with the -10 dB restore gain.
func TestFinalJobAudioInputKeepsProtectedFixedMediaAtUnity(t *testing.T) {
	result := GenerateResult{
		Scenes: []Scene{{
			ID:            "intro-01",
			ExecutionMode: scriptpkg.SceneExecutionFixedMedia,
			AudioIntents: []capabilityaudio.AudioIntent{{
				Mode: capabilityaudio.AudioClip, ClipAssetID: "intro-clip",
				SourceDurationUS: 7_000_000, UseOriginalAudio: true,
				ProtectedOriginalAudio: true,
			}},
		}},
	}
	compiled := finalJobAudioInput(result, "it")
	for _, intent := range compiled.Scenes[0].AudioIntents {
		if intent.Mode != capabilityaudio.AudioClip {
			continue
		}
		if intent.GainDB != 0 {
			t.Fatalf("protected fixed-media clip gain = %v, want unity (0 dB)", intent.GainDB)
		}
		if !intent.ProtectedOriginalAudio {
			t.Fatal("fixed-media protection was dropped from the projected intent")
		}
		return
	}
	t.Fatalf("no projected clip intent: %+v", compiled.Scenes[0].AudioIntents)
}

// TestBuildFinalJobPayloadsFixedMediaWithoutRenderKeepsTheLibraryClip keeps the
// documented fallback honest: no render lane for a fixed section means the
// resolved library clip is still sent.
func TestBuildFinalJobPayloadsFixedMediaWithoutRenderKeepsTheLibraryClip(t *testing.T) {
	result := &GenerateResult{

		// The fake resolver reports a 2000 ms library clip: the fixed-media
		// duration comes from the resolved asset, so the certified final audio
		// and the segment agree at 2 s.

		Scenes: []Scene{{ID: "scene-body", Stock: &scriptpkg.StockBinding{FolderID: "folder-1"}}}, AudioOutput: AudioOutput{CanonicalTimeline: &capabilityaudio.CanonicalTimeline{
			DurationUS: 2_000_000,
			Segments: []capabilityaudio.TimelineSegment{{
				ID: "scene-intro", DurationUS: 2_000_000, FixedMedia: true,
				AudioIntents: []capabilityaudio.AudioIntent{{Mode: capabilityaudio.AudioClip, ClipAssetID: "intro-source-clip", SourceDurationUS: 2_000_000, UseOriginalAudio: true, ProtectedOriginalAudio: true}},
			}},
		},

			FinalAudio: certifiedFinalAudio(2_000)},
	}
	pre, _, err := BuildFinalJobPayloads(context.Background(), "run-1", GenerateRequest{Title: "Dolly", SourceLanguage: "en"}, result, finalJobPayloadResolver{})
	if err != nil {
		t.Fatalf("BuildFinalJobPayloads: %v", err)
	}
	plan := decodeFinalJobPlanForTest(t, pre)
	if len(plan.VideoTracks) != 1 || len(plan.VideoTracks[0].Segments) != 1 || plan.VideoTracks[0].Segments[0].AssetID != "drive-asset" {
		t.Fatalf("compiled fixed-media plan = %+v, want the resolved library asset", plan.VideoTracks)
	}
}

func TestBuildFinalJobPayloadsDoesNotSendSubtitlesWithStockChunks(t *testing.T) {
	result := &GenerateResult{

		Scenes: []Scene{{ID: "scene-1", Stock: concreteStockBinding("drive-asset-5000", 0, 5000)}}, AudioOutput: AudioOutput{CanonicalTimeline: &capabilityaudio.CanonicalTimeline{
			DurationUS: 5_000_000,
			Segments:   []capabilityaudio.TimelineSegment{{ID: "scene-1", DurationUS: 5_000_000}},
		},
			FinalAudio: &FinalAudioReference{AssetID: "audio-1", DriveLink: "https://drive.google.com/file/d/audio-drive-id/view", FinalAudioSHA256: strings.Repeat("a", 64), SizeBytes: 12, DurationMS: 5000, Codec: "aac", Profile: "LC", SampleRate: 48000, Channels: 2, ChannelLayout: "stereo", FinalMix: true, CopyEligible: true}},
	}
	pre, finalize, err := BuildFinalJobPayloads(context.Background(), "run-1", GenerateRequest{Title: "A story", SourceLanguage: "pt"}, result, finalJobPayloadResolver{})
	if err != nil {
		t.Fatalf("BuildFinalJobPayloads: %v", err)
	}
	plan := decodeFinalJobPlanForTest(t, pre)
	if len(plan.VideoTracks) != 1 || len(plan.VideoTracks[0].Segments) != 1 {
		t.Fatalf("compiled stock segments = %+v, want the one whole 5s stock file", plan.VideoTracks)
	}
	runtimePayload, ok := finalize["runtime_payload"].(map[string]any)
	if !ok {
		t.Fatalf("runtime_payload = %#v, want nested runtime contract", finalize["runtime_payload"])
	}
	runtimeAudio, ok := runtimePayload["runtime_audio"].(map[string]any)
	if !ok || runtimeAudio["voiceover_asset_id"] != "audio-1" || runtimeAudio["voiceover_duration_seconds"] != 5.0 {
		t.Fatalf("runtime_audio = %#v, want published final mix reference", runtimePayload["runtime_audio"])
	}
	if assets, ok := finalize["runtime_assets"].([]any); !ok || len(assets) != 2 {
		t.Fatalf("runtime_assets = %#v, want deduplicated stock plus final audio", finalize["runtime_assets"])
	} else {
		foundAudio := false
		for _, raw := range assets {
			asset, ok := raw.(map[string]any)
			if ok && asset["role"] == "final_audio" {
				foundAudio = asset["drive_file_id"] == "audio-drive-id" && asset["sha256"] == strings.Repeat("a", 64)
			}
		}
		if !foundAudio {
			t.Fatalf("runtime_assets = %#v, missing the certified Drive final audio asset", assets)
		}
	}
}

func TestBuildFinalJobPayloadsRejectsShiftedFinalAudio(t *testing.T) {
	result := &GenerateResult{

		Scenes: []Scene{{ID: "scene-1", Stock: &scriptpkg.StockBinding{FolderID: "folder-1"}}}, AudioOutput: AudioOutput{CanonicalTimeline: &capabilityaudio.CanonicalTimeline{
			DurationUS: 1_000_000,
			Segments:   []capabilityaudio.TimelineSegment{{ID: "scene-1", DurationUS: 1_000_000}},
		},
			FinalAudio: certifiedFinalAudio(1000)},
	}
	result.FinalAudio.StartPTS = 1
	_, _, err := BuildFinalJobPayloads(context.Background(), "run-1", GenerateRequest{SourceLanguage: "en"}, result, finalJobPayloadResolver{})
	if err == nil || !strings.Contains(err.Error(), "start_pts is 1, want 0") {
		t.Fatalf("BuildFinalJobPayloads error = %v, want non-zero final-audio PTS rejection", err)
	}
}

func TestBuildFinalJobPayloadsSendsDriveStockAndPublishedOverlaysToWorker(t *testing.T) {
	result := &GenerateResult{

		Scenes: []Scene{{ID: "scene-1", Stock: concreteStockBinding("drive-asset-5000", 0, 5000)}},
		OverlayPlan: &capmodel.OverlayPlan{
			SchemaVersion: capmodel.SchemaVersionPlan, PlanID: "plan-1", VideoID: "run-1",
			Width: 1920, Height: 1080, FPSNum: 24, FPSDen: 1,
			Items: []capmodel.OverlayItem{{ID: "phrase-overlay", SceneID: "scene-1", TemplateID: "phrase", StartMs: 100, EndMs: 4500, Text: "hello"}},
		},
		OverlayRender: manifestOverlayRender(
			[]capmodel.OverlayItem{{ID: "phrase-overlay", SceneID: "scene-1", TemplateID: "phrase", StartMs: 100, EndMs: 4500, Text: "hello"}},
			&RenderArtifact{ID: "overlay-1", DriveFileID: "overlay-drive-1", SHA256: strings.Repeat("d", 64), SizeBytes: 50, FrameCount: 105, CopyEligible: true},
		), AudioOutput: AudioOutput{CanonicalTimeline: &capabilityaudio.CanonicalTimeline{DurationUS: 5_000_000, Segments: []capabilityaudio.TimelineSegment{{ID: "scene-1", DurationUS: 5_000_000}}},
			FinalAudio: certifiedFinalAudio(5000)},
	}
	pre, finalize, err := BuildFinalJobPayloads(context.Background(), "run-1", GenerateRequest{Title: "A story", SourceLanguage: "pt"}, result, finalJobPayloadResolver{})
	if err != nil {
		t.Fatalf("BuildFinalJobPayloads: %v", err)
	}
	plan := decodeFinalJobPlanForTest(t, pre)
	if len(plan.VideoTracks) != 1 || len(plan.VideoTracks[0].Segments) != 3 {
		t.Fatalf("compiled video segments = %+v, want base/overlay/base timing segments", plan.VideoTracks)
	}
	segments := plan.VideoTracks[0].Segments
	if segments[0].AssetID != "drive-asset-5000" || segments[1].AssetID != "overlay-1" || segments[2].AssetID != "drive-asset-5000" {
		t.Fatalf("compiled video segments = %+v, want the whole 5s stock base around the overlay asset", segments)
	}
	runtimePayload := finalize["runtime_payload"].(map[string]any)
	overlays := runtimePayload["overlays"].([]any)
	if len(overlays) != 0 {
		t.Fatalf("finalize overlays = %#v, want no per-item rows on the pure-manifest wire", overlays)
	}
	manifest, ok := runtimePayload["overlay_manifest"].(map[string]any)
	if !ok {
		t.Fatalf("finalize overlay_manifest = %#v, want the typed manifest document", runtimePayload["overlay_manifest"])
	}
	asset := manifest["asset"].(map[string]any)
	if asset["drive_file_id"] != "overlay-drive-1" || asset["url"] != "velox-drive://overlay-drive-1" || asset["size_bytes"] != int64(50) || asset["mode"] != "replace" {
		t.Fatalf("timeline asset = %#v, want the certified Drive timeline artifact", asset)
	}
	if manifest["timeline_sha256"] != strings.Repeat("d", 64) {
		t.Fatalf("timeline_sha256 = %v, want the artifact digest", manifest["timeline_sha256"])
	}
	entries := manifest["entries"].([]any)
	if len(entries) != 1 {
		t.Fatalf("manifest entries = %d, want one placement voice", len(entries))
	}
	entry := entries[0].(map[string]any)
	if entry["item_id"] != "phrase-overlay" || entry["in_us"] != int64(100_000) || entry["out_us"] != int64(4_500_000) {
		t.Fatalf("manifest entry = %#v, want the phrase window on the plan clock", entry)
	}
	for _, raw := range finalize["runtime_assets"].([]any) {
		if raw.(map[string]any)["role"] == "final_composite" {
			t.Fatal("payload contains locally precomposed stock media")
		}
	}
}

// TestBuildFinalJobPayloadsSendsFinalAudioAndImageChainToWorker pins the
// remote boundary for the image-SFX lane: the certified final-audio master and
// an image chain's dedicated render artifact travel in the same payload. The
// chain is one visual clip, so the compiled plan must contain its artifact
// once beside the stock base.
func TestBuildFinalJobPayloadsSendsFinalAudioAndImageChainToWorker(t *testing.T) {
	chain := capmodel.OverlayItem{
		ID: "chain-image", SceneID: "scene-1", Kind: "image_chain", TemplateID: "IMAGE_CHAIN",
		StartMs: 1000, EndMs: 4000, Text: "Tim Cook",
		AssetRefs: []capmodel.OverlayAssetRef{{AssetID: "chain-asset", SHA256: strings.Repeat("e", 64)}},
		ImageLayers: []capmodel.OverlayImageLayer{
			{ID: "layer-a", AssetID: "layer-a", StartMS: 0, EndMS: 1000},
			{ID: "layer-b", AssetID: "layer-b", StartMS: 1000, EndMS: 3000},
		},
	}
	result := &GenerateResult{
		Scenes: []Scene{{ID: "scene-1", Stock: concreteStockBinding("drive-asset-5000", 0, 5000)}},
		OverlayPlan: &capmodel.OverlayPlan{
			SchemaVersion: capmodel.SchemaVersionPlan, PlanID: "plan-chain", VideoID: "run-chain",
			Width: 1920, Height: 1080, FPSNum: 24, FPSDen: 1,
			Items: []capmodel.OverlayItem{chain},
		},
		OverlayRender: &RenderReference{
			JobID: "chain-job", Status: "SUCCEEDED",
			Items: []OverlayItemRenderReference{{
				ItemID: chain.ID, JobID: "chain-job", Status: "SUCCEEDED",
				Artifact: &RenderArtifact{
					ID: "chain-render", Kind: "video", DriveFileID: "chain-drive",
					SHA256: strings.Repeat("e", 64), SizeBytes: 50, FrameCount: 72,
					DurationUS: 3_000_000, MimeType: "video/mp4", CopyEligible: true,
				},
			}},
		},
		AudioOutput: AudioOutput{
			CanonicalTimeline: &capabilityaudio.CanonicalTimeline{
				DurationUS: 5_000_000,
				Segments:   []capabilityaudio.TimelineSegment{{ID: "scene-1", DurationUS: 5_000_000}},
			},
			FinalAudio: certifiedFinalAudio(5000),
		},
	}
	pre, finalize, err := BuildFinalJobPayloads(context.Background(), "run-chain", GenerateRequest{Title: "Chain", SourceLanguage: "en"}, result, finalJobPayloadResolver{})
	if err != nil {
		t.Fatalf("BuildFinalJobPayloads: %v", err)
	}
	plan := decodeFinalJobPlanForTest(t, pre)
	if plan.FinalAudio.AssetID != "audio-1" || plan.FinalAudio.Mode != "FINAL_AUDIO_COPY" || plan.FinalAudio.DurationUS != 5_000_000 {
		t.Fatalf("compiled final audio = %+v, want the certified 5s master", plan.FinalAudio)
	}
	chainSegments := 0
	for _, segment := range plan.VideoTracks[0].Segments {
		if segment.AssetID == "chain-render" {
			chainSegments++
		}
	}
	if chainSegments != 1 {
		t.Fatalf("compiled chain segments = %d, want the image chain once beside the stock base: %+v", chainSegments, plan.VideoTracks[0].Segments)
	}
	roles := map[string]int{}
	for _, raw := range finalize["runtime_assets"].([]any) {
		roles[raw.(map[string]any)["role"].(string)]++
	}
	if roles["final_audio"] != 1 || roles["overlay"] != 1 {
		t.Fatalf("runtime assets = %#v, want final audio and the chain artifact", finalize["runtime_assets"])
	}
	runtimePayload := finalize["runtime_payload"].(map[string]any)
	overlays := runtimePayload["overlays"].([]any)
	if len(overlays) != 1 || overlays[0].(map[string]any)["id"] != chain.ID {
		t.Fatalf("finalize overlays = %#v, want the image chain row", overlays)
	}
	runtimeAudio := runtimePayload["runtime_audio"].(map[string]any)
	if runtimeAudio["voiceover_asset_id"] != "audio-1" {
		t.Fatalf("runtime audio = %#v, want the certified master identity", runtimeAudio)
	}
}

func TestFinalJobIdempotencyKeyStableAcrossLocalRunRetries(t *testing.T) {
	first := finalJobIdempotencyKey("milton-r8-request", "run-attempt-1")
	retry := finalJobIdempotencyKey("milton-r8-request", "run-attempt-2")
	if first != retry {
		t.Fatalf("retry idempotency key changed: first=%q retry=%q", first, retry)
	}
	if !strings.HasPrefix(first, "creator-77-request-") {
		t.Fatalf("request idempotency key = %q, want creator-77-request- prefix", first)
	}
	if other := finalJobIdempotencyKey("milton-r9-request", "run-attempt-2"); other == first {
		t.Fatalf("different request keys collided: %q", other)
	}
	if fallback := finalJobIdempotencyKey("", "run-attempt-2"); fallback != "creator-77-run-attempt-2" {
		t.Fatalf("empty request-key fallback = %q", fallback)
	}
}

func TestFinalJobAttemptIdempotencyKeyChangesOnlyForANewAttempt(t *testing.T) {
	plan := strings.Repeat("a", 64)
	first := finalJobAttemptIdempotencyKey("request-1", "logical-run", 1, plan)
	replay := finalJobAttemptIdempotencyKey("request-1", "logical-run", 1, plan)
	retry := finalJobAttemptIdempotencyKey("request-1", "logical-run", 2, plan)
	if first != replay {
		t.Fatalf("same-attempt key changed on replay: %q != %q", first, replay)
	}
	if first == retry {
		t.Fatalf("new remote attempt reused key %q", first)
	}
	// A resumed run rebuilds its plan, so a re-encoded overlay moves the digest
	// while the attempt number stays put. The Master rejects that reuse as
	// idempotency_key_reused/hash_mismatch, so the key must follow the payload.
	drifted := finalJobAttemptIdempotencyKey("request-1", "logical-run", 1, strings.Repeat("b", 64))
	if drifted == first {
		t.Fatalf("drifted plan reused key %q and would be refused as a hash mismatch", first)
	}
	if !strings.Contains(first, plan[:12]) {
		t.Fatalf("attempt key %q does not carry the plan digest", first)
	}
}

func TestBuildFinalJobPayloadsPlacesPostSegmentAtSceneEnd(t *testing.T) {
	result := &GenerateResult{
		Scenes: []Scene{{ID: "scene-1", Stock: concreteStockBinding("drive-asset-1000", 0, 1000)}},
		AudioOutput: AudioOutput{
			CanonicalTimeline: &capabilityaudio.CanonicalTimeline{
				DurationUS: 5_000_000,
				// The post segment is an audio coda with its own timeline
				// segment (pause-narration contract): it does not shrink the
				// narration scene, so scene-1 keeps 3 of its 5 seconds.
				Segments: []capabilityaudio.TimelineSegment{
					{ID: "scene-1", DurationUS: 3_000_000},
					{ID: "finaljob-post-segment-scene-1", DurationUS: 2_000_000,
						AudioIntents: []capabilityaudio.AudioIntent{{
							Mode: capabilityaudio.AudioClip, ClipAssetID: "post-clip",
							SourceDurationUS: 2_000_000, TimelineDurationUS: 2_000_000,
						}}},
				},
			},
			FinalAudio: certifiedFinalAudio(5000),
		},
	}
	req := GenerateRequest{
		Title: "A story", SourceLanguage: "pt",
		MediaPlan: mediadomain.MediaPlanSpec{
			Mode: mediadomain.MediaPlanModeManual,
			PostSegments: []mediadomain.PostSegmentVisualPlan{{
				SegmentID: "scene-1",
				VisualSlotPlan: mediadomain.VisualSlotPlan{
					Mode:  mediadomain.VisualSelectionManual,
					Clips: []mediadomain.VisualClip{{AssetID: "post-clip", DurationMs: 2000}},
				},
			}},
		},
	}
	pre, _, err := BuildFinalJobPayloads(context.Background(), "run-post", req, result, finalJobPayloadResolver{})
	if err != nil {
		t.Fatalf("BuildFinalJobPayloads: %v", err)
	}
	plan := decodeFinalJobPlanForTest(t, pre)
	if len(plan.VideoTracks) != 1 {
		t.Fatalf("video tracks = %+v, want the single main track", plan.VideoTracks)
	}
	segments := plan.VideoTracks[0].Segments
	// The 1s stock binding covers a 3s scene, so the CS27-05 contract repeats
	// it declaratively: three contiguous frame-exact passes, then the coda.
	if len(segments) != 4 {
		t.Fatalf("video segments = %+v, want three stock passes and the post coda", segments)
	}
	for i, segment := range segments[:3] {
		if segment.AssetID != "drive-asset-1000" || segment.FrameCount != 24 || segment.SourceDurationUS != 1_000_000 {
			t.Fatalf("stock pass %d = %+v, want 24 frame-exact frames over 1000000us", i, segment)
		}
		if segment.TimelineStartFrame != int64(i*24) {
			t.Fatalf("stock pass %d starts at frame %d, want the contiguous %d", i, segment.TimelineStartFrame, i*24)
		}
	}
	post := segments[3]
	if post.AssetID != "drive-asset" || post.TimelineStartFrame != 72 || post.FrameCount != 48 || post.SourceDurationUS != 2_000_000 {
		t.Fatalf("post coda = %+v, want the 48-frame clip at the scene end (frame 72)", post)
	}
	if plan.FinalAudio.DurationUS != 5_000_000 {
		t.Fatalf("final audio duration = %dus, want the immutable 5s master", plan.FinalAudio.DurationUS)
	}
}

// A post_segments entry that has no matching audio coda on the canonical
// timeline can never be placed, so the handoff fails closed. This is the
// current contract (the coda has its own timeline segment); the older
// "does not fit inside the scene" case no longer exists.
func TestBuildFinalJobPayloadsRejectsPostSegmentWithoutCanonicalCoda(t *testing.T) {
	result := &GenerateResult{
		Scenes: []Scene{{ID: "scene-1", Stock: concreteStockBinding("drive-asset-1000", 0, 1000)}},
		AudioOutput: AudioOutput{
			CanonicalTimeline: &capabilityaudio.CanonicalTimeline{
				DurationUS: 1_000_000,
				Segments:   []capabilityaudio.TimelineSegment{{ID: "scene-1", DurationUS: 1_000_000}},
			},
			FinalAudio: certifiedFinalAudio(1000),
		},
	}
	req := GenerateRequest{
		Title: "A story", SourceLanguage: "pt",
		MediaPlan: mediadomain.MediaPlanSpec{
			Mode: mediadomain.MediaPlanModeManual,
			PostSegments: []mediadomain.PostSegmentVisualPlan{{
				SegmentID: "scene-1",
				VisualSlotPlan: mediadomain.VisualSlotPlan{
					Mode:  mediadomain.VisualSelectionManual,
					Clips: []mediadomain.VisualClip{{AssetID: "post-clip", DurationMs: 2000}},
				},
			}},
		},
	}
	_, _, err := BuildFinalJobPayloads(context.Background(), "run-post", req, result, finalJobPayloadResolver{})
	if err == nil || !strings.Contains(err.Error(), "no clip-only coda") {
		t.Fatalf("BuildFinalJobPayloads error = %v, want a fail-closed missing-coda error", err)
	}
}

func TestFinalJobRemoteAssetReferencesOmitWorkerLocalPaths(t *testing.T) {
	ref := map[string]any{
		"asset_id": "stock-1", "drive_file_id": "drive-1",
		"url": "velox-drive://drive-1", "sha256": strings.Repeat("b", 64),
		"local_path": "/tmp/worker-only.mp4",
	}
	scene := compositeVideoScene("scene-1", 0, "stock", ref, 5000, "scene")
	stock := scene.Stock
	if _, ok := stock["local_path"]; ok {
		t.Fatalf("remote scene stock contains worker-local path: %#v", stock)
	}
	if stock["url"] != "velox-drive://drive-1" {
		t.Fatalf("remote scene stock URL = %v, want its direct Drive link", stock["url"])
	}
	var runtimeAssets []any
	appendFinalJobRuntimeAsset(&runtimeAssets, map[string]bool{}, "stock", ref)
	asset := runtimeAssets[0].(map[string]any)
	if _, ok := asset["local_path"]; ok {
		t.Fatalf("remote runtime asset contains worker-local path: %#v", asset)
	}
	if asset["url"] != "velox-drive://drive-1" {
		t.Fatalf("remote runtime asset URL = %v, want its direct Drive link", asset["url"])
	}
}
