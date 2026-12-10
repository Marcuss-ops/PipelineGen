package naming

import "testing"

// TestClipSegmentFilename_IncludesSourceToken pins ticket 06: two runs that
// publish into the same resolved folder must not both produce clip_001.mp4.
func TestClipSegmentFilename_IncludesSourceToken(t *testing.T) {
	got := ClipSegmentFilename(1, "IJo4-GdYRt0", "")
	if want := "clip_001__IJo4-GdYRt0.mp4"; got != want {
		t.Fatalf("ClipSegmentFilename = %q, want %q", got, want)
	}

	other := ClipSegmentFilename(1, "TJ-XrM0tzzE", "")
	if got == other {
		t.Fatalf("different sources produced the same filename %q", got)
	}
}

// TestClipSegmentFilename_FallsBackToYouTubeURL pins the URL-derived token and
// the historical name for sources without an ID.
func TestClipSegmentFilename_FallsBackToYouTubeURL(t *testing.T) {
	got := ClipSegmentFilename(7, "", "https://www.youtube.com/watch?v=jNQXAC9IVRw")
	if want := "clip_007__jNQXAC9IVRw.mp4"; got != want {
		t.Fatalf("ClipSegmentFilename = %q, want %q", got, want)
	}

	if got := ClipSegmentFilename(7, "", "https://cdn.example.test/a.mp4"); got != "clip_007.mp4" {
		t.Fatalf("non-video-ID source = %q, want historical clip_007.mp4", got)
	}
}
