package script

import (
	"strings"
	"testing"
)

func TestValidateOverlayGroupSFX(t *testing.T) {
	tests := []struct {
		name string
		json string
		want string
	}{
		{"valid policies", `{"images":{"mode":"fixed","asset_id":"asset","gain_db":-16,"duration_ms":250},"phrases":{"mode":"random","family":"transition"},"default":{"mode":"none"}}`, ""},
		{"cue at the entrance cap", `{"maps":{"mode":"fixed","asset_id":"asset","duration_ms":300}}`, ""},
		{"cue above the entrance cap", `{"maps":{"mode":"fixed","asset_id":"asset","duration_ms":301}}`, "duration_ms must be"},
		{"all editorial families", `{"images":{"mode":"random","family":"whoosh"},"phrases":{"mode":"random","family":"impact"},"maps":{"mode":"random","family":"riser"}}`, ""},
		{"unknown group", `{"mapz":{"mode":"none"}}`, "unsupported group"},
		{"unknown mode", `{"maps":{"mode":"auto"}}`, "mode must be none, random, or fixed"},
		{"fixed requires id", `{"maps":{"mode":"fixed"}}`, "asset_id is required"},
		{"random rejects id", `{"maps":{"mode":"random","asset_id":"asset"}}`, "asset_id is only valid"},
		{"family allowlist", `{"maps":{"mode":"random","family":"ambience"}}`, "family must be"},
		{"invalid duration", `{"maps":{"mode":"fixed","asset_id":"asset","duration_ms":0}}`, "duration_ms must be"},
		{"none is strict", `{"maps":{"mode":"none","gain_db":-2}}`, "mode none does not accept"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var policies map[string]GroupSFXPolicy
			if err := decodeStrictJSON([]byte(tc.json), &policies); err != nil {
				t.Fatal(err)
			}
			details := validateOverlayGroupSFX(policies, "item")
			joined := strings.Join(details, "\n")
			if tc.want == "" && len(details) != 0 {
				t.Fatalf("unexpected validation errors: %s", joined)
			}
			if tc.want != "" && !strings.Contains(joined, tc.want) {
				t.Fatalf("errors=%s, want substring %q", joined, tc.want)
			}
		})
	}
}
