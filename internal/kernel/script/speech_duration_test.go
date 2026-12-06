package script

import "testing"

func TestEstimateSpeechDurationMS(t *testing.T) {
	cases := []struct {
		name string
		text string
		wpm  int
		want int64
	}{
		{name: "empty", text: "   ", wpm: 0, want: 0},
		{name: "default rate", text: "uno due tre quattro cinque", wpm: 0, want: 2_000},
		{name: "explicit rate", text: "uno due tre quattro cinque", wpm: 60, want: 5_000},
		{name: "fast rate stays positive", text: "ciao", wpm: 10_000, want: 6},
	}
	for _, tc := range cases {
		got := EstimateSpeechDurationMS(tc.text, tc.wpm)
		if got != tc.want {
			t.Fatalf("%s: EstimateSpeechDurationMS(%q, %d) = %d, want %d", tc.name, tc.text, tc.wpm, got, tc.want)
		}
	}
}
