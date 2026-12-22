package finalization

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func sampleSegments() []FinalPlanSegment {
	return []FinalPlanSegment{
		{Index: 0, AssetID: "a1", SHA256: strings.Repeat("a", 64), InUS: 0, OutUS: 5_000_000, StartFrame: 0, EndFrame: 120},
		{Index: 1, AssetID: "a2", SHA256: strings.Repeat("b", 64), InUS: 5_000_000, OutUS: 10_000_000, StartFrame: 120, EndFrame: 240},
	}
}

func TestFinalPlanEventBindsRunAndKeepsOrder(t *testing.T) {
	e, err := NewFinalPlanEvent("run-1", "job-1", 2, 10_000_000, sampleSegments())
	if err != nil {
		t.Fatal(err)
	}
	if e.Event != "FINAL_PLAN_READY" || !e.BelongsTo("run-1") || e.BelongsTo("run-2") {
		t.Fatalf("run binding broken: %+v", e)
	}
	if e.PlanSHA256 == "" || e.Segments[1].Index != 1 {
		t.Fatalf("plan hash/order missing: %+v", e)
	}
	swapped := append([]FinalPlanSegment(nil), sampleSegments()...)
	swapped[0], swapped[1] = swapped[1], swapped[0]
	if _, err := NewFinalPlanEvent("r", "j", 1, 10_000_000, swapped); err == nil {
		t.Fatal("a non-contiguous segment order must be rejected")
	}
	if got := len(FetchPlanFromEvent(e)); got != 2 {
		t.Fatalf("distinct fetches = %d, want 2", got)
	}
}

func TestFetchPlanDedupes185Placements(t *testing.T) {
	all := make([]AssetFetch, 0, 185)
	for i := 0; i < 185; i++ {
		all = append(all, AssetFetch{SHA256: strings.Repeat("a", 63) + string(rune('a'+i%33)), AssetID: "clip"})
	}
	plan := FetchPlan(all)
	if len(plan) != 33 {
		t.Fatalf("downloads = %d, want 33", len(plan))
	}
	if ConcurrencyFor(plan, 8) != 6 {
		t.Fatalf("concurrency cap = %d, want 6", ConcurrencyFor(plan, 8))
	}
}

func TestDeliveryReceiptIdempotencyAndVerdict(t *testing.T) {
	good := DeliveryReceipt{RunID: "r1", PlanSHA256: "p", OutputSHA256: strings.Repeat("c", 64),
		DriveFileID: "drive-1", DriveFolderID: "folder", VerificationMethod: "provider_size_and_metadata",
		VerifiedRemote: true, DeliveryStatus: "DELIVERED"}
	if err := good.Validate(); err != nil {
		t.Fatalf("valid receipt rejected: %v", err)
	}
	bad := good
	bad.VerifiedRemote = false
	if err := bad.Validate(); err == nil {
		t.Fatal("DELIVERED without remote verification must fail")
	}
	next := good
	next.RunID = "r2"
	if _, ok := ReusePublished([]DeliveryReceipt{good}, next); !ok {
		t.Fatal("same bytes/destination must reuse the published Drive file")
	}
	next.OutputSHA256 = strings.Repeat("d", 64)
	if _, ok := ReusePublished([]DeliveryReceipt{good}, next); ok {
		t.Fatal("different bytes must not reuse the Drive file")
	}
}

func TestWaitForFinalPlanIgnoresOtherRunsAndTimesOut(t *testing.T) {
	ch := make(chan FinalPlanEvent, 3)
	segments := sampleSegments()
	other, _ := NewFinalPlanEvent("run-other", "job-2", 1, 10_000_000, segments)
	mine, _ := NewFinalPlanEvent("run-mine", "job-1", 1, 10_000_000, segments)
	ch <- other
	ch <- mine
	got, err := WaitForFinalPlan(context.Background(), ch, "run-mine", time.Second)
	if err != nil || got.RunID != "run-mine" {
		t.Fatalf("got %+v / %v", got, err)
	}
	if _, err := WaitForFinalPlan(context.Background(), ch, "run-late", 10*time.Millisecond); !errors.Is(err, ErrFinalPlanTimeout) {
		t.Fatalf("timeout must be typed: %v", err)
	}
}

func TestHashOnceAndTypedGates(t *testing.T) {
	payload := []byte("assembled video bytes")
	h, err := HashOnce(bytes.NewReader(payload))
	if err != nil || h.Bytes != int64(len(payload)) || h.SHA256 == "" || h.MD5 == "" {
		t.Fatalf("hash once = %+v / %v", h, err)
	}
	if err := VerifyBytes(h, h.SHA256, h.Bytes); err != nil {
		t.Fatalf("matching bytes must verify: %v", err)
	}
	if err := VerifyBytes(h, strings.Repeat("0", 64), 0); !errors.Is(err, ErrAssetSHAMismatch) {
		t.Fatalf("mismatch must be typed: %v", err)
	}
	gates := AudioQualityGates{MaxDeltaMS: 2, MaxSilenceSec: 10}
	if err := gates.Validate(0.67, 0); err != nil {
		t.Fatalf("measured baseline must pass: %v", err)
	}
	if err := gates.Validate(3, 0); !errors.Is(err, ErrAVDurationDelta) {
		t.Fatalf("delta gate: %v", err)
	}
	if err := gates.Validate(0, 10.1); !errors.Is(err, ErrAudioSilenceExceeded) {
		t.Fatalf("silence gate: %v", err)
	}
}

type publishStub struct {
	calls int
	err   error
	file  string
}

func (p *publishStub) PublishDelivered(_ context.Context, _ FinalPlanEvent, _ string) (DeliveryReceipt, error) {
	p.calls++
	if p.err != nil {
		return DeliveryReceipt{}, p.err
	}
	return DeliveryReceipt{DeliveryStatus: "DELIVERED", VerifiedRemote: true,
		VerificationMethod: "remote_sha256", DriveFileID: p.file, DriveLink: "https://drive.example/" + p.file}, nil
}

func TestLocalFinalizerSingleOwnerAndReceipt(t *testing.T) {
	e, _ := NewFinalPlanEvent("run-1", "job-1", 1, 10_000_000, sampleSegments())
	receipt := DeliveryReceipt{RunID: "run-1", PlanSHA256: e.PlanSHA256,
		OutputSHA256: strings.Repeat("c", 64), DriveFolderID: "folder"}
	p := &publishStub{file: "drive-1"}
	f := NewLocalFinalizer(p)
	got, err := f.Finalize(context.Background(), e, receipt)
	if err != nil || got.DeliveryStatus != "DELIVERED" || !got.VerifiedRemote {
		t.Fatalf("finalize = %+v / %v", got, err)
	}
	if p.calls != 1 {
		t.Fatalf("publish calls = %d", p.calls)
	}
	// A later episode with identical bytes reuses the published file.
	nextEvent, _ := NewFinalPlanEvent("run-2", "job-2", 1, 10_000_000, sampleSegments())
	nextReceipt := receipt
	nextReceipt.RunID = "run-2"
	nextReceipt.PlanSHA256 = nextEvent.PlanSHA256
	if _, err := f.Finalize(context.Background(), nextEvent, nextReceipt); err != nil {
		t.Fatalf("reuse must succeed: %v", err)
	}
	if p.calls != 1 {
		t.Fatalf("identical bytes were uploaded twice: %d", p.calls)
	}
	if len(f.Receipts()) != 2 {
		t.Fatalf("receipts = %d, want 2", len(f.Receipts()))
	}
}

func TestLocalFinalizerRejectsMismatchedRunAndSecondPublisher(t *testing.T) {
	e, _ := NewFinalPlanEvent("run-1", "job-1", 1, 10_000_000, sampleSegments())
	p := &publishStub{err: errors.New("drive temporarily down")}
	f := NewLocalFinalizer(p)
	r := DeliveryReceipt{RunID: "run-1", PlanSHA256: e.PlanSHA256, OutputSHA256: strings.Repeat("c", 64), DriveFolderID: "f"}
	if _, err := f.Finalize(context.Background(), e, r); err == nil {
		t.Fatal("first publication was expected to fail")
	}
	other := r
	other.RunID = "run-2"
	if _, err := f.Finalize(context.Background(), e, other); err == nil {
		t.Fatal("a receipt bound to another run must be rejected")
	}
	e3, _ := NewFinalPlanEvent("run-3", "job-3", 1, 10_000_000, sampleSegments())
	sameKeyOtherRun := r
	sameKeyOtherRun.RunID = "run-3"
	sameKeyOtherRun.PlanSHA256 = e3.PlanSHA256
	if _, err := f.Finalize(context.Background(), e3, sameKeyOtherRun); !errors.Is(err, ErrSecondPublisher) {
		t.Fatalf("second publisher must be typed: %v", err)
	}
}
