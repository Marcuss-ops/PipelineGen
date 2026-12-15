// Package scriptgeneration — channel_profile_apply.go applies a channel
// profile to a request the SAME way ApplyEditingAssetPolicy applies the
// editorial asset policy: a pure default-fill of the choices the caller left
// BLANK, at the single ingress point both job handlers share.
//
// The rules, in order of importance:
//
//  1. Caller intent always wins. An existing subtitles block, watermark,
//     overlay style, SFX list, mix policy or motion pool is never touched.
//  2. A profile completes a feature the caller already opted into: the
//     visual blocks are gated on render.enabled and the audio blocks on
//     COMBINED_TIMELINE, the same gates ApplyEditingAssetPolicy uses — a
//     profile never turns an audio-only run into a render, and never plants
//     inert payload on a mode that would drop it.
//  3. Defaults still come from VideoRenderSpec.Normalize: this file decides
//     WHAT a channel asks for, Normalize decides what an incomplete request
//     looks like. Re-running it after the fill is idempotent — it only fills
//     fields that are still empty.
package channelapply

import (
	"fmt"
	"strings"

	capabilityaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/channelprofile"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/mediaregistry"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/clips"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// ApplyChannelProfile fills the blanks of req from p. An empty profile is a
// no-op; a nil request fails closed.
func ApplyChannelProfile(req *contract.GenerateRequest, p channelprofile.Profile) error {
	if req == nil {
		return fmt.Errorf("apply channel profile: request is required")
	}
	if err := p.Validate(); err != nil {
		// The registry validates at load, so reaching this means the profile
		// was built in code or the registry was bypassed: fail closed rather
		// than apply a half-checked default set.
		return fmt.Errorf("apply channel profile: %w", err)
	}

	visualFilled := false
	if req.Render.Enabled && req.Render.Subtitles == nil && p.Subtitles != nil && ChannelWantsSubtitles(p.Subtitles) {
		style, err := scriptpkg.ResolveSubtitleStyle(p.Subtitles.Preset, p.Subtitles.Style.VisualStyle())
		if err != nil {
			return fmt.Errorf("apply channel profile %q: %w", p.ChannelID, err)
		}
		req.Render.Subtitles = &scriptpkg.VideoSubtitlesSpec{
			Enabled: true,
			Mode:    p.Subtitles.Mode,
			// Preset feeds the clip-render projection; StyleID is the same
			// choice spelled for the ASS burn path, which resolves its
			// typography by style-id substring (ResolveFontPreset). One
			// channel decision, both render paths, no second vocabulary.
			Preset:  p.Subtitles.Preset,
			StyleID: p.Subtitles.Preset,
			Style:   style,
		}
		visualFilled = true
	}
	if req.Render.Enabled && req.Render.Watermark == nil && p.Watermark != nil {
		req.Render.Watermark = p.Watermark.Watermark()
		visualFilled = true
	}
	if visualFilled {
		// Normalize owns the canonical default fill (subtitle mode/color/
		// font/position, watermark opacity/margin/position/color/size). It
		// preserves every explicit value above, so this stays idempotent for
		// the caller-owned parts of the spec.
		req.Render.Normalize()
	}

	if req.OverlayStyle == nil && p.OverlayStyle != nil {
		// The profile decodes the canonical kernel spec, so the fill is a
		// direct reference: no projection step and therefore no field a
		// newly added kernel block could silently miss. Profiles are
		// immutable once installed and nothing downstream mutates the block.
		req.OverlayStyle = p.OverlayStyle
	}
	if len(req.ImageMotions) == 0 && len(p.ImageMotions) > 0 {
		req.ImageMotions = append([]string(nil), p.ImageMotions...)
	}
	// Entity-card composition family: caller intent wins (the request's own
	// pin is authoritative even when it names a different tag), a profile
	// completes only a blank. An empty value means "keep the certified
	// random selector" — the planner never sees a channel-forced "random".
	if strings.TrimSpace(req.EntityStyleID) == "" && strings.TrimSpace(p.EntityStyleID) != "" {
		req.EntityStyleID = strings.TrimSpace(p.EntityStyleID)
	}

	// Audio blocks share the ApplyEditingAssetPolicy gate: layer intents and
	// the mix policy only reach the canonical pipeline on COMBINED_TIMELINE.
	if AudioRunsLayers(req) {
		if req.MixPolicy == "" && strings.TrimSpace(p.MixPolicy) != "" {
			req.MixPolicy = capabilityaudio.AudioMixPolicy(p.MixPolicy).Normalize()
		}
		if len(req.SoundEffects) == 0 && len(p.SoundEffects) > 0 {
			effects, err := p.SoundEffectsIntents()
			if err != nil {
				return fmt.Errorf("apply channel profile %q: %w", p.ChannelID, err)
			}
			req.SoundEffects = effects
		}
	}
	return nil
}

// ChannelWantsSubtitles interprets the profile's tri-state: a present block
// wants subtitles unless it says enabled:false explicitly.
func ChannelWantsSubtitles(s *channelprofile.SubtitlesProfile) bool {
	if s == nil {
		return false
	}
	if s.Enabled != nil {
		return *s.Enabled
	}
	return true
}

// AudioRunsLayers mirrors the ApplyEditingAssetPolicy gate: BGM/SFX layer
// intents only reach the canonical pipeline on the combined-timeline mode,
// so injecting them anywhere else would be inert payload.
func AudioRunsLayers(req *contract.GenerateRequest) bool {
	return req.Audio == capabilityaudio.AudioModeCombinedTimeline
}

// ApplyOverlayBackgroundSelection fills the OVERLAY render's background plate
// when the caller left it blank. It inherits a caller's registered video plate
// first; otherwise it uses the same curated pool and seed as
// applyBackgroundSelection, so both render surfaces stay on one plate.
//
// It is deliberately gated on req.Render.Enabled: the overlay pipeline treats a
// non-nil OverlayBackground as a request to compile an overlay plan, so filling
// it for a job that never asked for a render would silently ENABLE overlay
// rendering. Filling only ever completes a render the caller already requested.
// An explicit caller selection is preserved untouched — including kind "color",
// which is how a caller deliberately asks for the black canvas this default
// would otherwise replace.
func ApplyOverlayBackgroundSelection(req *contract.GenerateRequest, policy mediaregistry.EditingAssetsPolicy, seed string) error {
	if req == nil {
		return nil
	}
	// Overlay-only jobs use the per-item renderer, so an explicitly requested
	// plate belongs inside each short overlay clip. Do not auto-select a plate
	// when none was requested: that keeps the export limited to actual overlay
	// windows and avoids a scene-wide background timeline.
	if req.Render.OverlaysOnly {
		return nil
	}
	if !req.Render.Enabled {
		return nil
	}
	// A clip_only final job's picture IS the source clip, and final-job
	// overlays are opaque replacement windows: a stock plate would hide the
	// clip for the whole overlay window (r114 showed boxing stock behind the
	// 1991 date card). Leave the background empty when the run has exactly
	// one clip; computeOverlayPlanProjection derives the canvas from that
	// resolved clip. Multi-clip runs have no single truthful global plate and
	// keep the historical channel plate.
	if req.FinalJob && ClipOnlySingleClipID(req) != "" && OverlayBackgroundSelectionIsBlank(req.OverlayBackground) {
		return nil
	}
	// A caller-specified color is an intentional overlay canvas. In final jobs
	// it occupies the overlay's replace-mode window; preserve that choice rather
	// than silently substituting a channel video plate. This lets callers use
	// deliberate white title/phrase cards while leaving the underlying video
	// background and stock selection independent.
	if req.OverlayBackground != nil && strings.EqualFold(strings.TrimSpace(req.OverlayBackground.Kind), "color") {
		return nil
	}
	// When the final render uses a named asset background, make that shared
	// source the overlay canvas too. This prevents image and phrase renders
	// from publishing over an unrelated plate.
	if background := req.Render.Background; background != nil &&
		strings.EqualFold(strings.TrimSpace(background.Mode), VideoBackgroundModeAsset) {
		assetID := strings.TrimSpace(background.AssetID)
		kind := ""
		if plate, ok := mediaregistry.ResolveEditorialBackgroundReference(assetID); ok {
			assetID = plate.ID
			if strings.HasPrefix(strings.ToLower(strings.TrimSpace(plate.MediaType)), "video/") {
				kind = OverlayBackgroundPlateKind
			}
		}
		if assetID == "" {
			return fmt.Errorf("apply editing asset policy: overlay background: render background mode=asset requires asset_id")
		}
		if kind == "" {
			// output.render.background is a video treatment. A caller can point
			// it at any indexed media asset, not only a curated editorial
			// alias; the overlay background resolver is the authority that
			// materializes the asset and rejects a non-video/image media type.
			// Defaulting the kind here keeps the shared-background contract
			// working for user-supplied Drive plates (r12).
			kind = OverlayBackgroundPlateKind
		}
		if kind != "image" && kind != "video" {
			return fmt.Errorf("apply editing asset policy: overlay background: render background asset %q requires kind=image or kind=video", assetID)
		}
		req.OverlayBackground = &scriptpkg.OverlayBackgroundSpec{
			Kind: kind, AssetID: assetID, Fit: clips.OverlayBackgroundPlateFit, Loop: kind == "video",
		}
		return nil
	}
	// Explicit mode=none is caller intent. A blank overlay background would
	// make the legacy channel policy add a looping plate silently.
	if background := req.Render.Background; background != nil && OverlayBackgroundSelectionIsBlank(req.OverlayBackground) &&
		strings.EqualFold(strings.TrimSpace(background.Mode), "none") {
		req.OverlayBackground = &scriptpkg.OverlayBackgroundSpec{Kind: "color", Color: []float64{0, 0, 0, 1}}
		return nil
	}
	if !OverlayBackgroundSelectionIsBlank(req.OverlayBackground) {
		return nil
	}
	plate, err := policy.SelectBackgroundForChannel(seed, req.ChannelID)
	if err != nil {
		return fmt.Errorf("apply editing asset policy: overlay background: %w", err)
	}
	req.OverlayBackground = &scriptpkg.OverlayBackgroundSpec{
		Kind:    OverlayBackgroundPlateKind,
		AssetID: plate.ID,
		Fit:     clips.OverlayBackgroundPlateFit,
		Loop:    true,
	}
	return nil
}

// OverlayBackgroundSelectionIsBlank reports whether the caller left the overlay
// background unspecified. Any declared kind is caller intent and is preserved:
// notably kind "color" is the deliberate black canvas, and a kind that carries
// no identity yet (kind "video" with the asset resolved later) is still the
// caller's choice.
func OverlayBackgroundSelectionIsBlank(spec *scriptpkg.OverlayBackgroundSpec) bool {
	if spec == nil {
		return true
	}
	return strings.TrimSpace(spec.Kind) == "" &&
		strings.TrimSpace(spec.AssetID) == "" &&
		strings.TrimSpace(spec.URL) == "" &&
		strings.TrimSpace(spec.SHA256) == ""
}

// ClipOnlySingleClipID returns the only source clip referenced by a clip_only
// request, or "" when the request references several clips. It is the request
// side of the clip_only overlay-canvas decision: only a run whose whole
// picture is one clip can use that clip as the single global overlay
// background.
func ClipOnlySingleClipID(req *contract.GenerateRequest) string {
	if req == nil || req.MediaMode != scriptpkg.MediaModeClipOnly {
		return ""
	}
	ids := make(map[string]struct{})
	collect := func(values []string) {
		for _, value := range values {
			if id := strings.TrimSpace(value); id != "" {
				ids[id] = struct{}{}
			}
		}
	}
	collect(req.Source.ClipIDs)
	for _, segment := range req.ScriptParams.Segments {
		collect(segment.ClipIDs)
	}
	if len(ids) != 1 {
		return ""
	}
	for id := range ids {
		return id
	}
	return ""
}

// Background mode literals owned by the channel-profile applier: the
// canonical clip-background mode ("asset") and the media family of curated
// editorial overlay plates ("video"). They live here because the applier is
// the only decision site that reads them.
const (
	VideoBackgroundModeAsset   = "asset"
	OverlayBackgroundPlateKind = "video"
)
