package config

import (
	"reflect"
	"testing"
)

// TestSubtitleWindowGateShadowDefaultFalse pins the ticket-#137 rollback
// switch: the new subtitle-window certificate binding is enforced by default
// and the shadow flag only relaxes it when explicitly enabled.
func TestSubtitleWindowGateShadowDefaultFalse(t *testing.T) {
	field, ok := reflect.TypeOf(ScriptsConfig{}).FieldByName("SubtitleWindowGateShadow")
	if !ok {
		t.Fatal("ScriptsConfig.SubtitleWindowGateShadow is missing")
	}
	if got := field.Tag.Get("default"); got != "false" {
		t.Fatalf("default tag = %q, want false", got)
	}
	if got := field.Tag.Get("env"); got != "VELOX_SCRIPTS_SUBTITLE_WINDOW_GATE_SHADOW" {
		t.Fatalf("env tag = %q", got)
	}
}
