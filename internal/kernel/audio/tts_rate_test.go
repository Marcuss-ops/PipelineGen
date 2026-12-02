package audio

import "testing"

func TestNormalizeTTSRateCanonicalAndProvenance(t *testing.T) {
	tests := []struct {
		raw        string
		wantRate   string
		wantSource string
	}{
		{raw: "", wantRate: "+0%", wantSource: TTSRateSourceDefault},
		{raw: "   ", wantRate: "+0%", wantSource: TTSRateSourceDefault},
		{raw: "1.1x", wantRate: "+10%", wantSource: TTSRateSourceExplicit},
		{raw: "+10%", wantRate: "+10%", wantSource: TTSRateSourceExplicit},
		{raw: "0.8x", wantRate: "-20%", wantSource: TTSRateSourceExplicit},
		{raw: "0%", wantRate: "+0%", wantSource: TTSRateSourceExplicit},
	}
	for _, tt := range tests {
		t.Run(tt.raw, func(t *testing.T) {
			rate, source, err := NormalizeTTSRate(tt.raw)
			if err != nil {
				t.Fatalf("NormalizeTTSRate(%q): %v", tt.raw, err)
			}
			if rate != tt.wantRate || source != tt.wantSource {
				t.Fatalf("NormalizeTTSRate(%q) = (%q, %q), want (%q, %q)",
					tt.raw, rate, source, tt.wantRate, tt.wantSource)
			}
		})
	}
}

func TestNormalizeTTSRateRejectsOutOfRange(t *testing.T) {
	for _, raw := range []string{"abc", "3.0x", "0.4x", "-80%", "+150%", "1.1xx"} {
		t.Run(raw, func(t *testing.T) {
			if rate, source, err := NormalizeTTSRate(raw); err == nil {
				t.Fatalf("NormalizeTTSRate(%q) = (%q, %q), want error", raw, rate, source)
			}
		})
	}
}
