package scriptgeneration

import "testing"

func TestDeterministicRunIDIsStablePerIdempotencyKey(t *testing.T) {
	a := deterministicRunID("idem-key-1")
	b := deterministicRunID("idem-key-1")
	c := deterministicRunID("idem-key-2")
	if a != b {
		t.Fatalf("same key produced different run IDs: %q vs %q", a, b)
	}
	if a == c {
		t.Fatalf("different keys collided on run ID %q", a)
	}
	if deterministicRunID("") == deterministicRunID("") {
		t.Fatal("empty key should fall back to a random run ID")
	}
}
