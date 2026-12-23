package script

import (
	"strings"
	"testing"
)

// TestFixedSectionWindowWarningsClampsShortestClip pins the 2026-12-23
// correction: a 9 s window over a 6.486 s hook is normalized, not rejected.
func TestFixedSectionWindowWarningsClampsShortestClip(t *testing.T) {
	section := &FixedSection{
		ClipIDs:  []string{"long-a", "short", "long-b"},
		Playback: FixedPlaybackPolicy{AudioMode: FixedPlaybackOriginalClip, SourceOutMS: 9000},
	}
	durations := map[string]int64{"long-a": 13930, "short": 6486, "long-b": 12416}
	notes := FixedSectionWindowWarnings(section, durations)
	if len(notes) != 1 {
		t.Fatalf("notes = %v, want one finding for the short clip", notes)
	}
	for _, want := range []string{"clip short", "verrà limitata", "6486ms"} {
		if !strings.Contains(notes[0], want) {
			t.Fatalf("note missing %q: %s", want, notes[0])
		}
	}
}

func TestFixedSectionWindowWarningsAcceptsAWindowAllClipsCanFulfill(t *testing.T) {
	section := &FixedSection{
		ClipIDs:  []string{"long-a", "short"},
		Playback: FixedPlaybackPolicy{AudioMode: FixedPlaybackOriginalClip, SourceOutMS: 6000},
	}
	if notes := FixedSectionWindowWarnings(section, map[string]int64{"long-a": 13930, "short": 6486}); len(notes) != 0 {
		t.Fatalf("notes = %v, want green", notes)
	}
}

func TestFixedSectionWindowWarningsSkipsUnknownDurations(t *testing.T) {
	section := &FixedSection{
		ClipIDs:  []string{"unknown", "short"},
		Playback: FixedPlaybackPolicy{AudioMode: FixedPlaybackOriginalClip, SourceOutMS: 6000},
	}
	if notes := FixedSectionWindowWarnings(section, map[string]int64{"short": 6486}); len(notes) != 0 {
		t.Fatalf("notes = %v, want no finding without a measured duration", notes)
	}
}

func TestFixedSectionWindowWarningsReportsOffsetPastTheEnd(t *testing.T) {
	section := &FixedSection{
		ClipIDs:  []string{"short"},
		Playback: FixedPlaybackPolicy{AudioMode: FixedPlaybackOriginalClip, SourceInMS: 7000, SourceOutMS: 9000},
	}
	notes := FixedSectionWindowWarnings(section, map[string]int64{"short": 6486})
	if len(notes) != 1 || !strings.Contains(notes[0], "source_in_ms 7000ms") {
		t.Fatalf("notes = %v, want a source_in_ms finding", notes)
	}
}

func TestFixedSectionWindowWarningsIgnoresMissingSection(t *testing.T) {
	if notes := FixedSectionWindowWarnings(nil, map[string]int64{"short": 6486}); len(notes) != 0 {
		t.Fatalf("notes = %v, want none for a nil section", notes)
	}
}
