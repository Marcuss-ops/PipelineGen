// Package detail — metadata_registry.go is the canonical SSOT
// (godlike/06 "one owner per fact") for the SET OF ALLOWED
// name-spaced Asset.Metadata map keys.
//
// Why a registry: Asset.Metadata is `map[string]any` — the
// fifth column of godlike/06 SSOT compliance that the typed
// surface enforcement (PR-ASSET-METADATA-TYPED-SPLIT) does
// NOT cover. The registry pins the alphabet of LEGITIMATE
// `provider.*` namespace keys so future contributors cannot
// introduce a new key without an explicit owner + type
// declaration.
//
// godlike/07 NO-FAKE-AVAILABILITY: a key enters this slice
// together with its producer, in the same change. The registry
// is not a wish-list — it documents shipped facts. The
// archcheck forward-prevention gate
// `percheck_metadata_key_registry` consumes AllowedMetadataKeys()
// directly (compiled truth, not a text parse of this file), so
// reformatting or editing a comment can never change the
// whitelist.
//
// Conventions (data, not formatting):
//
//  1. Keys are lower-snake-case dot-separated (`provider.subject`).
//     A key that fails ValidateMetadataKeyShape must never be
//     registered; the gate fails closed on a malformed entry.
//
//  2. Bare keys (no dot, e.g. `drive_file_id`) are RESIDUE — they
//     live in the existing asset_accessors.go surface until
//     typed-strip PRs migrate them to the namespaced surface.
//
//  3. The slice MUST be non-empty: an empty alphabet converts the
//     forward-prevention gate into an unconditional silent pass,
//     which is a NO-FAKE-AVAILABILITY regression. The gate emits
//     `registry_canonical_empty` and TestAllowedMetadataKeys
//     pins the invariant.
package detail

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

// ErrMalformedMetadataKey reports a key that is not a valid
// lower-snake-case dot-separated metadata key.
var ErrMalformedMetadataKey = errors.New("malformed metadata key")

// MetadataKeySpec is the canonical schema for one allowed
// Asset.Metadata key.
type MetadataKeySpec struct {
	// Key is the namespaced key — the literal string used at
	// producer/consumer sites as `Asset.Metadata[Key]` or
	// `Asset.GetMetadataString(Key)`. Lower-snake-case
	// dot-separated.
	Key string
	// Owner is the canonical producer package (godlike/06 SSOT
	// "one owner per fact"). Routes residue-accounting
	// attribution when the scanner trips on a future regression.
	Owner string
	// Type is the canonical value type. Mirrors TypeScript-like
	// notation so future generators + downstream lints can
	// interpret it: "string" | "int" | "bool" | "float64" |
	// "[]string" | "any". The explicit string form (rather than
	// a typed enum) avoids locking the registry into a Go type
	// system — a future per-language generator can map the
	// string to its native type at the consumer site.
	Type string
	// Doc is a human-readable one-liner. The archcheck scanner
	// does NOT cross-reference Doc; it lives for humans reading
	// the registry.
	Doc string
}

// allowedMetadataKeys is the canonical SOLE whitelist for
// name-spaced Asset.Metadata map keys (godlike/06 SSOT).
//
// The two entries are the YouTube provenance alphabet. Adding a
// key requires a producer in the same change; removing the last
// entry is a fail-closed configuration error, not a valid state.
var allowedMetadataKeys = []MetadataKeySpec{
	{Key: "provider.copy_eligible", Owner: "cmd/admin/internal/drive/", Type: "string", Doc: "Marks a derived normalized stock asset as eligible for assembly-ready selection (\"true\")."},
	{Key: "provider.normalization_mode", Owner: "cmd/admin/internal/drive/", Type: "string", Doc: "Records how a derived stock asset was produced (\"derived\") without modifying the original Drive file."},
	{Key: "provider.normalization_profile", Owner: "cmd/admin/internal/drive/", Type: "string", Doc: "Names the assembly-ready profile applied to a derived normalized stock copy."},
	{Key: "provider.normalized_sha256", Owner: "cmd/admin/internal/drive/", Type: "string", Doc: "SHA-256 of the derived normalized stock copy before Drive upload."},
	{Key: "provider.no_speech", Owner: "internal/capabilities/assets/texttracks/", Type: "bool", Doc: "Declares that the asset has no spoken audio (NO_SPEECH); on-demand subtitle translation is skipped and fails typed."},
	{Key: "provider.speech_present", Owner: "internal/capabilities/assets/texttracks/", Type: "bool", Doc: "Explicit speech presence declaration; false (or 0) marks the asset NO_SPEECH."},
	{Key: "provider.size_stale", Owner: "internal/app/modules/script/", Type: "string", Doc: "Marks the saved asset size as stale (\"true\" or \"1\") after an in-place Drive replacement, so the catalogue-first resolver re-reads the measured size."},
	{Key: "provider.source_asset_id", Owner: "cmd/admin/internal/drive/", Type: "string", Doc: "Catalog asset ID of the original Drive file from which a derived stock copy was normalized."},
	{Key: "provider.source_drive_file_id", Owner: "cmd/admin/internal/drive/", Type: "string", Doc: "Drive file ID of the original untouched file from which a derived stock copy was normalized."},
	{Key: "youtube.channel_id", Owner: "internal/capabilities/assets/youtube/", Type: "string", Doc: "Canonical YouTube channel ID — the {channel_id} segment of https://www.youtube.com/channel/{channel_id}."},
	{Key: "youtube.video_id", Owner: "internal/capabilities/assets/youtube/", Type: "string", Doc: "Canonical YouTube video ID — the {video_id} segment of https://youtu.be/{video_id}."},
}

// AllowedMetadataKeys returns the canonical whitelist sorted
// alphabetically by Key (deterministic). This function is the
// SINGLE public accessor for the registry: consumers (including
// the archcheck gate) MUST use it instead of reading the
// underlying slice or this file's source text.
//
// godlike/07 fail-closed: a zero-length canonical surface is a
// `registry_canonical_empty` violation at CI time rather than a
// silent pass.
func AllowedMetadataKeys() []MetadataKeySpec {
	out := make([]MetadataKeySpec, len(allowedMetadataKeys))
	copy(out, allowedMetadataKeys)
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out
}

// HasMetadataKey reports whether key is an exact member of the
// canonical whitelist. Namespaced prefixes are never
// wildcard-matched: godlike/06 requires each fact to be declared
// and owned exactly once.
func HasMetadataKey(key string) bool {
	for _, spec := range allowedMetadataKeys {
		if spec.Key == key {
			return true
		}
	}
	return false
}

// ValidateMetadataKeyShape is the godlike/07 fail-closed helper
// for the registry and for producer/consumer sites: a key that is
// empty, begins/ends with a dot, has an empty segment, or carries
// whitespace or uppercase characters is malformed. A malformed
// key can never be registered.
func ValidateMetadataKeyShape(key string) error {
	if key == "" {
		return fmt.Errorf("%w: empty", ErrMalformedMetadataKey)
	}
	if strings.ContainsAny(key, " \t\r\n") {
		return fmt.Errorf("%w: %q carries whitespace", ErrMalformedMetadataKey, key)
	}
	if strings.ToLower(key) != key {
		return fmt.Errorf("%w: %q is not lower-case", ErrMalformedMetadataKey, key)
	}
	if !strings.Contains(key, ".") {
		return fmt.Errorf("%w: %q is not namespaced (no dot)", ErrMalformedMetadataKey, key)
	}
	for _, segment := range strings.Split(key, ".") {
		if segment == "" {
			return fmt.Errorf("%w: %q has an empty segment", ErrMalformedMetadataKey, key)
		}
	}
	return nil
}
