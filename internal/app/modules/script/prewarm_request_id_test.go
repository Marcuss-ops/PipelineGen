package script

import (
	"strings"
	"testing"
)

func TestPrewarmRequestIDIsBoundedUniqueAndStable(t *testing.T) {
	long := strings.Repeat("a", 129)
	unicode := strings.Repeat("∫", 50) // 150 bytes
	cases := []struct {
		name   string
		legacy string
		parts  []string
	}{
		{"short", "run-42-prewarm-1", []string{"run-42"}},
		{"42 bytes", strings.Repeat("a", 42), []string{strings.Repeat("a", 42)}},
		{"127 bytes", strings.Repeat("a", 127), []string{strings.Repeat("a", 127)}},
		{"128 bytes", strings.Repeat("a", 128), []string{strings.Repeat("a", 128)}},
		{"129 bytes", long, []string{long}},
		{"unicode", unicode, []string{unicode}},
	}
	seen := map[string]bool{}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			id := boundedPrewarmRequestID(tc.legacy, tc.parts...)
			if len(id) > 128 || strings.TrimSpace(id) == "" {
				t.Fatalf("id length=%d value=%q", len(id), id)
			}
			if strings.ContainsAny(id, "∫") {
				t.Fatalf("id is not ASCII: %q", id)
			}
			if again := boundedPrewarmRequestID(tc.legacy, tc.parts...); again != id {
				t.Fatalf("replay changed id: %q -> %q", id, again)
			}
			if seen[id] {
				t.Fatalf("duplicate id %q", id)
			}
			seen[id] = true
		})
	}
	if boundedPrewarmRequestID(strings.Repeat("x", 129), "a|bc") == boundedPrewarmRequestID(strings.Repeat("x", 129), "ab|c") {
		t.Fatal("ambiguous tuple encoding collided")
	}
	if prewarmBatchRequestID(strings.Repeat("x", 129), "worker", 1) == prewarmRefreshRequestID(strings.Repeat("x", 129), "worker", 1) {
		t.Fatal("refresh must have a distinct id")
	}
	if got := boundedPrewarmRequestID("keep-this-short-id", "run"); got != "keep-this-short-id" {
		t.Fatalf("short replay id changed: %q", got)
	}
}
