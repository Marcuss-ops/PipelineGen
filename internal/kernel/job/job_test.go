package job

import (
	"testing"
	"time"
)

func TestJobElapsedMSUnknownWhenNeverStarted(t *testing.T) {
	j := &Job{Status: StatusCancelled, UpdatedAt: time.Now()}
	if _, ok := j.ElapsedMS(); ok {
		t.Fatal("a job that never started must report unknown elapsed time")
	}
	started := time.Now().Add(-3 * time.Minute)
	ended := started.Add(90 * time.Second)
	j.StartedAt, j.CancelledAt = &started, &ended
	if got, ok := j.ElapsedMS(); !ok || got < 89_000 || got > 91_000 {
		t.Fatalf("elapsed = %d ms (ok=%v), want ~90000", got, ok)
	}
}
