package detail

import (
	"errors"
	"testing"
)

// TestAllowedMetadataKeysDeterministic pins the accessor contract the
// archcheck gate depends on: a copy sorted by key, non-empty, and identical
// across calls (no init-order dependence).
func TestAllowedMetadataKeysDeterministic(t *testing.T) {
	first := AllowedMetadataKeys()
	if len(first) == 0 {
		t.Fatal("canonical registry is empty: the forward-prevention gate would be a silent pass")
	}
	second := AllowedMetadataKeys()
	if len(first) != len(second) {
		t.Fatalf("registry length changed between calls: %d != %d", len(first), len(second))
	}
	for i := range first {
		if first[i] != second[i] {
			t.Fatalf("registry order is not deterministic at %d: %+v != %+v", i, first[i], second[i])
		}
		if i > 0 && first[i-1].Key >= first[i].Key {
			t.Fatalf("registry is not sorted at %d: %q >= %q", i, first[i-1].Key, first[i].Key)
		}
	}
}

// TestAllowedMetadataKeysShape fails closed on a malformed registered key:
// the gate reports it, but the registry must never ship one.
func TestAllowedMetadataKeysShape(t *testing.T) {
	for _, entry := range AllowedMetadataKeys() {
		if err := ValidateMetadataKeyShape(entry.Key); err != nil {
			t.Errorf("registered key %q is malformed: %v", entry.Key, err)
		}
		if entry.Owner == "" || entry.Type == "" {
			t.Errorf("registered key %q must declare Owner and Type", entry.Key)
		}
	}
}

// TestHasMetadataKeyExactMatch pins exact membership: no prefix wildcard.
func TestHasMetadataKeyExactMatch(t *testing.T) {
	entries := AllowedMetadataKeys()
	if !HasMetadataKey(entries[0].Key) {
		t.Fatalf("HasMetadataKey(%q) = false for a registered key", entries[0].Key)
	}
	if HasMetadataKey("youtube") {
		t.Error("HasMetadataKey(\"youtube\") = true: prefixes must not wildcard-match")
	}
	if HasMetadataKey("provider.unregistered") {
		t.Error("HasMetadataKey accepted an unregistered key")
	}
}

// TestValidateMetadataKeyShape pins the fail-closed shape rules.
func TestValidateMetadataKeyShape(t *testing.T) {
	valid := []string{"youtube.video_id", "stock.provider.id", "a.b"}
	for _, key := range valid {
		if err := ValidateMetadataKeyShape(key); err != nil {
			t.Errorf("ValidateMetadataKeyShape(%q) = %v, want nil", key, err)
		}
	}
	invalid := []string{"", "youtube", "youtube..video_id", ".youtube.video_id", "youtube.video_id.", "YouTube.video_id", "youtube.video id"}
	for _, key := range invalid {
		err := ValidateMetadataKeyShape(key)
		if err == nil {
			t.Errorf("ValidateMetadataKeyShape(%q) = nil, want error", key)
			continue
		}
		if !errors.Is(err, ErrMalformedMetadataKey) {
			t.Errorf("ValidateMetadataKeyShape(%q) error is not errors.Is(ErrMalformedMetadataKey): %v", key, err)
		}
	}
}
