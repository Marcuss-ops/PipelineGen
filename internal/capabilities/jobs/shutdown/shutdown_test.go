package shutdown

import (
	"context"
	"sync"
	"testing"
	"time"
)

func TestDrainModeIdempotentEntry(t *testing.T) {
	d := &DrainMode{}
	d.Enter("SIGTERM")
	if !d.IsDrained() {
		t.Fatal("should be drained")
	}
	if d.Reason() != "SIGTERM" {
		t.Fatalf("reason = %q, want SIGTERM", d.Reason())
	}
	oldTime := d.enteredAt
	d.Enter("another reason")
	if !d.enteredAt.Equal(oldTime) {
		t.Fatal("second Enter should not change entry time")
	}
}

func TestDrainModeDurationIncreases(t *testing.T) {
	d := &DrainMode{}
	d.Enter("test")
	time.Sleep(5 * time.Millisecond)
	dur := d.Duration()
	if dur < 1*time.Millisecond || dur > 100*time.Millisecond {
		t.Fatalf("duration = %v, expected ~0ms", dur)
	}
}

func TestDrainModeUnchangedWhenNotEntered(t *testing.T) {
	d := &DrainMode{}
	if d.IsDrained() {
		t.Fatal("should not be drained initially")
	}
	if d.Reason() != "" {
		t.Fatal("reason should be empty initially")
	}
	if d.Duration() != 0 {
		t.Fatalf("duration = %v, want 0", d.Duration())
	}
}

func TestFenceStepsMonotonically(t *testing.T) {
	f := NewFence()
	n1 := f.CurrentNonce()
	if n1 < 0 {
		t.Fatalf("initial nonce = %d, expected >= 0", n1)
	}
	f.Step()
	n2 := f.CurrentNonce()
	if n2 != n1+1 {
		t.Fatalf("after step nonce = %d, want %d", n2, n1+1)
	}
	for i := 0; i < 100; i++ {
		f.Step()
	}
	nAfter := f.CurrentNonce()
	if nAfter != n2+100 {
		t.Fatalf("after 100 steps nonce = %d, want %d", nAfter, n2+100)
	}
}

func TestFenceConcurrentSteps(t *testing.T) {
	f := NewFence()
	startNonce := f.CurrentNonce()
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			f.Step()
		}()
	}
	wg.Wait()
	final := f.CurrentNonce()
	if final != startNonce+50 {
		t.Fatalf("concurrent nonce = %d, want %d", final, startNonce+50)
	}
}

func TestDrainTrackerRecordsAndSummarizes(t *testing.T) {
	tr := NewDrainTracker()
	tr.Record(LeaseResult{JobID: "j1", Phase: "render", Succeeded: true, Duration: time.Second})
	tr.Record(LeaseResult{JobID: "j2", Phase: "upload", Cancelled: true, Reason: "SIGTERM"})
	tr.Record(LeaseResult{JobID: "j3", Phase: "audio", Succeeded: true, Duration: 500 * time.Millisecond})
	snap := tr.Snapshot()
	if len(snap) != 3 {
		t.Fatalf("snapshot = %d, want 3", len(snap))
	}
	sum := tr.Summary()
	if len(sum) == 0 {
		t.Fatal("summary should not be empty")
	}
}

func TestGracefulStopIdempotent(t *testing.T) {
	g := &GracefulStop{}
	g.Stop()
	g.Stop() // should be idempotent
	if !g.Stopped() {
		t.Fatal("should remain stopped")
	}
	waitCtx, cancel := context.WithCancel(context.Background())
	g.Stop()
	cancel()
	// WaitIdle returns when ctx is cancelled regardless of stopped state
	done := make(chan struct{})
	go func() {
		g.WaitIdle(waitCtx)
		close(done)
	}()
	select {
	case <-done:
		// ok
	case <-time.After(100 * time.Millisecond):
		t.Fatal("WaitIdle did not return after cancel")
	}
}

func TestDrainModeDoneClosesOnce(t *testing.T) {
	d := &DrainMode{}
	done := d.Done()
	select {
	case <-done:
		t.Fatal("Done closed before Enter")
	default:
	}
	d.Enter("SIGTERM")
	select {
	case <-done:
	case <-time.After(100 * time.Millisecond):
		t.Fatal("Done did not close on Enter")
	}
	// Idempotent second Enter must not panic on a closed channel.
	d.Enter("again")
	if d.Reason() != "SIGTERM" {
		t.Fatalf("reason = %q, want SIGTERM", d.Reason())
	}
}

func TestFencedCommitterRejectsStaleAndIsIdempotent(t *testing.T) {
	c := NewFencedCommitter()
	if !c.Accept("scene-45", 2, "sha-a") {
		t.Fatal("first commit must be accepted")
	}
	if c.Accept("scene-45", 1, "sha-old") {
		t.Fatal("older owner commit must be refused")
	}
	if !c.Accept("scene-45", 2, "sha-a") {
		t.Fatal("identical retry must be idempotent")
	}
	if c.Accept("scene-45", 2, "sha-other") {
		t.Fatal("same token with a different digest must be refused")
	}
	if !c.Accept("scene-45", 3, "sha-a") {
		t.Fatal("newer owner reverifying same certified artifact must be accepted")
	}
	tok, sha, ok := c.Current("scene-45")
	if !ok || tok != 3 || sha != "sha-a" {
		t.Fatalf("current = (%d,%q,%t)", tok, sha, ok)
	}
	if c.Accept("", 1, "sha") || c.Accept("k", 1, "") {
		t.Fatal("empty key/sha must be refused")
	}
}

func TestDrainTrackerCountersIncludeFencedAndCancelled(t *testing.T) {
	tr := NewDrainTracker()
	tr.Record(LeaseResult{JobID: "j1", Succeeded: true})
	tr.Record(LeaseResult{JobID: "j2", Cancelled: true, Reason: "drain grace elapsed"})
	tr.Record(LeaseResult{JobID: "j3", Fenced: true, Reason: "lease lost"})
	total, succeeded, cancelled, fenced := tr.Counters()
	if total != 3 || succeeded != 1 || cancelled != 1 || fenced != 1 {
		t.Fatalf("counters = total=%d succeeded=%d cancelled=%d fenced=%d", total, succeeded, cancelled, fenced)
	}
	if tr.Duration() < 0 {
		t.Fatal("duration must be non-negative")
	}
}

func TestResumePlanSkipsVerified(t *testing.T) {
	mock := &mockChecker{verified: map[string]bool{"ok.mp4": true}}
	r, err := ResumePlan(context.Background(), mock, "job-1", []string{"ok.mp4", "bad.mp4"})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Artifacts) != 1 {
		t.Fatalf("artifacts = %d, want 1", len(r.Artifacts))
	}
	if !r.Artifacts["ok.mp4"].Ready {
		t.Fatal("ok.mp4 should be ready")
	}
}

// mockChecker satisfies ResumeChecker.
type mockChecker struct {
	verified map[string]bool
}

func (m *mockChecker) ArtifactVerified(_ context.Context, p string) (int64, string, error) {
	if m.verified[p] {
		return 1024, "abc123", nil
	}
	return 0, "", context.DeadlineExceeded
}
