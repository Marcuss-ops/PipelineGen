package config

import (
	"reflect"
	"testing"
)

// TestClipRenderDeliveryModeDefaultIsObjectStore is Ticket 07: Drive is no
// longer the implicit destination of a rendered clip. A standalone clip.render
// run must stop at the ObjectStore unless the operator opts into `drive`.
func TestClipRenderDeliveryModeDefaultIsObjectStore(t *testing.T) {
	field, ok := reflect.TypeOf(JobsConfig{}).FieldByName("ClipRenderDeliveryMode")
	if !ok {
		t.Fatal("JobsConfig.ClipRenderDeliveryMode is missing")
	}
	if got := field.Tag.Get("default"); got != ClipRenderDeliveryObjectStore {
		t.Fatalf("clip_render_delivery_mode default = %q, want %q", got, ClipRenderDeliveryObjectStore)
	}
}

func TestNormalizeClipRenderDeliveryMode(t *testing.T) {
	cases := []struct {
		in      string
		want    string
		wantErr bool
	}{
		{in: "", want: ClipRenderDeliveryObjectStore},
		{in: "drive", want: ClipRenderDeliveryDrive},
		{in: " Object_Store ", want: ClipRenderDeliveryObjectStore},
		{in: "BOTH", want: ClipRenderDeliveryBoth},
		{in: "s3", wantErr: true},
	}
	for _, tc := range cases {
		got, err := NormalizeClipRenderDeliveryMode(tc.in)
		if tc.wantErr {
			if err == nil {
				t.Errorf("NormalizeClipRenderDeliveryMode(%q) = %q, want error", tc.in, got)
			}
			continue
		}
		if err != nil || got != tc.want {
			t.Errorf("NormalizeClipRenderDeliveryMode(%q) = %q, %v; want %q", tc.in, got, err, tc.want)
		}
	}
}
