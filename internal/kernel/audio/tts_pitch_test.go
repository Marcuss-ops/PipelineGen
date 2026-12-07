package audio

import "testing"

func TestNormalizeTTSPitch_EmptyKeepsNaturalPitch(t *testing.T) {
	got, err := NormalizeTTSPitch("")
	if err != nil {
		t.Fatalf("NormalizeTTSPitch empty: %v", err)
	}
	if got != "" {
		t.Fatalf("NormalizeTTSPitch empty = %q, want empty (natural pitch)", got)
	}
}

func TestNormalizeTTSPitch_CanonicalisesSignedHz(t *testing.T) {
	cases := map[string]string{
		"-12Hz":  "-12Hz",
		"-12hz":  "-12Hz",
		"+0Hz":   "+0Hz",
		"-0Hz":   "+0Hz",
		"+100Hz": "+100Hz",
		"-100Hz": "-100Hz",
	}
	for raw, want := range cases {
		got, err := NormalizeTTSPitch(raw)
		if err != nil {
			t.Fatalf("NormalizeTTSPitch(%q): %v", raw, err)
		}
		if got != want {
			t.Errorf("NormalizeTTSPitch(%q) = %q, want %q", raw, got, want)
		}
	}
}

func TestNormalizeTTSPitch_RejectsMalformedOrOutOfRange(t *testing.T) {
	for _, raw := range []string{"12Hz", "-12", "-12.5Hz", "-101Hz", "+101Hz", "abc", "12%"} {
		if _, err := NormalizeTTSPitch(raw); err == nil {
			t.Errorf("NormalizeTTSPitch(%q) accepted an invalid offset", raw)
		}
	}
}
