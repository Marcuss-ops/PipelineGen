package outboxevents

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestIsSQLiteBusyAndBoundedDelay(t *testing.T) {
	for _, err := range []error{
		errors.New("database is locked (5)"),
		errors.New("SQLITE_BUSY"),
		errors.New("database table is locked"),
	} {
		if !IsSQLiteBusy(err) {
			t.Fatalf("busy error not recognized: %v", err)
		}
	}
	if IsSQLiteBusy(errors.New("constraint failed")) {
		t.Fatal("permanent error classified as busy")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	delay, ok := boundedBusyDelay(ctx, 3, 50*time.Millisecond)
	if !ok || delay >= 20*time.Millisecond {
		t.Fatalf("delay must fit inside the deadline: %v ok=%v", delay, ok)
	}
	expired, cancelExpired := context.WithCancel(context.Background())
	cancelExpired()
	if _, ok := boundedBusyDelay(expired, 0, time.Millisecond); ok {
		t.Fatal("cancelled context must not wait")
	}
	if !waitBusy(context.Background(), 0, time.Millisecond) {
		t.Fatal("bounded wait should complete inside a live context")
	}
}
