// Package renderinfo owns the RENDERER identity that decides whether a sealed
// clip.render plan is still rendered by the code that produced the certified
// artifact.
//
// It lives in the kernel because two owners need the same fact without
// importing each other: the cliprender capability folds it into the render
// fingerprint, and the HTTP transport publishes it on /api/health. The
// capability cannot be imported by the server package (it imports the server
// for api.Descriptor), so the state lives here and both read it.
//
// WHY THIS EXISTS (ticket 11): the fingerprint used to carry only a manually
// bumped lowering constant. Installing a fixed renderer therefore kept
// addressing the artifact produced by the defective one — same payload, new
// pixels, stale bytes. The build digest below is what makes an upgrade a new
// identity. It is deliberately EMPTY by default: an unwired process keeps the
// historical digest (no gratuitous cache invalidation), while a deployment that
// exports CHRONON3D_BUILD_SHA256 gets automatic invalidation on every binary
// change.
package renderinfo

import (
	"fmt"
	"strings"
	"sync/atomic"
)

const (
	// LoweringVersion is the render identity owned by the clip.render lowering.
	// Bump it in the same change that alters what a request renders.
	LoweringVersion = "cliprender-lowering-2026-11-27"

	// ABIVersion pins the surface-op contract the renderer is expected to
	// implement. mask_rounded_rect_surface (ticket 07) is part of
	// chronon-surface-api/3: a binary that predates it cannot be addressed by
	// an identity that claims /3.
	ABIVersion = "chronon-surface-api/3"
)

// buildSHA256 is the installed renderer build digest (hex, lowercase) or "".
var buildSHA256 atomic.Value

func init() { buildSHA256.Store("") }

// SetBuildSHA256 records the installed renderer build digest. An empty value
// clears it (back to the lowering-only identity). Returns the previous value so
// the caller can log/audit the epoch transition.
func SetBuildSHA256(sha string) (previous string, err error) {
	normalized := strings.ToLower(strings.TrimSpace(sha))
	if normalized != "" {
		if len(normalized) != 64 {
			return "", fmt.Errorf("renderer build sha256 must be 64 hex characters (got %d)", len(normalized))
		}
		for _, r := range normalized {
			if (r < '0' || r > '9') && (r < 'a' || r > 'f') {
				return "", fmt.Errorf("renderer build sha256 is not hexadecimal")
			}
		}
	}
	previous = BuildSHA256()
	buildSHA256.Store(normalized)
	return previous, nil
}

// BuildSHA256 returns the configured renderer build digest, or "" when the
// deployment did not export one.
func BuildSHA256() string {
	sha, _ := buildSHA256.Load().(string)
	return sha
}

// Epoch is the identity that participates in the render fingerprint. With no
// build digest it is exactly the lowering version, which keeps every existing
// cache entry addressable; once a build digest is configured it also pins the
// backend ABI and the binary, so a renderer upgrade is a new identity.
func Epoch() string {
	sha := BuildSHA256()
	if sha == "" {
		return LoweringVersion
	}
	return LoweringVersion + "+abi:" + ABIVersion + "+sha256:" + sha
}

// Identity is the /api/health projection: the epoch plus the parts it was
// composed from, so an operator can tell WHY the epoch changed.
type Identity struct {
	Epoch           string `json:"epoch"`
	BuildSHA256     string `json:"build_sha256,omitempty"`
	ABIVersion      string `json:"abi_version"`
	LoweringVersion string `json:"lowering_version"`
}

// Current returns the identity of the running renderer binding.
func Current() Identity {
	return Identity{
		Epoch:           Epoch(),
		BuildSHA256:     BuildSHA256(),
		ABIVersion:      ABIVersion,
		LoweringVersion: LoweringVersion,
	}
}
