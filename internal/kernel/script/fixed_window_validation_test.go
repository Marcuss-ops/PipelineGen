package script

import (
	"strings"
	"testing"
)

// TestFixedSectionWindowErrorsUsesTheShortestClip pins the 2026-12-06 failure:
// one playback policy is applied to every intro clip, so a 9 s window over a
// 6.486 s hook is impossible even though the other four clips are long enough.
func TestFixedSectionWindowErrorsUsesTheShortestClip(t *testing.T) {
	section := &FixedSection{
		ClipIDs:  []string{"long-a", "short", "long-b"},
		Playback: FixedPlaybackPolicy{AudioMode: FixedPlaybackOriginalClip, SourceOutMS: 9000},
	}
	durations := map[string]int64{"long-a": 13930, "short": 6486, "long-b": 12416}
	problems := FixedSectionWindowErrors(section, durations)
	if len(problems) != 1 {
		t.Fatalf("problems = %v, want one finding for the short clip", problems)
	}
	for _, want := range []string{"clip short", "[0,9000]ms", "6486ms"} {
		if !strings.Contains(problems[0], want) {
			t.Fatalf("problem missing %q: %s", want, problems[0])
		}
	}
}

func TestFixedSectionWindowErrorsAcceptsAWindowAllClipsCanFulfill(t *testing.T) {
	section := &FixedSection{
		ClipIDs:  []string{"long-a", "short"},
		Playback: FixedPlaybackPolicy{AudioMode: FixedPlaybackOriginalClip, SourceOutMS: 6000},
	}
	if problems := FixedSectionWindowErrors(section, map[string]int64{"long-a": 13930, "short": 6486}); len(problems) != 0 {
		t.Fatalf("problems = %v, want green", problems)
	}
}

// A clip whose duration the catalog cannot measure is the asset gate's finding,
// not this one: the window check must not fail on a number it does not have.
func TestFixedSectionWindowErrorsSkipsUnknownDurations(t *testing.T) {
	section := &FixedSection{
		ClipIDs:  []string{"unknown", "short"},
		Playback: FixedPlaybackPolicy{AudioMode: FixedPlaybackOriginalClip, SourceOutMS: 6000},
	}
	if problems := FixedSectionWindowErrors(section, map[string]int64{"short": 6486}); len(problems) != 0 {
		t.Fatalf("problems = %v, want no finding without a measured duration", problems)
	}
}

func TestFixedSectionWindowErrorsRejectsOffsetPastTheEnd(t *testing.T) {
	section := &FixedSection{
		ClipIDs:  []string{"short"},
		Playback: FixedPlaybackPolicy{AudioMode: FixedPlaybackOriginalClip, SourceInMS: 7000, SourceOutMS: 9000},
	}
	problems := FixedSectionWindowErrors(section, map[string]int64{"short": 6486})
	if len(problems) != 1 || !strings.Contains(problems[0], "source_in_ms 7000ms") {
		t.Fatalf("problems = %v, want a source_in_ms finding", problems)
	}
}

func TestFixedSectionWindowErrorsIgnoresMissingSection(t *testing.T) {
	if problems := FixedSectionWindowErrors(nil, map[string]int64{"short": 6486}); len(problems) != 0 {
		t.Fatalf("problems = %v, want none for a nil section", problems)
	}
}
