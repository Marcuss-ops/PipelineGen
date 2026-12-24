package concurrency

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestLimiterAcquireRespectsContext(t *testing.T) {
	l := NewLimiter(1)
	release, err := l.Acquire(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	if _, err := l.Acquire(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected deadline error on saturated limiter, got %v", err)
	}
	release()
	release() // idempotent
	ctx2, cancel2 := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel2()
	release2, err := l.Acquire(ctx2)
	if err != nil {
		t.Fatalf("release must free the slot: %v", err)
	}
	release2()
}

func TestLimiterNilIsNoOp(t *testing.T) {
	var l *Limiter
	release, err := l.Acquire(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	release()
	if l.InFlight() != 0 || l.Cap() != 0 {
		t.Fatal("nil limiter must report zero values")
	}
}
