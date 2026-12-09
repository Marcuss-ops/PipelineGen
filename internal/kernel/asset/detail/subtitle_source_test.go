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
