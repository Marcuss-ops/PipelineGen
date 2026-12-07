package mediaops

import (
	"context"
	"testing"
)

// TestAddProtectedContentAddressNormalizesCASKeys pins the key space the CAS
// sweep compares against: lower-case hex without the `sha256:` prefix is the
// object name on disk. A digest in any accepted spelling must protect the
// object; anything that is not a SHA-256 must not.
func TestAddProtectedContentAddressNormalizesCASKeys(t *testing.T) {
	hash := "2c5be396a34aa6559d2a9a3c9d1e6fe7f0f8b7e6d5c4b3a29180716253443526"
	set := make(map[string]bool)
	for _, raw := range []string{
		hash,
		"sha256:" + hash,
		"SHA256:" + hash,
		"  " + hash + "  ",
	} {
		addProtectedContentAddress(set, raw)
	}
	if len(set) != 1 || !set[hash] {
		t.Fatalf("protected set = %#v, want exactly the canonical hash", set)
	}

	other := make(map[string]bool)
	for _, raw := range []string{
		"", "   ", "d41d8cd98f00b204e9800998ecf8427e",
		"sha256:not-a-digest", "zz5be396a34aa6559d2a9a3c9d1e6fe7f0f8b7e6d5c4b3a29180716253443526",
	} {
		addProtectedContentAddress(other, raw)
	}
	if len(other) != 0 {
		t.Fatalf("non-SHA-256 values must not protect anything: %#v", other)
	}
}

// TestProtectedImageContentAddressesRequiresADatabase keeps the caller's
// fail-closed contract explicit: no media database is an ERROR, never an empty
// "nothing to protect" set.
func TestProtectedImageContentAddressesRequiresADatabase(t *testing.T) {
	if _, err := ProtectedImageContentAddresses(context.Background(), nil); err == nil {
		t.Fatal("a missing media database must be reported as an error")
	}
}
