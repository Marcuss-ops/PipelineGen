package voicelanguage

import (
	"errors"
	"strings"
	"testing"
)

func TestRemyIsRejectedForItalianWithAlternatives(t *testing.T) {
	err := Validate("it-IT", "fr-FR-RemyMultilingualNeural")
	var unsupported *UnsupportedError
	if !errors.As(err, &unsupported) {
		t.Fatalf("Validate = %v, want *UnsupportedError", err)
	}
	if unsupported.Code() != "TTS_VOICE_LANGUAGE_UNSUPPORTED" {
		t.Fatalf("code = %q", unsupported.Code())
	}
	if len(unsupported.Alternatives) == 0 || !contains(unsupported.Alternatives, "it-IT-GiuseppeNeural") {
		t.Fatalf("alternatives = %v, want a certified Italian voice", unsupported.Alternatives)
	}
	if !strings.Contains(err.Error(), "non supporta it") {
		t.Fatalf("message does not name the language: %v", err)
	}
}

func TestRemyAllowsFrench(t *testing.T) {
	if err := Validate("fr-FR", "fr-FR-RemyMultilingualNeural"); err != nil {
		t.Fatalf("French Remy rejected: %v", err)
	}
}

func TestItalianVoicesAllowItalian(t *testing.T) {
	for _, voice := range []string{"it-IT-GiuseppeNeural", "it-IT-DiegoNeural", "it-IT-GiuseppeMultilingualNeural"} {
		if err := Validate("it", voice); err != nil {
			t.Fatalf("%s rejected for Italian: %v", voice, err)
		}
	}
}

func TestUnknownVoiceIsNotRestrictedHere(t *testing.T) {
	if err := Validate("it", "custom-deployment-voice"); err != nil {
		t.Fatalf("unknown deployment voice rejected: %v", err)
	}
}

func TestBaseNormalizesLocale(t *testing.T) {
	for input, want := range map[string]string{"pt_BR": "pt", "it-IT": "it", " FR-fr ": "fr", "": ""} {
		if got := Base(input); got != want {
			t.Fatalf("Base(%q) = %q, want %q", input, got, want)
		}
	}
}

func contains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
