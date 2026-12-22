package digest

import "encoding/json"

// CanonicalJSONSHA256 is the ONE primitive for hashing a typed identity value.
// It replaces the repeated "json.Marshal(v) → SHA256String(string(body))"
// pattern in render deduplication and coalescing: callers own the FIELDS of the
// identity, this function owns how they are serialized and hashed.
//
// The digest is computed over the marshalled bytes directly; converting to a
// string first cannot change the bytes, but doing it in one place prevents two
// callers from drifting (for example one adding whitespace or a prefix).
// A marshalling error is surfaced to the caller: an identity that cannot be
// serialized must never be used as a cache or coalescing key.
func CanonicalJSONSHA256(value any) (string, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	return SHA256Bytes(raw), nil
}
