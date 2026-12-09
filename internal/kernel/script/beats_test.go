package script

import "testing"

// TestPlanBeats pins the documented split: minimal call count, remainder in the
// last beat. The 900/220 case is the acceptance criterion of ticket 07.
func TestPlanBeats(t *testing.T) {
	cases := []struct {
		name       string
		total, max int
		want       []int
	}{
		{"ticket example", 900, 220, []int{220, 220, 220, 240}},
		{"already fits", 180, 220, []int{180}},
		{"exact multiple", 440, 220, []int{220, 220}},
		{"one word over stays one call", 221, 220, []int{221}},
		{"just under a double", 439, 220, []int{220, 219}},
		{"no budget", 0, 220, nil},
		{"default ceiling", 500, 0, []int{220, 220, 60}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := PlanBeats(tc.total, tc.max)
			if len(got) != len(tc.want) {
				t.Fatalf("PlanBeats(%d, %d) = %v, want %v", tc.total, tc.max, got, tc.want)
			}
			sum := 0
			for i := range got {
				if got[i] != tc.want[i] {
					t.Fatalf("PlanBeats(%d, %d) = %v, want %v", tc.total, tc.max, got, tc.want)
				}
				sum += got[i]
			}
			// The partition must conserve the requested budget: a plan that
			// loses words would deliver a shorter video than the payload asked.
			if sum != tc.total {
				t.Fatalf("PlanBeats(%d, %d) sums to %d, want %d", tc.total, tc.max, sum, tc.total)
			}
		})
	}
}
