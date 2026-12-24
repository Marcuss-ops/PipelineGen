package media

import "testing"

// TestClampOutboxLanes pins the AC-01 guard: configured lanes are floored at
// 1, capped at maxOutboxLanes, and never exceed the claimed batch size.
func TestClampOutboxLanes(t *testing.T) {
	cases := []struct{ configured, claims, want int }{
		{0, 10, 1},
		{-3, 10, 1},
		{1, 10, 1},
		{8, 10, 8},
		{8, 3, 3},
		{64, 100, maxOutboxLanes},
		{64, 4, 4},
		{8, 0, 8},
	}
	for _, c := range cases {
		if got := clampOutboxLanes(c.configured, c.claims); got != c.want {
			t.Errorf("clampOutboxLanes(%d, %d) = %d, want %d", c.configured, c.claims, got, c.want)
		}
	}
}
