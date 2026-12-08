package config

import (
	"reflect"
	"testing"
)

// TestYouTubeClipDeliveryModeDefaultIsSync pins the safe default: an
// unconfigured deployment keeps uploading before the commit, so the deferred
// mode (whose row carries delivery_status=pending for a moment) is always an
// explicit operator choice.
func TestYouTubeClipDeliveryModeDefaultIsSync(t *testing.T) {
	field, ok := reflect.TypeOf(JobsConfig{}).FieldByName("YouTubeClipDeliveryMode")
	if !ok {
		t.Fatal("JobsConfig.YouTubeClipDeliveryMode is missing")
	}
	if got := field.Tag.Get("default"); got != YouTubeClipDeliverySync {
		t.Fatalf("youtube_clip_delivery_mode default = %q, want %q", got, YouTubeClipDeliverySync)
	}
	if got := field.Tag.Get("env"); got != "VELOX_YOUTUBE_CLIP_DELIVERY_MODE" {
		t.Fatalf("youtube_clip_delivery_mode env tag = %q", got)
	}
}

func TestNormalizeYouTubeClipDeliveryMode(t *testing.T) {
	cases := []struct {
		in      string
		want    string
		wantErr bool
	}{
		{"", YouTubeClipDeliverySync, false},
		{"sync", YouTubeClipDeliverySync, false},
		{"DEFERRED", YouTubeClipDeliveryDeferred, false},
		{" deferred ", YouTubeClipDeliveryDeferred, false},
		{"async", "", true},
	}
	for _, tc := range cases {
		got, err := NormalizeYouTubeClipDeliveryMode(tc.in)
		if tc.wantErr {
			if err == nil {
				t.Errorf("NormalizeYouTubeClipDeliveryMode(%q) = %q, want error", tc.in, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("NormalizeYouTubeClipDeliveryMode(%q): %v", tc.in, err)
			continue
		}
		if got != tc.want {
			t.Errorf("NormalizeYouTubeClipDeliveryMode(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
