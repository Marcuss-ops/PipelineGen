package remotejob

import (
	"net/http"
	"testing"
	"time"
)

func TestParseRetryAfterAcceptsSecondsAndHTTPDates(t *testing.T) {
	if got := parseRetryAfter("7"); got != 7*time.Second {
		t.Fatalf("seconds form = %s, want 7s", got)
	}
	future := time.Now().Add(2 * time.Second).UTC().Format(http.TimeFormat)
	if got := parseRetryAfter(future); got < time.Second || got > 3*time.Second {
		t.Fatalf("date form = %s, want a value near 2s", got)
	}
	past := time.Now().Add(-time.Hour).UTC().Format(http.TimeFormat)
	if got := parseRetryAfter(past); got != 0 {
		t.Fatalf("past date = %s, want 0", got)
	}
	for _, raw := range []string{"", "0", "-3", "not-a-date"} {
		if got := parseRetryAfter(raw); got != 0 {
			t.Fatalf("parseRetryAfter(%q) = %s, want 0", raw, got)
		}
	}
}
