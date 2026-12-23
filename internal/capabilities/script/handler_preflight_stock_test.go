package script

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	kernelmedia "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	"github.com/gin-gonic/gin"
)

// CS27-06 regression suite. Each case reproduces a live failure that the route
// used to answer ok=true for:
//
//	r14  stock Drive file not ingested      → ok=false, file id named
//	r12  Drive folder of another project    → explicit warning
//	r-s  clip duration vs catalog mismatch  → ok=false, both values named
//
// None of these may ever be a green preflight again.

// fakeStockReader answers the registry port per reference key.
type fakeStockReader struct {
	facts map[string]StockPreflightFact
	errs  map[string]error
}

func (f fakeStockReader) PreflightStockFacts(_ context.Context, ref StockPreflightRef) (StockPreflightFact, bool, error) {
	key := ref.ID
	if err := f.errs[key]; err != nil {
		return StockPreflightFact{}, false, err
	}
	fact, ok := f.facts[key]
	return fact, ok, nil
}

// fakeFolderReader answers the Drive folder port per folder id. It also
// implements the pool half of the port: since ticket 03 a folder binding is
// refused when the pool cannot be verified, so a name-only fixture would turn
// every folder test into a 422. The default pool is fully certified.
type fakeFolderReader struct {
	names       map[string]string
	errs        map[string]error
	poolFacts   map[string]StockPoolPreflightFact
	poolErrs    map[string]error
	poolMissing map[string]bool
}

func (f fakeFolderReader) PreflightStockFolderName(_ context.Context, folderID string) (string, bool, error) {
	if err := f.errs[folderID]; err != nil {
		return "", false, err
	}
	name, ok := f.names[folderID]
	return name, ok, nil
}

func (f fakeFolderReader) PreflightStockPool(_ context.Context, folderID string) (StockPoolPreflightFact, bool, error) {
	if err := f.poolErrs[folderID]; err != nil {
		return StockPoolPreflightFact{}, false, err
	}
	if f.poolMissing[folderID] {
		return StockPoolPreflightFact{}, false, nil
	}
	if fact, ok := f.poolFacts[folderID]; ok {
		return fact, true, nil
	}
	return StockPoolPreflightFact{DriveFiles: 1, Certified: 1}, true, nil
}

func newPreflightRouterWithStock(t *testing.T, assets AssetPreflightReader, stock StockPreflightReader, folders StockFolderPreflightReader) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	h := NewHandlerGenerate(nil, nil, nil, nil, nil)
	h.SetAssetPreflight(assets)
	h.SetStockPreflight(stock, folders)
	r := gin.New()
	r.POST("/api/script/preflight", h.Preflight)
	return r
}

func postPreflightTo(t *testing.T, router *gin.Engine, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/script/preflight", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

// preflightR14Payload is the r14 shape: one scene, one stock binding that
// references a Drive FILE directly (not a folder), and no clips at all.
const preflightR14Payload = `{
  "version": 3,
  "items": [{
    "id": "item-r14",
    "project": "de_gennaro_gratteri_compilation_20261127",
    "language": "it",
    "title": "De Gennaro Gratteri",
    "source": {"type": "text", "topic": "gratteri", "source_text": "testo di prova"},
    "script_params": {
      "target_words": 120,
      "segments": [{"id": "apertura-gratteri", "kind": "narration", "topic": "gratteri",
        "source_text": "testo di prova", "target_words": 120, "min_words": 120, "max_words": 120}]
    },
    "output": {
      "stock_enabled": "enabled",
      "stock_bindings": [{
        "index": 0, "scene_id": "scene-0", "segment_id": "apertura-gratteri",
        "drive_link": "https://drive.google.com/file/d/13Hsr2UnregisteredDriveFile/view",
        "source": "drive", "start_ms": 0, "end_ms": 5000, "fallback": false
      }]
    }
  }]
}`

// preflightR12Payload is the r12 shape: a stock_pool_slot bound to a Drive
// folder, while the item declares a completely different project.
const preflightR12Payload = `{
  "version": 3,
  "items": [{
    "id": "item-r12",
    "project": "de_gennaro_gratteri_compilation_20261127",
    "language": "it",
    "title": "De Gennaro Gratteri",
    "source": {"type": "text", "topic": "gratteri", "source_text": "testo di prova"},
    "script_params": {
      "target_words": 120,
      "segments": [{"id": "apertura-gratteri", "kind": "narration", "topic": "gratteri",
        "source_text": "testo di prova", "target_words": 120, "min_words": 120, "max_words": 120}]
    },
    "output": {
      "stock_enabled": "enabled",
      "stock_bindings": [{
        "index": 0, "scene_id": "scene-0", "segment_id": "apertura-gratteri",
        "folder_id": "1augiasOnlyFolderId001",
        "folder_link": "https://drive.google.com/drive/folders/1augiasOnlyFolderId001",
        "source": "drive", "start_ms": 0, "end_ms": 5000, "stock_pool_slot": true, "fallback": false
      }]
    }
  }]
}`

// preflightClipDurationPayload declares an editorial 53010 ms window for a clip
// whose catalog copy is 52010 ms: the one-second drift the ticket recorded.
const preflightClipDurationPayload = `{
  "version": 3,
  "items": [{
    "id": "item-duration",
    "language": "it",
    "source": {"type": "text", "topic": "gratteri", "source_text": "testo di prova"},
    "script_params": {
      "target_words": 120,
      "segments": [{"id": "scene-1", "kind": "clip", "topic": "gratteri",
        "clip_ids": ["clip-53"], "duration_ms": 53010}]
    }
  }]
}`

func TestScriptPreflightFailsWhenStockDriveFileIsNotRegistered(t *testing.T) {
	// r14: the Drive file was never ingested. The job used to pass preflight and
	// die at 85% in PUBLISHING_DOCUMENTS.
	stock := fakeStockReader{facts: map[string]StockPreflightFact{}}
	rec := postPreflightTo(t, newPreflightRouterWithStock(t, nil, stock, nil), preflightR14Payload)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{
		`"ok":false`,
		`"stock_refs":1`,
		"13Hsr2UnregisteredDriveFile",
		"has no saved media registry entry",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("body missing %q: %s", want, body)
		}
	}
}

func TestScriptPreflightAcceptsRegisteredStockDriveFile(t *testing.T) {
	ready := true
	stock := fakeStockReader{facts: map[string]StockPreflightFact{
		"13Hsr2UnregisteredDriveFile": {
			DriveFileID:      "13Hsr2UnregisteredDriveFile",
			Name:             "apertura.mp4",
			DurationUS:       5_000_000,
			SizeBytes:        1024,
			ContentSHA256Len: 64,
			// A certifiable stock source carries the measured canonical avcC;
			// all measured bitstream facts must also pass (ticket 01).
			ExtradataSHA256:    kernelmedia.CanonicalVideoExtradataSHA256,
			VideoAssemblyReady: &ready,
		},
	}}
	rec := postPreflightTo(t, newPreflightRouterWithStock(t, nil, stock, nil), preflightR14Payload)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{`"ok":true`, `"verified":true`, `"resolved":true`, `"duration_us":5000000`} {
		if !strings.Contains(body, want) {
			t.Fatalf("body missing %q: %s", want, body)
		}
	}
}

func TestScriptPreflightRejectsIncompatibleStockExtradata(t *testing.T) {
	stock := fakeStockReader{facts: map[string]StockPreflightFact{
		"13Hsr2UnregisteredDriveFile": {
			DriveFileID: "13Hsr2UnregisteredDriveFile", DurationUS: 5_000_000,
			ContentSHA256Len: 64, ExtradataSHA256: "0556bdf2" + strings.Repeat("0", 56),
		},
	}}
	rec := postPreflightTo(t, newPreflightRouterWithStock(t, nil, stock, nil), preflightR14Payload)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	for _, want := range []string{`"ok":false`, "extradata codec incompatibile", "0556bdf20000", "fee62853c6f6"} {
		if !strings.Contains(rec.Body.String(), want) {
			t.Fatalf("body missing %q: %s", want, rec.Body.String())
		}
	}
}

// The second certified lane is a valid stock source: the preflight must accept
// a measured fixed-GOP NVENC record instead of treating it as a codec defect.
func TestScriptPreflightAcceptsCertifiedNVENCStockExtradata(t *testing.T) {
	ready := true
	stock := fakeStockReader{facts: map[string]StockPreflightFact{
		"13Hsr2UnregisteredDriveFile": {
			DriveFileID: "13Hsr2UnregisteredDriveFile", DurationUS: 5_000_000,
			ContentSHA256Len: 64, ExtradataSHA256: kernelmedia.NVENCVideoExtradataSHA256,
			VideoAssemblyReady: &ready,
		},
	}}
	rec := postPreflightTo(t, newPreflightRouterWithStock(t, nil, stock, nil), preflightR14Payload)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"ok":true`) {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestScriptPreflightAcceptsCanonicalStockExtradata(t *testing.T) {
	ready := true
	stock := fakeStockReader{facts: map[string]StockPreflightFact{
		"13Hsr2UnregisteredDriveFile": {
			DriveFileID: "13Hsr2UnregisteredDriveFile", DurationUS: 5_000_000,
			ContentSHA256Len: 64, ExtradataSHA256: kernelmedia.CanonicalVideoExtradataSHA256,
			VideoAssemblyReady: &ready,
		},
	}}
	rec := postPreflightTo(t, newPreflightRouterWithStock(t, nil, stock, nil), preflightR14Payload)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"ok":true`) {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "extradata codec incompatibile") {
		t.Fatalf("canonical stock extradata was rejected: %s", rec.Body.String())
	}
}

// A MEASURED non-assembly-ready source is refused here, not at assembly time:
// the final job packet-copies the bytes and cannot repair a non-zero first PTS.
func TestScriptPreflightRejectsMeasuredNonAssemblyReadyStock(t *testing.T) {
	notReady := false
	stock := fakeStockReader{facts: map[string]StockPreflightFact{
		"13Hsr2UnregisteredDriveFile": {
			DriveFileID: "13Hsr2UnregisteredDriveFile", Name: "clip_070.mp4",
			DurationUS: 5_000_000, ContentSHA256Len: 64,
			ExtradataSHA256:    kernelmedia.CanonicalVideoExtradataSHA256,
			VideoAssemblyReady: &notReady,
			VideoProblems:      []string{"timestamp iniziale video 0.021000 s (atteso 0)"},
		},
	}}
	rec := postPreflightTo(t, newPreflightRouterWithStock(t, nil, stock, nil), preflightR14Payload)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status=%d body=%s, want 422: a measured non-ready source cannot be assembled", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{`"ok":false`, "video non assembly-ready", "0.021000", "normalizzare/certificare"} {
		if !strings.Contains(body, want) {
			t.Fatalf("body missing %q: %s", want, body)
		}
	}
}

// A final job packet-copies stock bytes and therefore requires the complete
// assembly-ready facts at preflight. Extradata alone cannot prove PTS/GOP/etc.
func TestScriptPreflightRejectsUnmeasuredStockBitstream(t *testing.T) {
	stock := fakeStockReader{facts: map[string]StockPreflightFact{
		"13Hsr2UnregisteredDriveFile": {
			DriveFileID: "13Hsr2UnregisteredDriveFile", Name: "raw-interview.mp4",
			DurationUS: 5_000_000, ContentSHA256Len: 64,
			ExtradataSHA256: kernelmedia.CanonicalVideoExtradataSHA256,
		},
	}}
	rec := postPreflightTo(t, newPreflightRouterWithStock(t, nil, stock, nil), preflightR14Payload)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status=%d body=%s, want 422 for missing assembly-ready facts", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{`"ok":false`, "profilo video non misurato", "SOURCE_CERTIFICATION_UNMEASURED", "video_* facts"} {
		if !strings.Contains(body, want) {
			t.Fatalf("body missing %q: %s", want, body)
		}
	}
}

// An unmeasured decoder configuration is not safe to pass to packet-copy
// assembly. The gate names the missing evidence and blocks before submission.
func TestScriptPreflightRejectsStockExtradataWithoutAssemblyFacts(t *testing.T) {
	stock := fakeStockReader{facts: map[string]StockPreflightFact{
		"13Hsr2UnregisteredDriveFile": {
			DriveFileID: "13Hsr2UnregisteredDriveFile", Name: "raw-interview.mp4",
			DurationUS: 5_000_000, ContentSHA256Len: 64,
		},
	}}
	rec := postPreflightTo(t, newPreflightRouterWithStock(t, nil, stock, nil), preflightR14Payload)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status=%d body=%s, want 422 for missing bitstream facts", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{`"ok":false`, `"resolved":true`, "extradata_sha256 assente in catalogo", "raw-interview.mp4", "SOURCE_CERTIFICATION_UNMEASURED", "admin ingest-stock-folder"} {
		if !strings.Contains(body, want) {
			t.Fatalf("body missing %q: %s", want, body)
		}
	}
}

func TestScriptPreflightRejectsStockFolderFromAnotherProject(t *testing.T) {
	// r12: the request pointed at the Augias folder while the project was
	// DeGennaro. TP-13 (2026-12-23): a foreign pool is a wrong payload and
	// blocks the submit with STOCK_FOLDER_FOREIGN instead of a green warning.
	folders := fakeFolderReader{names: map[string]string{"1augiasOnlyFolderId001": "AUGIAS RAW 2026"}}
	stock := fakeStockReader{}
	rec := postPreflightTo(t, newPreflightRouterWithStock(t, nil, stock, folders), preflightR12Payload)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status=%d body=%s, want 422", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{
		`"ok":false`,
		`"kind":"pool"`,
		"STOCK_FOLDER_FOREIGN",
		"non appartiene al progetto dichiarato",
		"AUGIAS RAW 2026",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("body missing %q: %s", want, body)
		}
	}
}

func TestScriptPreflightAcceptsMatchingStockFolder(t *testing.T) {
	folders := fakeFolderReader{names: map[string]string{"1augiasOnlyFolderId001": "De Gennaro - Gratteri"}}
	stock := fakeStockReader{}
	rec := postPreflightTo(t, newPreflightRouterWithStock(t, nil, stock, folders), preflightR12Payload)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "non appartiene al progetto dichiarato") {
		t.Fatalf("matching folder was reported as foreign: %s", rec.Body.String())
	}
}

func TestScriptPreflightWarnsWhenClipDurationDiffersFromCatalog(t *testing.T) {
	assets := fakeAssetReader{facts: map[string]AssetPreflightFact{
		"clip-53": {
			ClipID: "clip-53", LifecycleState: "ACTIVE", AssetState: "READY",
			DurationMS: 52010, TextTracks: 1,
			LocalPath: "data/media/clips/general/clip-53.mp4", HasLocalFile: true,
		},
	}}
	rec := postPreflightTo(t, newPreflightRouterWithStock(t, assets, nil, nil), preflightClipDurationPayload)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if strings.Contains(body, "CLIP_DURATION_MISMATCH") {
		t.Fatalf("a length mismatch must no longer block the job: %s", body)
	}
	for _, want := range []string{"CLIP_WINDOW_CLAMPED", "richiesti 53010ms", "certificati 52010ms"} {
		if !strings.Contains(body, want) {
			t.Fatalf("body missing %q: %s", want, body)
		}
	}
}

func TestScriptPreflightStockWithoutRegistryIsUnverified(t *testing.T) {
	// An unwired registry must never read as a clean stock inventory, and the
	// error it produces is a refusal (422) even though the rest is unverified.
	rec := postPreflightTo(t, newPreflightRouterWithStock(t, nil, nil, nil), preflightR14Payload)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status=%d body=%s, want 422: the stock reader is missing, the payload is refused", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{`"ok":false`, `"unverified":true`, `"verified":false`, "registro stock non collegato"} {
		if !strings.Contains(body, want) {
			t.Fatalf("body missing %q: %s", want, body)
		}
	}
}

// Ticket 02: the ambiguous-binding problem names both declarations AND the key
// to remove. Before this, it said only "il piano ne accetta una sola".
func TestAmbiguousStockBindingNamesTheRemedy(t *testing.T) {
	ref := scriptpkg.StockReference{
		Kind:        scriptpkg.StockReferenceKindAmbiguous,
		Declared:    []string{"asset:abc123", "folder:xyz789"},
		Recommended: "asset:abc123",
	}
	problem := ambiguousReferenceProblem(ref)
	for _, want := range []string{"asset:abc123", "folder:xyz789", "folder_id", "una sola identità"} {
		if !strings.Contains(problem, want) {
			t.Fatalf("problem %q does not name %q", problem, want)
		}
	}
	if strings.Contains(problem, "asset_id") {
		t.Fatalf("problem %q asks to remove the recommended asset_id", problem)
	}
}

func TestFinalJobPreflightRejectsMultipleStockPoolFolders(t *testing.T) {
	env := &scriptpkg.GenerationEnvelopeV2{
		Version: 3, FinalJob: true,
		Items: []scriptpkg.GenerationItemV2{{
			ID: "episode-1", Project: "episode-1", Title: "Topic", Language: "en",
			MediaMode: scriptpkg.MediaModeStockOnly,
			Source:    scriptpkg.SourceSpec{Type: scriptpkg.SourceText, Topic: "Topic", SourceText: "Episode text."},
			Output: scriptpkg.OutputSpec{StockBindings: []scriptpkg.StockBindingInput{
				{SegmentID: "segment-1", FolderID: "pool-a"},
				{SegmentID: "segment-2", FolderID: "pool-b"},
			}},
		}},
	}
	report := preflightReport{}
	collectFinalJobStockPoolIdentity(env, &report)
	if len(report.Errors) != 1 || !strings.Contains(report.Errors[0], "multiple stock folders") ||
		!strings.Contains(report.Errors[0], "pool-a") || !strings.Contains(report.Errors[0], "pool-b") {
		t.Fatalf("errors = %v, want both conflicting pool IDs before submit", report.Errors)
	}
}

func TestFinalJobPreflightAllowsRepeatedPlacementsInOneStockPool(t *testing.T) {
	env := &scriptpkg.GenerationEnvelopeV2{
		Version: 3, FinalJob: true,
		Items: []scriptpkg.GenerationItemV2{{
			ID: "episode-1", Project: "episode-1", Title: "Topic", Language: "en",
			MediaMode: scriptpkg.MediaModeStockOnly,
			Source:    scriptpkg.SourceSpec{Type: scriptpkg.SourceText, Topic: "Topic", SourceText: "Episode text."},
			Output: scriptpkg.OutputSpec{StockBindings: []scriptpkg.StockBindingInput{
				{SegmentID: "segment-1", FolderID: "pool-a"},
				{SegmentID: "segment-2", FolderID: "pool-a"},
			}},
		}},
	}
	report := preflightReport{}
	collectFinalJobStockPoolIdentity(env, &report)
	if len(report.Errors) != 0 {
		t.Fatalf("errors = %v, want repeated placements in one pool accepted", report.Errors)
	}
}
