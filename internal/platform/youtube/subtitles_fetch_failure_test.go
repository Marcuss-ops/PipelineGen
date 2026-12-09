package youtube

import (
	"errors"
	"strings"
	"testing"
)

func TestSubtitleRunFailure_NoCaptionsIsSilent(t *testing.T) {
	if err := subtitleRunFailure(errors.New("exit status 1"), "WARNING: video has no subtitles"); err != nil {
		t.Fatalf("no-captions output must be silent, got %v", err)
	}
}

func TestSubtitleRunFailure_PreservesAuthError(t *testing.T) {
	err := subtitleRunFailure(errors.New("exit status 1"), "ERROR: Sign in to confirm you’re not a bot")
	if err == nil || !strings.Contains(err.Error(), "Sign in to confirm") {
		t.Fatalf("auth failure lost: %v", err)
	}
}

func TestFetchLangPreference_RequestedWins(t *testing.T) {
	got := fetchLangPreference("en", "it,en")
	if !strings.HasPrefix(got, "en,") {
		t.Fatalf("requested language must be first, got %q", got)
	}
	if !strings.Contains(got, "en-orig") && !strings.Contains(got, "it") {
		t.Fatalf("configured fallback lost: %q", got)
	}
}
