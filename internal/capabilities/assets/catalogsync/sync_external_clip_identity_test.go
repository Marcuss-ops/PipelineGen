package catalogsync

import "testing"

func TestCanonicalYouTubeClipAssetIDRecognizesExternalManifestNames(t *testing.T) {
	got := canonicalYouTubeClipAssetID("7BVZlFKYz3k_main_03_part02_03m06-03m39.mp4")
	if got != "7BVZlFKYz3k_main_03_part02" {
		t.Fatalf("canonicalYouTubeClipAssetID = %q", got)
	}
}

func TestCanonicalYouTubeClipAssetIDRetainsExistingYouTubePattern(t *testing.T) {
	got := canonicalYouTubeClipAssetID("yt_JP6BrYSa_yw_58_110_v1_il-successo.mp4")
	if got != "yt_JP6BrYSa_yw_58_110_v1" {
		t.Fatalf("canonicalYouTubeClipAssetID = %q", got)
	}
}
