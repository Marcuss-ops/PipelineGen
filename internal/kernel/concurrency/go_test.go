package concurrency

import (
	"context"
	"strings"
	"testing"
)

func TestGoRecoversPanic(t *testing.T) {
	err := <-Go(context.Background(), "test", func() error {
		panic("boom")
	})
	if err == nil || !strings.Contains(err.Error(), "panic: boom") {
		t.Fatalf("expected recovered panic error, got %v", err)
	}
}

func TestGoReturnsNilOnSuccess(t *testing.T) {
	if err := <-Go(context.Background(), "test", func() error { return nil }); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestRecoverSetsError(t *testing.T) {
	err := func() (err error) {
		defer Recover("test", &err)
		panic("kaboom")
	}()
	if err == nil || !strings.Contains(err.Error(), "kaboom") {
		t.Fatalf("expected recovered error, got %v", err)
	}
}
