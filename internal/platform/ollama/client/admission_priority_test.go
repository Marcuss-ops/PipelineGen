package client

import (
	"context"
	"sync"
	"testing"
	"time"
)

func newPriorityTestAdmission(limit int) *ollamaAdmission {
	admission := &ollamaAdmission{limit: limit}
	admission.cond = sync.NewCond(&admission.mu)
	return admission
}

func TestAdmissionForegroundJumpsQueuedBackground(t *testing.T) {
	admission := newPriorityTestAdmission(1)
	ctx := context.Background()
	if _, err := admission.acquire(ctx, PriorityBackground); err != nil {
		t.Fatal(err)
	}

	backgroundDone := make(chan error, 1)
	go func() {
		_, err := admission.acquire(ctx, PriorityBackground)
		backgroundDone <- err
	}()
	// Give the background waiter time to park.
	time.Sleep(20 * time.Millisecond)

	foregroundDone := make(chan error, 1)
	go func() {
		_, err := admission.acquire(ctx, PriorityForeground)
		foregroundDone <- err
	}()
	time.Sleep(20 * time.Millisecond)

	// Release the holder: the foreground waiter must win the slot.
	admission.release()
	select {
	case err := <-foregroundDone:
		if err != nil {
			t.Fatalf("foreground acquire: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("foreground request did not win the free slot")
	}
	select {
	case <-backgroundDone:
		t.Fatal("background request acquired while foreground was waiting")
	case <-time.After(50 * time.Millisecond):
	}
	// The foreground holder releases; only now may background proceed.
	admission.release()
	select {
	case err := <-backgroundDone:
		if err != nil {
			t.Fatalf("background acquire: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("background request did not proceed after foreground finished")
	}
	admission.release()
}

func TestAdmissionBackgroundCannotTakeFreeSlotWhileForegroundWaits(t *testing.T) {
	admission := newPriorityTestAdmission(1)
	ctx := context.Background()
	if _, err := admission.acquire(ctx, PriorityBackground); err != nil {
		t.Fatal(err)
	}

	foregroundDone := make(chan error, 1)
	go func() {
		_, err := admission.acquire(ctx, PriorityForeground)
		foregroundDone <- err
	}()
	time.Sleep(20 * time.Millisecond)

	// Limit 1 is full; the foreground waiter is now ahead of any new
	// background request. Releasing makes only the foreground eligible.
	backgroundDone := make(chan error, 1)
	go func() {
		_, err := admission.acquire(ctx, PriorityBackground)
		backgroundDone <- err
	}()
	admission.release()
	select {
	case err := <-foregroundDone:
		if err != nil {
			t.Fatalf("foreground acquire: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("foreground waiter was not granted")
	}
	select {
	case <-backgroundDone:
		t.Fatal("background request took a slot while foreground was waiting")
	case <-time.After(50 * time.Millisecond):
	}
	admission.release()
	select {
	case err := <-backgroundDone:
		if err != nil {
			t.Fatalf("background acquire: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("background request never proceeded")
	}
	admission.release()
}

func TestAdmissionPriorityContextDefaultIsForeground(t *testing.T) {
	if got := requestPriority(context.Background()); got != PriorityForeground {
		t.Fatalf("default priority = %v, want foreground", got)
	}
	if got := requestPriority(WithBackgroundPriority(context.Background())); got != PriorityBackground {
		t.Fatalf("background context priority = %v, want background", got)
	}
	if got := requestPriority(WithForegroundPriority(WithBackgroundPriority(context.Background()))); got != PriorityForeground {
		t.Fatalf("foreground override priority = %v, want foreground", got)
	}
}

func TestAdmissionCancelledForegroundDoesNotBlockBackground(t *testing.T) {
	admission := newPriorityTestAdmission(1)
	if _, err := admission.acquire(context.Background(), PriorityBackground); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancelled := make(chan error, 1)
	go func() {
		_, err := admission.acquire(ctx, PriorityForeground)
		cancelled <- err
	}()
	time.Sleep(20 * time.Millisecond)
	cancel()
	select {
	case err := <-cancelled:
		if err == nil {
			t.Fatal("cancelled foreground acquire returned nil")
		}
	case <-time.After(time.Second):
		t.Fatal("cancelled foreground waiter did not return")
	}
	// No foreground is waiting anymore: background may take the released slot.
	admission.release()
	done := make(chan error, 1)
	go func() {
		_, err := admission.acquire(context.Background(), PriorityBackground)
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("background acquire after cancelled foreground: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("background was permanently blocked by a cancelled foreground waiter")
	}
	admission.release()
}
