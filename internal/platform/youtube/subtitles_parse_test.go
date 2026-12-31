package youtube

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// rollingVTTFixture is a miniature of YouTube's auto-caption stream: each
// sentence arrives twice, first as the in-progress render and then as the
// final one, with the same start and an extended end.
const rollingVTTFixture = `WEBVTT
Kind: captions
Language: it

00:00:12.400 --> 00:00:13.120
e mia sorella siamo

00:00:12.400 --> 00:00:13.800
e mia sorella siamo insieme da tutta la vita

00:00:14.000 --> 00:00:15.200
insieme da tutta la vita e nessuno ci può separare

00:00:16.000 --> 00:00:17.000
Nessuno ci può separare davvero
`

func writeVTTFixture(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "captions.it.vtt")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	return path
}

// TestParseVTTEntriesCollapsesRollingCues pins the structured path to the same
// normalization the plain-text path already had (ticket
// rossella-izzo-clips-20261212/08): the progressive render of a sentence must
// not reach JSON consumers as its own cue.
func TestParseVTTEntriesCollapsesRollingCues(t *testing.T) {
	path := writeVTTFixture(t, rollingVTTFixture)

	entries, err := ParseVTTEntries(path, 0, 0)
	if err != nil {
		t.Fatalf("ParseVTTEntries: %v", err)
	}
	if got, want := len(entries), 3; got != want {
		t.Fatalf("cue count = %d, want %d (rolling pair must collapse): %+v", got, want, entries)
	}

	joined := strings.ToLower(strings.Join(texts(entries), " "))
	if got := strings.Count(joined, "insieme da tutta la vita"); got != 1 {
		t.Fatalf("sentence appears %d times in %q, want once", got, joined)
	}
	if entries[0].Text == "" || entries[0].End <= entries[0].Start {
		t.Fatalf("first cue lost its text or window: %+v", entries[0])
	}
}

// TestParseVTTEntriesStripsRepeatedOverlap keeps the word-level overlap strip
// in place on the structured path too.
func TestParseVTTEntriesStripsRepeatedOverlap(t *testing.T) {
	path := writeVTTFixture(t, rollingVTTFixture)

	entries, err := ParseVTTEntries(path, 0, 0)
	if err != nil {
		t.Fatalf("ParseVTTEntries: %v", err)
	}
	if len(entries) < 2 {
		t.Fatalf("expected at least two cues, got %+v", entries)
	}
	second := strings.ToLower(entries[1].Text)
	if strings.HasPrefix(second, "insieme da tutta la vita") {
		t.Fatalf("second cue still repeats the previous overlap: %q", entries[1].Text)
	}
}

// TestParseVTTEntriesSingleCueUnchanged is the control: one cue in, one cue
// out, with its window intact.
func TestParseVTTEntriesSingleCueUnchanged(t *testing.T) {
	path := writeVTTFixture(t, `WEBVTT

00:00:01.000 --> 00:00:02.500
una frase sola
`)
	entries, err := ParseVTTEntries(path, 0, 0)
	if err != nil {
		t.Fatalf("ParseVTTEntries: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("cue count = %d, want 1: %+v", len(entries), entries)
	}
	if entries[0].Text != "una frase sola" {
		t.Fatalf("text = %q", entries[0].Text)
	}
}

func texts(entries []TimedEntry) []string {
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		out = append(out, e.Text)
	}
	return out
}

func TestStripTranscriptArtifactsRemovesLocalizedMusicCue(t *testing.T) {
	for _, input := range []string{"[musica]", "Testo [musica] parlato", "[MUSICA]"} {
		if got := stripTranscriptArtifacts(input); got == input || got == "[musica]" {
			t.Errorf("stripTranscriptArtifacts(%q) = %q, want the annotation removed", input, got)
		}
	}
	if got := stripTranscriptArtifacts("Testo [musica] parlato"); got != "Testo parlato" {
		t.Fatalf("inline annotation result = %q, want %q", got, "Testo parlato")
	}
}
