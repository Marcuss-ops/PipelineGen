package media

import (
	"strings"
	"testing"
)

func validReceipt() TransformReceipt {
	return TransformReceipt{
		ProfileRevision:    CopyrightProfileRevision,
		ZoomPercent:        5,
		Mirror:             true,
		OldTVAudio:         true,
		VideoFilterApplied: true,
		AudioFilterApplied: true,
		AudioStatus:        "applied",
		OutputSHA256:       strings.Repeat("a", 64),
	}
}

func TestTransformReceiptValidateFor(t *testing.T) {
	policy := &CopyrightTransform{ZoomPercent: 5, Mirror: true, OldTVAudio: true}
	r := validReceipt()
	if err := r.ValidateFor(policy, strings.Repeat("a", 64), false); err != nil {
		t.Fatalf("valid receipt rejected: %v", err)
	}
	cases := []struct {
		name    string
		mutate  func(*TransformReceipt)
		policy  *CopyrightTransform
		sha     string
		noAudio bool
		want    string
	}{
		{"missing", func(r *TransformReceipt) {}, nil, strings.Repeat("a", 64), false, ""},
		{"nil", nil, policy, strings.Repeat("a", 64), false, "RECEIPT_MISSING"},
		{"profile", func(r *TransformReceipt) { r.ProfileRevision = "old" }, policy, strings.Repeat("a", 64), false, "PROFILE"},
		{"zoom", func(r *TransformReceipt) { r.ZoomPercent = 0 }, policy, strings.Repeat("a", 64), false, "MISMATCH"},
		{"mirror", func(r *TransformReceipt) { r.Mirror = false }, policy, strings.Repeat("a", 64), false, "MISMATCH"},
		{"video", func(r *TransformReceipt) { r.VideoFilterApplied = false }, policy, strings.Repeat("a", 64), false, "UNAPPLIED"},
		{"audio status", func(r *TransformReceipt) { r.AudioStatus = "unavailable_no_audio"; r.AudioFilterApplied = false }, policy, strings.Repeat("a", 64), false, "AUDIO"},
		{"audio discarded", func(r *TransformReceipt) {}, policy, strings.Repeat("a", 64), true, "AUDIO"},
		{"audio unexpected", func(r *TransformReceipt) { r.Mirror = false; r.OldTVAudio = false }, &CopyrightTransform{ZoomPercent: 5}, strings.Repeat("a", 64), false, "AUDIO"},
		{"sha mismatch", func(r *TransformReceipt) {}, policy, strings.Repeat("b", 64), false, "SHA"},
		{"sha invalid", func(r *TransformReceipt) { r.OutputSHA256 = "zz" }, policy, "zz", false, "SHA"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var r *TransformReceipt
			if tc.mutate != nil {
				rr := validReceipt()
				tc.mutate(&rr)
				r = &rr
			}
			err := r.ValidateFor(tc.policy, tc.sha, tc.noAudio)
			if tc.want == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err=%v, want contains %q", err, tc.want)
			}
		})
	}
}
