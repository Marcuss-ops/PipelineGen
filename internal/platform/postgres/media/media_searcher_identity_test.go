package media

import "testing"

// Ticket asset-semantic-hardening/03: the location size is usable only when the
// joined asset still records the caller's content address. The schema has no
// revision column on asset_locations, so this SHA agreement is the proof the
// live query can actually make.
func TestDriveLocationIdentitiesMatch(t *testing.T) {
	const sha = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	tests := []struct {
		name            string
		recordedBinary  string
		recordedContent string
		expected        string
		want            bool
	}{
		{"no expectation keeps legacy behaviour", "anything", "", "", true},
		{"binary sha agrees", sha, "", sha, true},
		{"content sha agrees", "", sha, sha, true},
		{"case-insensitive agreement", "ABC", "", "abc", true},
		{"different content is refused", "old", "", sha, false},
		{"empty recorded identity is refused", "", "", sha, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := driveLocationIdentitiesMatch(tt.recordedBinary, tt.recordedContent, tt.expected); got != tt.want {
				t.Fatalf("driveLocationIdentitiesMatch = %v, want %v", got, tt.want)
			}
		})
	}
}
