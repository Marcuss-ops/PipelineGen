// Package vidrush — media_manifest_shim.go: opt-in fast path backed by a
// pinned media manifest (schema media_manifest.v1, authored offline by
// ops/tools/media_manifest.py).
//
// The document loader and the pin-to-candidate projection live in
// scripts/adapters/mediamanifest; this file keeps only the attachment surface
// that needs the VidRush stage and fanout types, so the vidrush package stays
// within its line budget without changing the opt-in contract.
package vidrush

import (
	mediamanifest "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/adapters/mediamanifest"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// MediaManifestProvider is the provenance label stamped on candidates injected
// through the pinned-manifest fast path.
const MediaManifestProvider = mediamanifest.Provider

// MediaManifestCacheState is the SegmentCacheState.InternetImages label for a
// segment served entirely from pins. Deliberately distinct from HIT_EXACT so
// run observability can tell apart "manifest pin" from "L1/L2 cache hit".
const MediaManifestCacheState = mediamanifest.CacheState

// veloxMediaManifestEnv is the opt-in env key read by the loader.
const veloxMediaManifestEnv = mediamanifest.EnvVar

// MediaManifestPins holds the loaded manifest entries, indexed by scene.
// Use LoadMediaManifestPins / LoadMediaManifestPinsFromEnv to build it.
type MediaManifestPins struct {
	*mediamanifest.Pins
}

// LoadMediaManifestPins reads a media_manifest.v1 document from disk.
func LoadMediaManifestPins(path string) (*MediaManifestPins, error) {
	pins, err := mediamanifest.Load(path)
	if err != nil || pins == nil {
		return nil, err
	}
	return &MediaManifestPins{Pins: pins}, nil
}

// LoadMediaManifestPinsFromEnv resolves the opt-in contract: empty/unset env
// produces nil pins (no behavior change). A configured path that fails to load
// surfaces the error so the composition root can warn and continue fail-open.
func LoadMediaManifestPinsFromEnv() (*MediaManifestPins, error) {
	pins, err := mediamanifest.LoadFromEnv()
	if err != nil || pins == nil {
		return nil, err
	}
	return &MediaManifestPins{Pins: pins}, nil
}

// WithMediaManifestPins attaches loaded pins. This is the opt-in switch used
// by the composition root; without it the stage is byte-for-byte unchanged.
func (proc *MediaResolverImageStage) WithMediaManifestPins(pins *MediaManifestPins) *MediaResolverImageStage {
	if proc != nil {
		proc.manifestPins = pins
	}
	return proc
}

// WithMediaManifestPins attaches loaded pins to the provider fan-out. The
// fan-out is the discovery owner on plans that do not schedule the
// internet_images postprocessor, so the fast path must exist on both surfaces.
func (f *VidRushProviderFanout) WithMediaManifestPins(pins *MediaManifestPins) *VidRushProviderFanout {
	if f != nil {
		f.manifestPins = pins
	}
	return f
}

// pinnedCandidates returns pre-verified candidates for a pinned segment.
func (f *VidRushProviderFanout) pinnedCandidates(plan *scriptpkg.ResolvedGenerationPlan, seg scriptpkg.VidRushSegmentResult) []scriptpkg.SegmentAssetCandidate {
	if f == nil || f.manifestPins == nil || !f.manifestPins.Enabled() || !f.manifestPins.AppliesTo(plan) {
		return nil
	}
	return f.manifestPins.PinCandidates(seg)
}

func (f *VidRushProviderFanout) pinnedEntityOverlayCandidates(plan *scriptpkg.ResolvedGenerationPlan, seg scriptpkg.VidRushSegmentResult) []scriptpkg.SegmentAssetCandidate {
	if f == nil || f.manifestPins == nil || !f.manifestPins.Enabled() || !f.manifestPins.AppliesTo(plan) {
		return nil
	}
	return f.manifestPins.PinEntityOverlayCandidates(seg)
}

// pinnedInternetImageState returns pre-verified candidates for a segment when
// the manifest pins it — the entire provider/VLM/search surface is skipped.
func (proc *MediaResolverImageStage) pinnedInternetImageState(plan *scriptpkg.ResolvedGenerationPlan, seg scriptpkg.VidRushSegmentResult) []scriptpkg.SegmentAssetCandidate {
	if proc == nil || proc.manifestPins == nil || !proc.manifestPins.Enabled() || !proc.manifestPins.AppliesTo(plan) {
		return nil
	}
	return proc.manifestPins.PinCandidates(seg)
}
