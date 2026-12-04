package drive

import "testing"

// TestRootDestinationForFolder pins the production-layout aliases that let
// drive-reconcile catalog the real media root instead of discovering every
// folder and writing zero rows (exact canonical names never occur on Drive).
func TestRootDestinationForFolder(t *testing.T) {
	namespaceSet := map[string]string{
		"clips":         "youtube_clip",
		"stock":         "stock",
		"voiceovers":    "voiceover",
		"sound_effects": "sound_effect",
		"scripts":       "script",
		"music":         "music",
	}

	cases := []struct {
		name     string
		wantDest string
		wantNS   string
	}{
		// Canonical names keep exact-match precedence.
		{"clips", "youtube_clip", "clips"},
		{"stock", "stock", "stock"},
		// Production aliases.
		{"Clips", "youtube_clip", "clips"},
		{"Stock", "stock", "stock"},
		{"Voiceover", "voiceover", "voiceovers"},
		{"Sfx", "sound_effect", "sound_effects"},
		// Root folders with no canonical destination stay discovery-only.
		{"Tmp", "", ""},
		{"Tokens", "", ""},
		{"Backgrounds", "", ""},
		{"VideoYoutube", "", ""},
		{"Asset Thumbnail", "", ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dest, ns := rootDestinationForFolder(tc.name, namespaceSet)
			if dest != tc.wantDest || ns != tc.wantNS {
				t.Fatalf("rootDestinationForFolder(%q) = (%q, %q), want (%q, %q)",
					tc.name, dest, ns, tc.wantDest, tc.wantNS)
			}
		})
	}
}
