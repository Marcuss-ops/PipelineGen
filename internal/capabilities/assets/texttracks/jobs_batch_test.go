package texttracks

import (
	"context"
	"encoding/json"
	"testing"

	"go.uber.org/zap"

	asset "github.com/Marcuss-ops/PipelineGen/internal/kernel/asset"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset/detail"
	job "github.com/Marcuss-ops/PipelineGen/internal/kernel/job"
)

func batchPayloadForTest(t *testing.T, sourceID string, items ...detail.MaterializeItem) json.RawMessage {
	t.Helper()
	raw, err := json.Marshal(MaterializeJobPayload{
		SourceID:  sourceID,
		TextKinds: []string{string(detail.TextTrackTranscript)},
		Items:     items,
	})
	if err != nil {
		t.Fatalf("marshal batch payload: %v", err)
	}
	return raw
}

func TestMaterializeJobHandler_BatchProcessesEveryItem(t *testing.T) {
	repo := newFakeRepo()
	m := newTestMaterializer(t, repo, &fakeTranslator{}, &fakeOutbox{}, "en", []string{"en", "it"}, "model-v1", "prompt-v1")
	handler := NewMaterializeJobHandler(m, zap.NewNop())

	hashA := seedFullyTranslatedAssetFor(repo, "clip-a", "text a")
	hashB := seedFullyTranslatedAssetFor(repo, "clip-b", "text b")
	payload := batchPayloadForTest(t, "video-1",
		detail.MaterializeItem{AssetID: "clip-a", SourceLanguage: "en", SourceTextHash: hashA},
		detail.MaterializeItem{AssetID: "clip-b", SourceLanguage: "en", SourceTextHash: hashB},
	)

	result, err := handler.HandleJob(context.Background(), &job.Job{
		ID:      "job-batch-1",
		Type:    asset.TypeTextMaterialize,
		Payload: payload,
	}, nil)
	if err != nil {
		t.Fatalf("HandleJob batch: %v", err)
	}
	if got := result["item_count"]; got != 2 {
		t.Fatalf("item_count = %v, want 2", got)
	}
	items, ok := result["items"].([]map[string]any)
	if !ok || len(items) != 2 {
		t.Fatalf("items = %#v, want two per-asset result entries", result["items"])
	}
	for i, item := range items {
		if _, present := item["error"]; present {
			t.Fatalf("item %d unexpectedly failed: %#v", i, item)
		}
		if _, present := item["result"]; !present {
			t.Fatalf("item %d has no materialization result: %#v", i, item)
		}
	}
	failed, ok := result["failed_items"].(map[string]string)
	if !ok || len(failed) != 0 {
		t.Fatalf("failed_items = %#v, want an empty map", result["failed_items"])
	}
}

func TestMaterializeJobHandler_BatchContinuesAfterItemFailureAndFailsTheJob(t *testing.T) {
	repo := newFakeRepo()
	m := newTestMaterializer(t, repo, &fakeTranslator{}, &fakeOutbox{}, "en", []string{"en", "it"}, "model-v1", "prompt-v1")
	handler := NewMaterializeJobHandler(m, zap.NewNop())

	hashA := seedFullyTranslatedAssetFor(repo, "clip-a", "text a")
	seedFullyTranslatedAssetFor(repo, "clip-b", "text b") // exists, but the payload below carries the wrong hash
	payload := batchPayloadForTest(t, "video-1",
		detail.MaterializeItem{AssetID: "clip-a", SourceLanguage: "en", SourceTextHash: hashA},
		detail.MaterializeItem{AssetID: "clip-b", SourceLanguage: "en", SourceTextHash: "wrong-hash"},
	)

	result, err := handler.HandleJob(context.Background(), &job.Job{
		ID:      "job-batch-failed",
		Type:    asset.TypeTextMaterialize,
		Payload: payload,
	}, nil)
	if err == nil {
		t.Fatal("a batch with a failed item must fail the job so the broker retries it")
	}
	failed, ok := result["failed_items"].(map[string]string)
	if !ok || len(failed) != 1 {
		t.Fatalf("failed_items = %#v, want exactly clip-b", result["failed_items"])
	}
	if _, present := failed["clip-b"]; !present {
		t.Fatalf("failed_items = %v, want clip-b", failed)
	}
	items := result["items"].([]map[string]any)
	if len(items) != 2 {
		t.Fatalf("the second item must still run after the first failed, got %d entries", len(items))
	}
	if _, present := items[0]["result"]; !present {
		t.Fatalf("clip-a must be materialized even though clip-b failed: %#v", items[0])
	}
}

func TestMaterializeJobHandler_RejectsDuplicateBatchItemWithDifferentHash(t *testing.T) {
	handler := NewMaterializeJobHandler(
		newTestMaterializer(t, newFakeRepo(), &fakeTranslator{}, &fakeOutbox{}, "en", []string{"en"}, "model-v1", "prompt-v1"),
		zap.NewNop(),
	)
	raw, err := json.Marshal(MaterializeJobPayload{
		SourceID:  "video-1",
		TextKinds: []string{string(detail.TextTrackTranscript)},
		Items: []detail.MaterializeItem{
			{AssetID: "clip-a", SourceLanguage: "en", SourceTextHash: "h1"},
			{AssetID: "clip-a", SourceLanguage: "en", SourceTextHash: "h2"},
		},
	})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if _, err := handler.HandleJob(context.Background(), &job.Job{
		ID: "job-duplicate-hash", Type: asset.TypeTextMaterialize, Payload: raw,
	}, nil); err == nil {
		t.Fatal("the same asset with two different source hashes must be rejected")
	}
}

func TestMaterializeJobHandler_RejectsAmbiguousBatchPayload(t *testing.T) {
	handler := NewMaterializeJobHandler(
		newTestMaterializer(t, newFakeRepo(), &fakeTranslator{}, &fakeOutbox{}, "en", []string{"en"}, "model-v1", "prompt-v1"),
		zap.NewNop(),
	)
	raw, err := json.Marshal(MaterializeJobPayload{
		AssetID:   "single-asset",
		TextKinds: []string{string(detail.TextTrackTranscript)},
		Items: []detail.MaterializeItem{
			{AssetID: "clip-a", SourceLanguage: "en", SourceTextHash: "h"},
		},
	})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if _, err := handler.HandleJob(context.Background(), &job.Job{
		ID: "job-ambiguous", Type: asset.TypeTextMaterialize, Payload: raw,
	}, nil); err == nil {
		t.Fatal("a payload mixing single-asset fields with items must be rejected")
	}
}

func TestDecodeMaterializeJobPayload_AcceptsBatchItems(t *testing.T) {
	raw := batchPayloadForTest(t, "video-1",
		detail.MaterializeItem{AssetID: "clip-a", SourceLanguage: "en", SourceTextHash: "h1"},
		detail.MaterializeItem{AssetID: "clip-b", SourceLanguage: "en", SourceTextHash: "h2"},
	)
	got, err := decodeMaterializeJobPayload(raw)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.SourceID != "video-1" || len(got.Items) != 2 {
		t.Fatalf("decoded batch = %+v, want source video-1 with two items", got)
	}
}
