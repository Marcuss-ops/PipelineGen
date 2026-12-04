package finaljob

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestFinalVideoFilenameSanitizesAndExtends(t *testing.T) {
	cases := []struct {
		name  string
		names []string
		want  string
	}{
		{"first non-empty wins", []string{"", "  ", "Titolo"}, "Titolo.mp4"},
		{"keeps the mp4 extension", []string{"Titolo.MP4"}, "Titolo.MP4"},
		{"unsafe characters", []string{"a/b:c*d?e"}, "a-b-c-d-e.mp4"},
		{"neutral fallback", nil, "final_video.mp4"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := FinalVideoFilename(tc.names...); got != tc.want {
				t.Fatalf("FinalVideoFilename(%q) = %q, want %q", tc.names, got, tc.want)
			}
		})
	}
}

// TestDeliveryPlanEntryKeepsLegacyWireShape pins forward compatibility: the
// per-job routing fields are additive, so a plan entry without them serializes
// exactly as the deployed Master already expects.
func TestDeliveryPlanEntryKeepsLegacyWireShape(t *testing.T) {
	legacy, err := json.Marshal(DeliveryPlanEntryV1{DestinationID: "dest-1"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(legacy), "folder_id") || strings.Contains(string(legacy), "filename") {
		t.Fatalf("legacy entry gained routing fields: %s", legacy)
	}
	pinned, err := json.Marshal(DeliveryPlanEntryV1{DestinationID: "dest-1", FolderID: "folder-1", Filename: "Titolo.mp4"})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"folder_id":"folder-1"`, `"filename":"Titolo.mp4"`} {
		if !strings.Contains(string(pinned), want) {
			t.Fatalf("pinned entry %s lacks %s", pinned, want)
		}
	}
}
