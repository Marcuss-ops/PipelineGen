package imagegate

import (
	"testing"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func TestOverlayPinCandidateEligibleUsesTheSameWatermarkGate(t *testing.T) {
	cases := []struct {
		name   string
		pin    scriptpkg.OverlayImageAsset
		want   bool
		reason string
	}{
		{
			name: "curated local pin",
			pin:  scriptpkg.OverlayImageAsset{AssetID: "curated", LocalPath: "/media/curated.png", SHA256: "abc"},
			want: true,
		},
		{
			name:   "stock preview pin",
			pin:    scriptpkg.OverlayImageAsset{AssetID: "alamy-123", LocalPath: "/media/alamy-123.png", SHA256: "abc"},
			want:   false,
			reason: "WATERMARK",
		},
		{
			name:   "document thumbnail pin",
			pin:    scriptpkg.OverlayImageAsset{AssetID: "scan", LocalPath: "/media/page1.pdf.jpg", SHA256: "abc"},
			want:   false,
			reason: "DOCUMENT_THUMBNAIL",
		},
		{
			name:   "missing bytes pin",
			pin:    scriptpkg.OverlayImageAsset{AssetID: "curated"},
			want:   false,
			reason: "UNKNOWN_VERDICT",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ok, reason := OverlayPinCandidateEligible(tc.pin)
			if ok != tc.want || reason != tc.reason {
				t.Fatalf("got (%v,%q), want (%v,%q)", ok, reason, tc.want, tc.reason)
			}
		})
	}
}
