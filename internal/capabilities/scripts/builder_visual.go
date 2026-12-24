package scriptgeneration

import (
	"errors"
	"fmt"
	channelapply "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/channelapply"
	"strings"

	audiocap "github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/mediaregistry"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// resolveBackgroundReference converts a human channel label (or a friendly
// asset id such as "Boxe") into the canonical registry alias before the
// generic render normalizer applies its mode defaults. This keeps payloads
// readable while preserving the existing asset-id-only render contract.
func resolveBackgroundReference(render *scriptpkg.VideoRenderSpec) error {
	if render == nil || render.Background == nil {
		return nil
	}
	background := render.Background
	profile := strings.TrimSpace(background.Profile)
	assetID := strings.TrimSpace(background.AssetID)
	if profile != "" {
		asset, ok := mediaregistry.ResolveEditorialBackgroundReference(profile)
		if !ok {
			return fmt.Errorf("unknown background profile %q", profile)
		}
		if assetID != "" && !strings.EqualFold(assetID, asset.ID) {
			return fmt.Errorf("background profile %q conflicts with asset_id %q", profile, assetID)
		}
		if mode := strings.ToLower(strings.TrimSpace(background.Mode)); mode != "" && mode != channelapply.VideoBackgroundModeAsset {
			return fmt.Errorf("background profile %q cannot be used with mode %q", profile, background.Mode)
		}
		background.AssetID = asset.ID
		background.Mode = channelapply.VideoBackgroundModeAsset
		background.Profile = ""
		return nil
	}
	if assetID == "" {
		return nil
	}
	if asset, ok := mediaregistry.ResolveEditorialBackgroundReference(assetID); ok {
		background.AssetID = asset.ID
		if strings.TrimSpace(background.Mode) == "" {
			background.Mode = channelapply.VideoBackgroundModeAsset
		}
	}
	return nil
}

// ApplyEditingAssetPolicy fills the editorial assets a request left blank,
// using the canonical selection policy. It is OPT-IN: nothing calls it
// implicitly, and it NEVER overrides a caller-provided selection.
//
// Scope and rules:
//
//   - the clip background is filled only when the request left it blank (a
//     nil block, or an empty mode AND an empty asset_id). An explicit mode —
//     including "none" — is caller intent and is preserved.
//   - the overlay background is filled only when the request ALREADY enabled
//     rendering (req.Render.Enabled) and left the overlay background blank.
//     A background must never turn overlay rendering on by itself, and an
//     explicit kind (including "color", i.e. the deliberate black canvas) is
//     preserved.
//   - background music is filled only when the request declared no BGM AND the
//     request is in the COMBINED_TIMELINE audio mode. Injecting a BGM layer
//     into a job that never builds an audio plan would be a silent no-op.
//   - a transition SFX is NOT auto-placed: its position depends on the scene
//     timeline, which does not exist at request-build time. Callers that do
//     have scene context use policy.SelectTransitionSFX directly.
//
// Determinism: the seed is the video's STABLE CREATIVE IDENTITY (Project), not
// the submit. The idempotency key changes on every submission — a retry, a
// revision or a second run of the same payload is a new key — so seeding from
// it made the background plate and the BGM track change per run. Measured on
// the Garlasco payload: identical duration, three different audio plans across
// r64/r65/r67 (bgm3 vs bgm5), which re-mixed, re-encoded and could never hit
// the plan-keyed audio cache. Project is set before this call (builder
// request normalization) and is the same creative namespace the overlay style
// sampling and the render-cache digest already use; the idempotency key stays
// as the fallback for callers that declared no project.
func ApplyEditingAssetPolicy(req *contract.GenerateRequest, policy mediaregistry.EditingAssetsPolicy) error {
	if req == nil {
		return errors.New("apply editing asset policy: request is required")
	}
	if err := policy.Validate(); err != nil {
		return fmt.Errorf("apply editing asset policy: %w", err)
	}
	seed := strings.TrimSpace(req.Project)
	if seed == "" {
		seed = strings.TrimSpace(req.IdempotencyKey)
	}
	if err := applyBackgroundSelection(req, policy, seed); err != nil {
		return err
	}
	if err := applyOverlayBackgroundSelection(req, policy, seed); err != nil {
		return err
	}
	return applyBackgroundMusicSelection(req, policy, seed)
}

func applyBackgroundSelection(req *contract.GenerateRequest, policy mediaregistry.EditingAssetsPolicy, seed string) error {
	if !backgroundSelectionIsBlank(req.Render.Background) {
		return nil
	}
	plate, err := policy.SelectBackgroundForChannel(seed, req.ChannelID)
	if err != nil {
		return fmt.Errorf("apply editing asset policy: background: %w", err)
	}
	if req.Render.Background == nil {
		req.Render.Background = &scriptpkg.VideoBackgroundSpec{}
	}
	req.Render.Background.Mode = channelapply.VideoBackgroundModeAsset
	req.Render.Background.AssetID = plate.ID
	return nil
}

func applyBackgroundMusicSelection(req *contract.GenerateRequest, policy mediaregistry.EditingAssetsPolicy, seed string) error {
	if len(req.BackgroundMusic) > 0 {
		return nil
	}
	if req.Audio != audiocap.AudioModeCombinedTimeline {
		return nil
	}
	// mix_policy=voiceover_only means the deliverable has ONE audio layer.
	// Injecting the policy's BGM here made applyBackgroundMusicSelection the
	// hidden owner of a layer the mix then discarded: on de-r8-final it looped
	// bgm3 over 19 minutes with 5 ducking ramps and cost pipelinegen-muscles
	// 52.5s of decode/mix/re-encode. An EXPLICIT background_music[] is still
	// honoured (the len guard above); only the implicit selection is skipped.
	if req.MixPolicy.Normalize() == audiocap.MixVoiceoverOnly {
		return nil
	}
	track, err := policy.SelectBGM(seed)
	if err != nil {
		return fmt.Errorf("apply editing asset policy: background music: %w", err)
	}
	req.BackgroundMusic = []scriptpkg.BackgroundMusicIntent{{
		AssetID:            track.Alias,
		Loop:               policy.BGM.Loop,
		GainDB:             policy.BGM.GainDB,
		DuckUnderVoiceover: policy.BGM.DuckUnderVoiceover,
		DuckGainDB:         policy.BGM.DuckGainDB,
	}}
	return nil
}

// backgroundSelectionIsBlank reports whether the caller left the clip
// background unspecified. An explicit mode is caller intent and is preserved;
// notably mode=none (or blur_source) must not be replaced by a plate.
func backgroundSelectionIsBlank(spec *scriptpkg.VideoBackgroundSpec) bool {
	if spec == nil {
		return true
	}
	return strings.TrimSpace(spec.Mode) == "" && strings.TrimSpace(spec.AssetID) == ""
}
