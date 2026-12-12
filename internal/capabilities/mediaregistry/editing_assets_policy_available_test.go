package mediaregistry

import (
	"errors"
	"strings"
	"testing"
)

// TestSelectAvailableBackgroundSkipsUnavailableDeterministically pins the
// contract that made the 2026-12-12 benchmark unstartable: the pool rotation
// is deterministic, but a plate that is not materializable must be skipped, not
// fatal. The skipped list is ordered and the first available plate wins.
func TestSelectAvailableBackgroundSkipsUnavailableDeterministically(t *testing.T) {
	policy := DefaultEditingAssetsPolicy()
	pool := policy.Backgrounds.Pool
	if len(pool) < 3 {
		t.Fatalf("pool too small: %d", len(pool))
	}
	seed := "bench-seed"
	preferred, err := policy.SelectBackground(seed)
	if err != nil {
		t.Fatal(err)
	}
	fallback, ok := LookupEditorialBackground(pool[(indexOfBackground(pool, preferred.ID)+1)%len(pool)])
	if !ok {
		t.Fatal("fallback plate is not registered")
	}
	available := func(id string) bool { return id != preferred.ID }

	first, skipped, err := policy.SelectAvailableBackground(seed, "", available)
	if err != nil {
		t.Fatalf("SelectAvailableBackground: %v", err)
	}
	if first.ID != fallback.ID {
		t.Fatalf("selected %q, want the next pool plate %q", first.ID, fallback.ID)
	}
	if len(skipped) != 1 || skipped[0] != preferred.ID {
		t.Fatalf("skipped = %v, want [%s]", skipped, preferred.ID)
	}

	second, _, err := policy.SelectAvailableBackground(seed, "", available)
	if err != nil {
		t.Fatalf("second call: %v", err)
	}
	if second.ID != first.ID {
		t.Fatalf("selection not deterministic: %q then %q", first.ID, second.ID)
	}
}

func TestSelectAvailableBackgroundReturnsErrWhenNothingAvailable(t *testing.T) {
	policy := DefaultEditingAssetsPolicy()
	_, skipped, err := policy.SelectAvailableBackground("seed", "", func(string) bool { return false })
	if !errors.Is(err, ErrNoAvailableBackground) {
		t.Fatalf("err = %v, want ErrNoAvailableBackground", err)
	}
	if len(skipped) != len(policy.Backgrounds.Pool) {
		t.Fatalf("skipped %d plates, want the whole pool (%d)", len(skipped), len(policy.Backgrounds.Pool))
	}
	if !strings.Contains(err.Error(), policy.Backgrounds.Pool[0]) {
		t.Fatalf("error does not name a skipped plate: %v", err)
	}
}

// TestSelectAvailableBackgroundKeepsChannelPreference: the channel plate is
// stronger editorial evidence than the rotation, so it must stay first when it
// is available.
func TestSelectAvailableBackgroundKeepsChannelPreference(t *testing.T) {
	policy := DefaultEditingAssetsPolicy()
	plate, ok := ResolveEditorialBackgroundReference("boxe")
	if !ok {
		t.Fatal("boxe alias did not resolve")
	}
	got, skipped, err := policy.SelectAvailableBackground("any-seed", "boxe", func(id string) bool { return id == plate.ID })
	if err != nil {
		t.Fatalf("SelectAvailableBackground: %v", err)
	}
	if got.ID != plate.ID {
		t.Fatalf("selected %q, want the channel plate %q", got.ID, plate.ID)
	}
	if len(skipped) != 0 {
		t.Fatalf("skipped = %v, want none", skipped)
	}
}

// TestSelectAvailableBackgroundWithoutPredicateMatchesPolicy keeps the
// contract-only route identical to SelectBackgroundForChannel.
func TestSelectAvailableBackgroundWithoutPredicateMatchesPolicy(t *testing.T) {
	policy := DefaultEditingAssetsPolicy()
	want, err := policy.SelectBackgroundForChannel("seed", "music")
	if err != nil {
		t.Fatal(err)
	}
	got, skipped, err := policy.SelectAvailableBackground("seed", "music", nil)
	if err != nil {
		t.Fatalf("SelectAvailableBackground: %v", err)
	}
	if got.ID != want.ID || len(skipped) != 0 {
		t.Fatalf("got %q (skipped %v), want %q", got.ID, skipped, want.ID)
	}
}

func indexOfBackground(pool []string, id string) int {
	for i, candidate := range pool {
		if candidate == id {
			return i
		}
	}
	return 0
}
