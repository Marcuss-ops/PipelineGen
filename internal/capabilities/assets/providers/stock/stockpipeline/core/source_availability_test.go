package core

import (
	"errors"
	"testing"
)

// TestIsRegionUnavailableError pins the classifier markers so a reworded
// generic download failure is never mistaken for a country restriction
// (ticket 03).
func TestIsRegionUnavailableError(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{"uploader restriction", errors.New("ERROR: [youtube] e3aj0BGr4QE: The uploader has not made this video available in your country. This video is available in Italy, San Marino, Holy See (Vatican City State)."), true},
		{"country", errors.New("This video is not available in your country"), true},
		{"short country", errors.New("available in your country"), true},
		{"geo", errors.New("geo-restricted upload"), true},
		{"forbidden", errors.New("HTTP Error 403: Forbidden"), false},
		{"nil", nil, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := IsRegionUnavailableError(tc.err); got != tc.want {
				t.Fatalf("IsRegionUnavailableError(%v) = %v, want %v", tc.err, got, tc.want)
			}
		})
	}
}

// TestDropDirectURLs_KeepsOrderAndOnlyExcludesNamedSources pins the exclusion
// partition used by skip_unavailable_sources: the surviving sources stay in
// caller order and the blocked URL is gone.
func TestDropDirectURLs_KeepsOrderAndOnlyExcludesNamedSources(t *testing.T) {
	urls := []string{
		"https://www.youtube.com/watch?v=e3aj0BGr4QE",
		"https://www.youtube.com/watch?v=jNQXAC9IVRw",
		"https://www.youtube.com/watch?v=aqz-KE-bpKQ",
	}
	excluded := map[string]string{"https://www.youtube.com/watch?v=e3aj0BGr4QE": "geo-blocked"}

	got := DropDirectURLs(urls, excluded)
	want := []string{urls[1], urls[2]}
	if len(got) != len(want) {
		t.Fatalf("DropDirectURLs = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("DropDirectURLs[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}
