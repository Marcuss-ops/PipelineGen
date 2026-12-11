package cliprender

import "github.com/Marcuss-ops/PipelineGen/internal/kernel/renderinfo"

// The renderer identity is owned by kernel/renderinfo so the health transport
// can publish it without importing this capability (which would be an import
// cycle). These aliases keep the cliprender vocabulary in one place and let the
// fingerprint read ONE value.
const (
	// RendererLoweringVersion is part of the render identity on purpose: a
	// change in the lowering (grid geometry, effect mapping, paint order) must
	// produce a new fingerprint. See fingerprint.go.
	RendererLoweringVersion = renderinfo.LoweringVersion

	// RendererABIVersion pins the surface-op contract the renderer implements.
	RendererABIVersion = renderinfo.ABIVersion
)

// SetRendererBuildSHA256 records the installed Chronon build digest that the
// fingerprint folds into the renderer epoch. Empty clears it. A malformed
// digest is refused rather than silently ignored: an identity that cannot be
// trusted would re-open ticket 11 exactly when it matters (after an upgrade).
func SetRendererBuildSHA256(sha string) (previous string, err error) {
	return renderinfo.SetBuildSHA256(sha)
}

// RendererBuildSHA256 returns the configured build digest ("" when unset).
func RendererBuildSHA256() string { return renderinfo.BuildSHA256() }

// RendererEpoch is the renderer identity used by the fingerprint. Unset build
// digest → the lowering version (historical digest, no cache churn); set build
// digest → lowering + ABI + binary digest (an upgrade is a new identity).
func RendererEpoch() string { return renderinfo.Epoch() }

// CurrentRendererIdentity is the health projection of the same facts.
func CurrentRendererIdentity() renderinfo.Identity { return renderinfo.Current() }
