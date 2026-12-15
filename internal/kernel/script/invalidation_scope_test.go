package script

import (
	"strings"
	"testing"
)

func TestValidateEnvelopeAcceptsKnownInvalidationScopes(t *testing.T) {
	for _, scope := range []string{"tts", "render", "audio_master", "final_assembly", "assets"} {
		env := &GenerationEnvelopeV2{
			Version:           EnvelopeVersionCanonical,
			Preset:            PresetCustom,
			InvalidationScope: []string{scope},
		}
		// Stop after the scope gate: a valid scope reaches the item-count error.
		err := env.Validate()
		if err == nil || strings.Contains(err.Error(), "invalidation_scope") {
			t.Fatalf("scope %q rejected: %v", scope, err)
		}
	}
}

func TestValidateEnvelopeRejectsUnknownInvalidationScope(t *testing.T) {
	env := &GenerationEnvelopeV2{
		Version:           EnvelopeVersionCanonical,
		Preset:            PresetCustom,
		InvalidationScope: []string{"tts", "everything"},
	}
	err := env.Validate()
	if err == nil || !strings.Contains(err.Error(), "invalidation_scope") || !strings.Contains(err.Error(), "everything") {
		t.Fatalf("err = %v, want unknown invalidation scope refusal", err)
	}
}
