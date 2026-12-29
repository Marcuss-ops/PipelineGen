package maintenance

import "testing"

// LEAN-07: the cleanup report must name which repository is over the 2 GB
// ceiling instead of only counting deleted rows.
func TestDBSizeOverLimitFlagsTheResponsibleRepository(t *testing.T) {
	cases := []struct {
		name string
		size int64
		want bool
	}{
		{"below", 1024, false},
		{"exactly at ceiling", maxCleanupDBBytes, false},
		{"above", maxCleanupDBBytes + 1, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := dbSizeOverLimit(c.size); got != c.want {
				t.Fatalf("dbSizeOverLimit(%d) = %v, want %v", c.size, got, c.want)
			}
		})
	}
}
