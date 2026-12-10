package detail

import "testing"

func TestUsableSubtitleSourceSharesTheRenderPredicate(t *testing.T) {
	cues := []TimedCue{{StartMs: 0, EndMs: 1200, Text: "ciao a tutti"}}
	source := &TextTrack{
		LanguageCode: "it", SourceLanguageCode: "it",
		TextKind: TextTrackTranscript, Status: TextTrackReady,
		IsCurrent: true, IsOriginal: true, TextContent: "ciao a tutti",
	}
	if !UsableSubtitleSource(source, cues) {
		t.Fatal("an original READY track with speech cues must be usable")
	}
	if UsableSubtitleSource(source, nil) {
		t.Fatal("a track without timed cues is not a subtitle source")
	}
	if UsableSubtitleSource(nil, cues) {
		t.Fatal("a nil track is not a subtitle source")
	}

	translation := *source
	translation.IsOriginal = false
	translation.SourceType = TextSourceTranslation
	translation.SourceLanguageCode = "en"
	if UsableSubtitleSource(&translation, cues) {
		t.Fatal("a previous translation must never become the source for the next locale")
	}

	prompt := *source
	prompt.TextContent = "Clip description: a man walks into the room"
	promptCues := []TimedCue{{StartMs: 0, EndMs: 1200, Text: "source text: a man walks into the room"}}
	if UsableSubtitleSource(&prompt, promptCues) {
		t.Fatal("prompt/brief text persisted as a transcript must not be burnable")
	}
}

func TestCuesWithinWindowMatchesTheRenderTrim(t *testing.T) {
	cues := []TimedCue{
		{StartMs: 0, EndMs: 900, Text: "prima"},
		{StartMs: 6000, EndMs: 8000, Text: "nel taglio"},
		{StartMs: 20000, EndMs: 24000, Text: "fuori finestra"},
		{StartMs: 1000, EndMs: 2000, Text: "   "},
	}
	// A 6.917 s narration window keeps the cues that intersect it, clamps the
	// straddling one to the window end and drops the later ones.
	got := CuesWithinWindow(cues, 0, 6917)
	if len(got) != 2 {
		t.Fatalf("expected 2 cues inside the window, got %d: %+v", len(got), got)
	}
	if got[1].EndMs != 6917 {
		t.Fatalf("a straddling cue must be clamped to the window end, got end=%d", got[1].EndMs)
	}
	if got[0].Text != "prima" || got[1].Text != "nel taglio" {
		t.Fatalf("unexpected cue selection: %+v", got)
	}
	// An offset window only keeps the cue that actually overlaps it.
	offset := CuesWithinWindow(cues, 18000, 22000)
	if len(offset) != 1 || offset[0].Text != "fuori finestra" {
		t.Fatalf("an offset window must select the cue that overlaps it: %+v", offset)
	}
	if offset[0].StartMs != 20000 || offset[0].EndMs != 22000 {
		t.Fatalf("the offset window must clamp both ends: %+v", offset[0])
	}
	// No window (end <= start) applies no temporal bound but still rejects
	// empty text and non-positive intervals.
	unbounded := CuesWithinWindow(cues, 0, 0)
	if len(unbounded) != 3 {
		t.Fatalf("an unbounded window must keep the three timed non-empty cues, got %d", len(unbounded))
	}
}

func TestUsableSubtitleSourceInWindowRejectsCuesOutsideTheRenderedWindow(t *testing.T) {
	source := &TextTrack{
		LanguageCode: "it", SourceLanguageCode: "it", IsOriginal: true,
		TextKind: TextTrackTranscript, Status: TextTrackReady, IsCurrent: true,
		TextContent: "si parla al secondo venti",
	}
	cues := []TimedCue{{StartMs: 20000, EndMs: 24000, Text: "si parla al secondo venti"}}
	if !UsableSubtitleSource(source, cues) {
		t.Fatal("the track itself is a valid source: the defect is the window")
	}
	if UsableSubtitleSource(source, cues) && UsableCuesWithinWindow(cues, 0, 6917) {
		t.Fatal("a 6.9 s window with no cue inside it cannot be captioned")
	}
	if !(UsableSubtitleSource(source, cues) && UsableCuesWithinWindow(cues, 18000, 24000)) {
		t.Fatal("the same cues are usable for the window that contains them")
	}
	if !(UsableSubtitleSource(source, cues) && UsableCuesWithinWindow(cues, 0, 0)) {
		t.Fatal("an unknown window must not fail the check")
	}
}

func TestReliableSubtitleSourceConfidenceFloor(t *testing.T) {
	low, high := 0.43, 0.91
	if ReliableSubtitleSource(&TextTrack{Confidence: &low}) {
		t.Fatal("a 0.43 confidence row is a misdetected language, not a source")
	}
	if !ReliableSubtitleSource(&TextTrack{Confidence: &high}) {
		t.Fatal("a 0.91 confidence row is a reliable source")
	}
	if !ReliableSubtitleSource(&TextTrack{}) {
		t.Fatal("legacy rows without confidence stay trusted")
	}
}
