package remotejob

import (
	"errors"
	"net"
	"net/http"
	"net/url"
	"testing"
)

func TestRetryableRemoteRequestOnlyReplaysSafeOperations(t *testing.T) {
	transient := ErrRemoteTransient
	dialFailure := &url.Error{Op: "Post", URL: "https://master/api/v1/jobs/pre", Err: &net.OpError{Op: "dial", Net: "tcp", Err: errors.New("i/o timeout")}}
	cases := []struct {
		name, method, path string
		err                error
		replaySafe         bool
		want               bool
	}{
		{"prepare dial failed before send", http.MethodPost, "/api/v1/jobs/pre", dialFailure, false, true},
		{"prepare response may have been lost", http.MethodPost, "/api/v1/jobs/pre", transient, false, false},
		{"prepare with idempotency key is replayable", http.MethodPost, "/api/v1/jobs/pre", transient, true, true},
		{"get can retry", http.MethodGet, "/api/v1/jobs/j1", transient, false, true},
		{"finalize is keyed by job", http.MethodPost, "/api/v1/jobs/j1/finalize", transient, false, true},
		{"other post is not replayed", http.MethodPost, "/api/v1/jobs/j1/upload", transient, false, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := retryableRemoteRequest(tc.method, tc.path, tc.err, tc.replaySafe); got != tc.want {
				t.Fatalf("retryableRemoteRequest() = %t, want %t", got, tc.want)
			}
		})
	}
}
