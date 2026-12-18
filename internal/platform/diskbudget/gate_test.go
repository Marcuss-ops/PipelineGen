package diskbudget

import (
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type fakeFS struct {
	usage MountUsage
	err   error
}

func newTestGate(t *testing.T, fs *fakeFS, cfg Config) (*Gate, *time.Time) {
	t.Helper()
	now := time.Date(2026, 12, 18, 8, 0, 0, 0, time.UTC)
	cfg.Path = "/data"
	if cfg.ReserveBytes == 0 {
		cfg.ReserveBytes = 100
	}
	if cfg.MinFreeInodes == 0 {
		cfg.MinFreeInodes = 10
	}
	g, err := New(cfg, Options{
		Now:      func() time.Time { return now },
		Statfs:   func(string) (MountUsage, error) { return fs.usage, fs.err },
		MountKey: func(string) (string, error) { return "dev:1", nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	return g, &now
}

func TestGateWarnsAt80AndBlocksAt90(t *testing.T) {
	fs := &fakeFS{usage: MountUsage{TotalBytes: 1000, FreeBytes: 300, TotalInodes: 100, FreeInodes: 100}}
	g, _ := newTestGate(t, fs, Config{})
	// 70% used: admitted, no warning.
	lease, err := g.Acquire("job-1", 10, 1)
	if err != nil {
		t.Fatalf("70%% should be admitted: %v", err)
	}
	lease.Release()
	if g.Snapshot().Warning {
		t.Fatal("70%% should not warn")
	}
	// 85% used: warning but still admitted while below stop=90.
	fs.usage.FreeBytes = 150
	lease, err = g.Acquire("job-2", 10, 1)
	if err != nil {
		t.Fatalf("85%% should be admitted before stop threshold: %v", err)
	}
	lease.Release()
	snap := g.Snapshot()
	if !snap.Warning || snap.Blocked {
		t.Fatalf("snapshot = %+v, want warning=true blocked=false", snap)
	}
	// 92% used: blocked at stop threshold.
	fs.usage.FreeBytes = 80
	_, err = g.Acquire("job-3", 10, 1)
	var capErr *CapacityError
	if !errors.As(err, &capErr) || capErr.Reason != ReasonStopThreshold {
		t.Fatalf("err = %v, want ReasonStopThreshold", err)
	}
}

func TestGateHysteresisPreventsFlap(t *testing.T) {
	fs := &fakeFS{usage: MountUsage{TotalBytes: 1000, FreeBytes: 100, TotalInodes: 100, FreeInodes: 100}}
	g, _ := newTestGate(t, fs, Config{StopPercent: 90, HysteresisPercent: 5})
	if _, err := g.Acquire("blocked", 1, 0); err == nil {
		t.Fatal("expected stop threshold block")
	}
	// 88% is below 90 but above stop-hysteresis (85): stay blocked.
	fs.usage.FreeBytes = 120
	_, err := g.Acquire("still-blocked", 1, 0)
	var capErr *CapacityError
	if !errors.As(err, &capErr) || capErr.Reason != ReasonStopHysteresis {
		t.Fatalf("err = %v, want ReasonStopHysteresis", err)
	}
	// 85% exactly: latch clears; reserve headroom satisfies the estimate.
	fs.usage.FreeBytes = 160
	lease, err := g.Acquire("recovered", 1, 0)
	if err != nil {
		t.Fatalf("below hysteresis boundary should recover: %v", err)
	}
	lease.Release()
}

func TestGateConcurrentReservationsAreAtomicAndBounded(t *testing.T) {
	// 1000 total, 550 free, reserve 100: with 1 byte estimates only 4 leases
	// fit before effective free drops under reserve+estimate.
	fs := &fakeFS{usage: MountUsage{TotalBytes: 1000, FreeBytes: 550, TotalInodes: 100, FreeInodes: 100}}
	g, _ := newTestGate(t, fs, Config{ReserveBytes: 100, StopPercent: 99, WarningPercent: 50})
	var admitted atomic.Int32
	var wg sync.WaitGroup
	leases := make(chan *Lease, 20)
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			lease, err := g.Acquire(fmt.Sprintf("job-%d", i), 100, 1)
			if err == nil {
				admitted.Add(1)
				leases <- lease
				return
			}
			var capErr *CapacityError
			if !errors.As(err, &capErr) {
				t.Errorf("unexpected error: %v", err)
			}
		}(i)
	}
	wg.Wait()
	close(leases)
	if got := admitted.Load(); got != 4 {
		t.Fatalf("admitted = %d, want 4 (550 free - 100 reserve = 450 => 4x100)", got)
	}
	if snap := g.Snapshot(); snap.ActiveReservations != 4 {
		t.Fatalf("active reservations = %d, want 4 while leases held", snap.ActiveReservations)
	}
	for lease := range leases {
		lease.Release()
	}
	if snap := g.Snapshot(); snap.ActiveReservations != 0 {
		t.Fatalf("active reservations = %d, want 0 after release", snap.ActiveReservations)
	}
}

func TestGateLeaseTTLExpiresStaleReservation(t *testing.T) {
	fs := &fakeFS{usage: MountUsage{TotalBytes: 1000, FreeBytes: 250, TotalInodes: 100, FreeInodes: 100}}
	g, now := newTestGate(t, fs, Config{ReserveBytes: 100, ReservationTTL: time.Minute, StopPercent: 99, WarningPercent: 50})
	lease, err := g.Acquire("crashed-worker", 100, 0)
	if err != nil {
		t.Fatal(err)
	}
	_ = lease // simulate worker crash without Release
	if _, err := g.Acquire("second", 100, 0); err == nil {
		t.Fatal("expected second lease denied while first reservation is live")
	}
	*now = now.Add(2 * time.Minute)
	lease2, err := g.Acquire("second", 100, 0)
	if err != nil {
		t.Fatalf("expired reservation should be pruned: %v", err)
	}
	lease2.Release()
}

func TestGateDeniesOnInodesAndFailClosedOnStatfs(t *testing.T) {
	fs := &fakeFS{usage: MountUsage{TotalBytes: 1000, FreeBytes: 900, TotalInodes: 100, FreeInodes: 15}}
	g, _ := newTestGate(t, fs, Config{MinFreeInodes: 10})
	_, err := g.Acquire("inode-hog", 1, 10)
	var capErr *CapacityError
	if !errors.As(err, &capErr) || capErr.Reason != ReasonInodes {
		t.Fatalf("err = %v, want ReasonInodes", err)
	}
	fs.err = errors.New("statfs unavailable")
	_, err = g.Acquire("no-fs", 1, 0)
	if !errors.As(err, &capErr) || capErr.Reason != ReasonStatfs {
		t.Fatalf("err = %v, want ReasonStatfs", err)
	}
}

func TestGateReleaseIsIdempotentAndScopedToLease(t *testing.T) {
	fs := &fakeFS{usage: MountUsage{TotalBytes: 1000, FreeBytes: 500, TotalInodes: 100, FreeInodes: 100}}
	g, _ := newTestGate(t, fs, Config{ReserveBytes: 100, StopPercent: 99, WarningPercent: 50})
	lease, err := g.Acquire("job", 50, 0)
	if err != nil {
		t.Fatal(err)
	}
	lease.Release()
	lease.Release()
	if snap := g.Snapshot(); snap.ActiveReservations != 0 || snap.ReservedBytes != 0 {
		t.Fatalf("snapshot after release = %+v", snap)
	}
}

func TestNewRejectsInvalidThresholds(t *testing.T) {
	if _, err := New(Config{Path: "/data", WarningPercent: 95, StopPercent: 90}, Options{}); err == nil {
		t.Fatal("warning >= stop must be rejected")
	}
	if _, err := New(Config{}, Options{}); err == nil {
		t.Fatal("missing path must be rejected")
	}
}
