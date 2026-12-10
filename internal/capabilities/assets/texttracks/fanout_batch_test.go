package texttracks

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/pkg/corid"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset/detail"
)

func TestFanOut_EnqueueMaterializeBatch_SplitsIntoTwoDeterministicChunks(t *testing.T) {
	stub := &stubEnqueuer{}
	f := NewMaterializeFanOut(stub, nil)
	f.SetTargetLanguages([]string{"it", "en"})

	items := []detail.MaterializeItem{
		{AssetID: "clip-4", SourceLanguage: "it", SourceTextHash: "h4"},
		{AssetID: "clip-2", SourceLanguage: "it", SourceTextHash: "h2"},
		{AssetID: "clip-1", SourceLanguage: "it", SourceTextHash: "h1"},
		{AssetID: "clip-3", SourceLanguage: "it", SourceTextHash: "h3"},
	}
	ctx := corid.WithCorrelationID(context.Background(), "parent-extraction")
	if err := f.EnqueueMaterializeBatch(ctx, "video-1", items); err != nil {
		t.Fatalf("EnqueueMaterializeBatch: %v", err)
	}
	if stub.calls != 2 {
		t.Fatalf("expected 2 chunk jobs, got %d", stub.calls)
	}

	stub.mu.Lock()
	defer stub.mu.Unlock()
	var got []string
	for i, recorded := range stub.recorded {
		payload, ok := recorded.Payload.(MaterializeJobPayload)
		if !ok {
			t.Fatalf("chunk %d payload type = %T, want MaterializeJobPayload", i, recorded.Payload)
		}
		if payload.SourceID != "video-1" {
			t.Fatalf("chunk %d SourceID = %q, want video-1", i, payload.SourceID)
		}
		if len(payload.Items) != 2 {
			t.Fatalf("chunk %d item count = %d, want 2", i, len(payload.Items))
		}
		if len(payload.TextKinds) != 1 || payload.TextKinds[0] != string(detail.TextTrackTranscript) {
			t.Fatalf("chunk %d TextKinds = %v, want [transcript]", i, payload.TextKinds)
		}
		if len(payload.TargetLanguages) != 1 || payload.TargetLanguages[0] != "en" {
			t.Fatalf("chunk %d TargetLanguages = %v, want [en]", i, payload.TargetLanguages)
		}
		if !strings.HasPrefix(recorded.ActiveKey, "asset.text.materialize.batch:video-1:") {
			t.Fatalf("chunk %d ActiveKey = %q, want batch prefix", i, recorded.ActiveKey)
		}
		if recorded.CorrelationID == "" || !strings.Contains(recorded.CorrelationID, "batch:video-1:") {
			t.Fatalf("chunk %d CorrelationID = %q, want source-scoped child correlation", i, recorded.CorrelationID)
		}
		for _, item := range payload.Items {
			got = append(got, item.AssetID)
		}
	}
	want := "clip-1,clip-2,clip-3,clip-4"
	if strings.Join(got, ",") != want {
		t.Fatalf("asset order = %q, want %q (the active key must be deterministic)", strings.Join(got, ","), want)
	}
	if stub.recorded[0].ActiveKey == stub.recorded[1].ActiveKey {
		t.Fatalf("the two chunks must not share an active key: %q", stub.recorded[0].ActiveKey)
	}
}

func TestFanOut_EnqueueMaterializeBatch_SplitsTwentySevenClipsIntoTwoBalancedJobs(t *testing.T) {
	stub := &stubEnqueuer{}
	f := NewMaterializeFanOut(stub, nil)

	items := make([]detail.MaterializeItem, 27)
	for i := range items {
		items[i] = detail.MaterializeItem{
			AssetID:        fmt.Sprintf("clip-%02d", i),
			SourceLanguage: "it",
			SourceTextHash: fmt.Sprintf("hash-%02d", i),
		}
	}
	if err := f.EnqueueMaterializeBatch(context.Background(), "video-1", items); err != nil {
		t.Fatalf("EnqueueMaterializeBatch: %v", err)
	}
	if stub.calls != 2 {
		t.Fatalf("27 clips must collapse to 2 jobs, got %d", stub.calls)
	}
	first := stub.recorded[0].Payload.(MaterializeJobPayload)
	second := stub.recorded[1].Payload.(MaterializeJobPayload)
	if len(first.Items) != 14 || len(second.Items) != 13 {
		t.Fatalf("chunk sizes = %d/%d, want 14/13", len(first.Items), len(second.Items))
	}
}

func TestFanOut_EnqueueMaterializeBatch_SingleItemKeepsSinglePayload(t *testing.T) {
	stub := &stubEnqueuer{}
	f := NewMaterializeFanOut(stub, nil)

	if err := f.EnqueueMaterializeBatch(context.Background(), "video-1", []detail.MaterializeItem{
		{AssetID: "clip-1", SourceLanguage: "it", SourceTextHash: "h1"},
	}); err != nil {
		t.Fatalf("EnqueueMaterializeBatch: %v", err)
	}
	if stub.calls != 1 {
		t.Fatalf("expected 1 job, got %d", stub.calls)
	}
	payload, ok := stub.last().Payload.(MaterializeJobPayload)
	if !ok {
		t.Fatalf("payload type = %T, want MaterializeJobPayload", stub.last().Payload)
	}
	if payload.AssetID != "clip-1" || len(payload.Items) != 0 {
		t.Fatalf("single item must keep the historical payload shape: %+v", payload)
	}
	if got := stub.last().ActiveKey; got != "asset.text.materialize:clip-1:h1" {
		t.Fatalf("ActiveKey = %q, want the single-asset key", got)
	}
}

func TestFanOut_EnqueueMaterializeBatch_DedupesIdenticalItems(t *testing.T) {
	stub := &stubEnqueuer{}
	f := NewMaterializeFanOut(stub, nil)

	items := []detail.MaterializeItem{
		{AssetID: "clip-1", SourceLanguage: "it", SourceTextHash: "h1"},
		{AssetID: "clip-1", SourceLanguage: "it", SourceTextHash: "h1"},
	}
	if err := f.EnqueueMaterializeBatch(context.Background(), "video-1", items); err != nil {
		t.Fatalf("EnqueueMaterializeBatch: %v", err)
	}
	if stub.calls != 1 {
		t.Fatalf("a duplicate identical item must collapse to one job, got %d", stub.calls)
	}
	payload := stub.last().Payload.(MaterializeJobPayload)
	if payload.AssetID != "clip-1" {
		t.Fatalf("deduped single item must use the single payload, got %+v", payload)
	}
}

func TestFanOut_EnqueueMaterializeBatch_InvalidRequests(t *testing.T) {
	f := NewMaterializeFanOut(&stubEnqueuer{}, nil)
	cases := []struct {
		name     string
		sourceID string
		items    []detail.MaterializeItem
		field    string
	}{
		{
			name:     "empty source id",
			sourceID: "",
			items:    []detail.MaterializeItem{{AssetID: "clip-1", SourceLanguage: "it", SourceTextHash: "h1"}},
			field:    "source_id",
		},
		{
			name:     "empty items",
			sourceID: "video-1",
			items:    nil,
			field:    "items",
		},
		{
			name:     "missing language",
			sourceID: "video-1",
			items:    []detail.MaterializeItem{{AssetID: "clip-1", SourceTextHash: "h1"}},
			field:    "items[0].source_language",
		},
		{
			name:     "conflicting duplicate",
			sourceID: "video-1",
			items: []detail.MaterializeItem{
				{AssetID: "clip-1", SourceLanguage: "it", SourceTextHash: "h1"},
				{AssetID: "clip-1", SourceLanguage: "it", SourceTextHash: "h2"},
			},
			field: "items[1].asset_id",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := f.EnqueueMaterializeBatch(context.Background(), tc.sourceID, tc.items)
			if err == nil {
				t.Fatal("expected a typed invalid-request error")
			}
			typed, ok := err.(*ErrInvalidMaterializeRequest)
			if !ok {
				t.Fatalf("error type = %T, want *ErrInvalidMaterializeRequest", err)
			}
			if typed.Field != tc.field {
				t.Fatalf("Field = %q, want %q", typed.Field, tc.field)
			}
		})
	}
}

func TestFanOut_EnqueueMaterializeBatch_MixedLanguagesStayPerLanguageAndKeepTargets(t *testing.T) {
	stub := &stubEnqueuer{}
	f := NewMaterializeFanOut(stub, nil)
	f.SetTargetLanguages([]string{"it", "en", "de"})

	if err := f.EnqueueMaterializeBatch(context.Background(), "video-1", []detail.MaterializeItem{
		{AssetID: "clip-1", SourceLanguage: "it", SourceTextHash: "h1"},
		{AssetID: "clip-2", SourceLanguage: "en", SourceTextHash: "h2"},
		{AssetID: "clip-3", SourceLanguage: "it", SourceTextHash: "h3"},
		{AssetID: "clip-4", SourceLanguage: "en", SourceTextHash: "h4"},
		{AssetID: "clip-5", SourceLanguage: "it", SourceTextHash: "h5"},
		{AssetID: "clip-6", SourceLanguage: "en", SourceTextHash: "h6"},
	}); err != nil {
		t.Fatalf("EnqueueMaterializeBatch: %v", err)
	}
	if stub.calls != 4 {
		t.Fatalf("two language groups of 3 must yield 2 batch + 2 single jobs, got %d", stub.calls)
	}
	batchCorrelations := make(map[string]bool)
	batches, singles := 0, 0
	for i, recorded := range stub.recorded {
		payload := recorded.Payload.(MaterializeJobPayload)
		sourceLanguage := payload.SourceLanguage
		if sourceLanguage == "" && len(payload.Items) > 0 {
			sourceLanguage = payload.Items[0].SourceLanguage
		}
		wantTargets := "en,de"
		if sourceLanguage == "en" {
			wantTargets = "it,de"
		}
		if got := strings.Join(payload.TargetLanguages, ","); got != wantTargets {
			t.Fatalf("job %d source %q targets = %q, want %q", i, sourceLanguage, got, wantTargets)
		}
		if len(payload.Items) == 0 {
			singles++
			continue
		}
		if len(payload.Items) != 2 {
			t.Fatalf("batch %d item count = %d, want 2", i, len(payload.Items))
		}
		batches++
		if batchCorrelations[recorded.CorrelationID] {
			t.Fatalf("two language groups share correlation %q; the broker would collapse them", recorded.CorrelationID)
		}
		batchCorrelations[recorded.CorrelationID] = true
	}
	if batches != 2 || singles != 2 {
		t.Fatalf("jobs = %d batch + %d single, want 2 + 2", batches, singles)
	}
}
