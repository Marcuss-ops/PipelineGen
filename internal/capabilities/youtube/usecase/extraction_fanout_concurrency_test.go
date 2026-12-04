package usecase

import (
	"testing"

	youtubetypes "github.com/Marcuss-ops/PipelineGen/internal/capabilities/youtube/dto"
)

// The fan-out width is the service budget unless the request explicitly asks
// for a smaller run. A request can never widen the operator's host limit, and
// the zero value keeps the historical "use the service default" behaviour.
func TestFanOutConcurrencyHonoursTheRequestCap(t *testing.T) {
	service := &ExtractionService{maxConcurrentVideos: 4}
	cases := []struct {
		name string
		req  *youtubetypes.ExtractRequest
		want int
	}{
		{name: "nil request uses the service default", req: nil, want: 4},
		{name: "zero concurrency uses the service default", req: &youtubetypes.ExtractRequest{}, want: 4},
		{name: "a smaller request narrows the fan-out", req: &youtubetypes.ExtractRequest{Concurrency: 2}, want: 2},
		{name: "one keeps a single lane", req: &youtubetypes.ExtractRequest{Concurrency: 1}, want: 1},
		{name: "a larger request cannot widen the host budget", req: &youtubetypes.ExtractRequest{Concurrency: 16}, want: 4},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			if got := service.fanOutConcurrency(test.req); got != test.want {
				t.Fatalf("fanOutConcurrency = %d, want %d", got, test.want)
			}
		})
	}
}

// A malformed service limit must still leave one lane rather than a zero-sized
// semaphore (which would deadlock every segment goroutine).
func TestFanOutConcurrencyNeverDropsBelowOneLane(t *testing.T) {
	service := &ExtractionService{maxConcurrentVideos: 0}
	if got := service.fanOutConcurrency(&youtubetypes.ExtractRequest{Concurrency: 8}); got != 1 {
		t.Fatalf("fanOutConcurrency = %d, want the fail-safe single lane", got)
	}
}
