package config

import (
	"reflect"
	"testing"
)

// TestYoutubeCutCopyFirstDefaultTrue pins the canary default: the copy-first
// decision stays enabled unless an operator explicitly disables it.
func TestYoutubeCutCopyFirstDefaultTrue(t *testing.T) {
	field, ok := reflect.TypeOf(JobsConfig{}).FieldByName("YoutubeCutCopyFirst")
	if !ok {
		t.Fatal("JobsConfig.YoutubeCutCopyFirst is missing")
	}
	if got := field.Tag.Get("default"); got != "true" {
		t.Fatalf("default tag = %q, want true", got)
	}
	if got := field.Tag.Get("env"); got != "VELOX_YOUTUBE_CUT_COPY_FIRST" {
		t.Fatalf("env tag = %q", got)
	}
}
