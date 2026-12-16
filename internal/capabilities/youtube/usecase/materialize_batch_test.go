package usecase

import (
	"context"
	"fmt"
	"sync"
	"testing"

	youtubetypes "github.com/Marcuss-ops/PipelineGen/internal/capabilities/youtube/dto"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset/detail"
)

func TestMaterializeBatch_FlushCollectsTranscriptsAndAcquires(t *testing.T) {
	port := &fakeMaterializeFanOut{}
	batch := newMaterializeBatch(port, "video-1")

	batch.Add("clip-b", "en", "text b")
	batch.Add("clip-a", "", "text a") // unknown language must hash as "und"
	batch.Add("clip-c", "", "")       // no committed transcript -> acquire
	batch.Flush(context.Background())

	if len(port.calls) != 1 {
		t.Fatalf("expected one acquire hand-off, got %d", len(port.calls))
	}
	if port.calls[0].clipID != "clip-c" || port.calls[0].plainText != "" {
		t.Fatalf("acquire = %+v, want clip-c with empty text", port.calls[0])
	}
	if len(port.batches) != 1 {
		t.Fatalf("expected one batch hand-off, got %d", len(port.batches))
	}
	if port.batches[0].sourceID != "video-1" {
		t.Fatalf("sourceID = %q, want video-1", port.batches[0].sourceID)
	}
	items := port.batches[0].items
	if len(items) != 2 {
		t.Fatalf("batch items = %d, want 2", len(items))
	}
	if items[0].AssetID != "clip-b" || items[0].SourceLanguage != "en" {
		t.Fatalf("first item = %+v, want clip-b/en", items[0])
	}
	if items[1].AssetID != "clip-a" || items[1].SourceLanguage != "und" {
		t.Fatalf("second item = %+v, want clip-a/und", items[1])
	}
	wantHash := string(detail.TextHash("text a", "und", detail.TextTrackTranscript))
	if items[1].SourceTextHash != wantHash {
		t.Fatalf("hash = %q, want %q (the materializer re-reads the persisted row)", items[1].SourceTextHash, wantHash)
	}
}

func TestMaterializeBatch_ConcurrentAddCollectsEveryClip(t *testing.T) {
	port := &fakeMaterializeFanOut{}
	batch := newMaterializeBatch(port, "video-1")

	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			batch.Add(fmt.Sprintf("clip-%02d", i), "en", fmt.Sprintf("text %d", i))
		}(i)
	}
	wg.Wait()
	batch.Flush(context.Background())

	if len(port.calls) != 0 {
		t.Fatalf("all clips have text; no acquire expected, got %d", len(port.calls))
	}
	if len(port.batches) != 1 {
		t.Fatalf("expected one batch, got %d", len(port.batches))
	}
	if got := len(port.batches[0].items); got != 50 {
		t.Fatalf("batch items = %d, want 50 (a concurrent Add must not lose a clip)", got)
	}
}

func TestMaterializeBatch_EmptyFlushIsNoOp(t *testing.T) {
	port := &fakeMaterializeFanOut{}
	batch := newMaterializeBatch(port, "video-1")
	batch.Flush(context.Background())

	if len(port.calls) != 0 || len(port.batches) != 0 {
		t.Fatalf("empty batch must not enqueue: calls=%d batches=%d", len(port.calls), len(port.batches))
	}
}

func TestMaterializeBatch_FlushDetachesFromCanceledExtraction(t *testing.T) {
	port := &fakeMaterializeFanOut{}
	batch := newMaterializeBatch(port, "video-1")
	batch.Add("clip-a", "en", "text a")

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	batch.Flush(ctx)

	if len(port.batches) != 1 {
		t.Fatalf("a canceled extraction must still flush its committed clips, got %d", len(port.batches))
	}
	if port.batches[0].ctxErr != nil {
		t.Fatalf("flush context = %v, want a detached-but-bounded context", port.batches[0].ctxErr)
	}
}

func TestMaterializeBatch_FlushWithNilContextUsesBackground(t *testing.T) {
	port := &fakeMaterializeFanOut{}
	batch := newMaterializeBatch(port, "video-1")
	batch.Add("clip-a", "en", "text a")

	var nilCtx context.Context
	batch.Flush(nilCtx) // must not panic on a nil context

	if len(port.batches) != 1 {
		t.Fatalf("expected the batch to be enqueued, got %d", len(port.batches))
	}
}

func TestMaterializeBatch_NilReceiverIsNoOp(t *testing.T) {
	var batch *materializeBatch
	batch.Add("clip-a", "en", "text a")
	batch.Flush(context.Background())
}

type recordingBatchSink struct {
	calls int
}

func (s *recordingBatchSink) Add(string, string, string) { s.calls++ }

func TestBuildSegmentCommand_CarriesMaterializeBatch(t *testing.T) {
	sink := &recordingBatchSink{}
	cmd := buildSegmentCommand(
		&youtubetypes.ExtractRequest{URL: "https://www.youtube.com/watch?v=abc12345678"},
		youtubetypes.Segment{Start: "0", End: "10"},
		0, "abc12345678", "/tmp/out", "", "", "", true, sink,
	)
	if cmd.MaterializeBatch != sink {
		t.Fatal("the segment command must carry the per-extraction materialize collector")
	}
}

func TestScheduleMaterialize_RoutesToBatchOrImmediate(t *testing.T) {
	port := &fakeMaterializeFanOut{}
	uc := &ProcessYouTubeSegmentUseCase{
		media: ProcessSegmentMediaDeps{MaterializeFanOut: port},
	}
	bundle := &detail.ResolvedTextBundle{
		LanguageCode: "en",
		PlainText:    "the committed transcript",
	}

	batch := newMaterializeBatch(port, "video-1")
	uc.scheduleMaterialize(context.Background(), batch, "clip-a", bundle)
	if len(port.calls) != 0 {
		t.Fatalf("a batched clip must not be enqueued immediately: %d calls", len(port.calls))
	}
	if len(batch.items) != 1 {
		t.Fatalf("batch items = %d, want 1", len(batch.items))
	}

	uc.scheduleMaterialize(context.Background(), nil, "clip-b", bundle)
	if len(port.calls) != 1 || port.calls[0].clipID != "clip-b" {
		t.Fatalf("without a batch the clip must keep the immediate path: %+v", port.calls)
	}
}
