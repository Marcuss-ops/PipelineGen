package cliprender

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// validatePlanSoundEffects re-checks the sealed cue set: every cue names an
// indexed asset with verified bytes and a window inside the clip.
func validatePlanExternalAudio(audio *PlanExternalAudio) error {
	if audio == nil {
		return nil
	}
	if audio.AssetID == "" || audio.Path == "" || !digest.IsCanonicalSHA256(audio.SHA256) {
		return fmt.Errorf("audio.external_audio: asset_id, path and sha256 are required")
	}
	if audio.DurationMS <= 0 {
		return fmt.Errorf("audio.external_audio: duration_ms must be positive")
	}
	return nil
}

func validatePlanSoundEffects(cues []PlanSoundEffect, durationMS int64) error {
	if len(cues) > MaxClipSoundEffects {
		return fmt.Errorf("audio.sound_effects: at most %d cues (got %d)", MaxClipSoundEffects, len(cues))
	}
	for i, cue := range cues {
		if cue.AssetID == "" || !digest.IsCanonicalSHA256(cue.SHA256) {
			return fmt.Errorf("audio.sound_effects[%d]: asset_id and sha256 are required", i)
		}
		if cue.StartMS < 0 || cue.DurationMS <= 0 || cue.DurationMS > MaxSoundEffectMS {
			return fmt.Errorf("audio.sound_effects[%d]: start_ms must be >= 0 and duration_ms within (0,%d]", i, MaxSoundEffectMS)
		}
		if cue.StartMS+cue.DurationMS > durationMS {
			return fmt.Errorf("audio.sound_effects[%d]: window %d..%d exceeds clip duration %d", i, cue.StartMS, cue.StartMS+cue.DurationMS, durationMS)
		}
		if cue.GainDB < MinSoundEffectGainDB || cue.GainDB > MaxSoundEffectGainDB {
			return fmt.Errorf("audio.sound_effects[%d]: gain_db must be within [%.0f,0]", i, MinSoundEffectGainDB)
		}
	}
	return nil
}

func normalizeForegroundScale(value int) int {
	if value == 0 {
		return 100
	}
	return value
}

// cloneVisualStyle copies the canonical visual style block so the sealed
// plan never shares a pointer with the caller's mutable request. A nil input
// stays nil (no empty block on the wire).
func cloneVisualStyle(in *scriptpkg.VideoVisualStyleSpec) *scriptpkg.VideoVisualStyleSpec {
	if in == nil {
		return nil
	}
	out := *in
	if in.Stroke != nil {
		stroke := *in.Stroke
		out.Stroke = &stroke
	}
	if in.Shadow != nil {
		shadow := *in.Shadow
		out.Shadow = &shadow
	}
	if in.TransitionIn != nil {
		transition := *in.TransitionIn
		out.TransitionIn = &transition
	}
	return &out
}

// Seal computes the deterministic PlanSHA256 over the plan content.
func (p *ClipRenderPlanV1) Seal() error {
	if p == nil {
		return fmt.Errorf("%w: nil plan", ErrInvalidClipPlan)
	}
	hash, err := p.Hash()
	if err != nil {
		return err
	}
	p.PlanSHA256 = hash
	return nil
}

// Hash computes the deterministic digest with PlanSHA256 zeroed (so sealing
// is idempotent and drift is detectable).
func (p ClipRenderPlanV1) Hash() (string, error) {
	copyPlan := p
	copyPlan.PlanSHA256 = ""
	b, err := json.Marshal(copyPlan)
	if err != nil {
		return "", fmt.Errorf("hash clip render plan: %w", err)
	}
	sum := digest.SHA256Bytes(b)
	return sum, nil
}

// Validate enforces the plan contract fail-closed: identity, resolved blocks,
// matching hashes, valid enum values, and a PlanSHA256 that matches the
// content (tamper / partial-mutation detection).
func (p ClipRenderPlanV1) Validate() error {
	if p.Version != PlanVersion || p.RunID == "" || p.OutputPath == "" {
		return fmt.Errorf("%w: version, run_id, or output_path missing", ErrInvalidClipPlan)
	}
	if p.Source.AssetID == "" || p.Source.Path == "" || !digest.IsCanonicalSHA256(p.Source.SHA256) {
		return fmt.Errorf("%w: source must carry asset_id, path, and sha256", ErrInvalidClipPlan)
	}
	if p.Output.ContractID == "" || p.Output.Container == "" || p.Output.VideoCodec == "" ||
		p.Output.PixelFormat == "" || p.Output.Width <= 0 || p.Output.Height <= 0 ||
		p.Output.FPSNum <= 0 || p.Output.FPSDen <= 0 {
		return fmt.Errorf("%w: output contract is incomplete", ErrInvalidClipPlan)
	}
	if p.Output.RequiredExtradataSHA256 != "" && !digest.IsCanonicalSHA256(p.Output.RequiredExtradataSHA256) {
		return fmt.Errorf("%w: output.required_extradata_sha256 must be a 64-hex SHA-256", ErrInvalidClipPlan)
	}
	if p.Output.ForegroundScalePercent != 0 && (p.Output.ForegroundScalePercent < 1 || p.Output.ForegroundScalePercent > 100) {
		return fmt.Errorf("%w: foreground_scale_percent must be within [1,100]", ErrInvalidClipPlan)
	}
	if err := ValidatePlanSourceFrame(p.Output.SourceFrame, p.Output.ForegroundScalePercent); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidClipPlan, err)
	}
	if err := ValidateClipEffects(p.Output.Effects, p.Output.Grid); err != nil {
		return fmt.Errorf("%w: output.%w", ErrInvalidClipPlan, err)
	}
	switch p.Audio.Mode {
	case AudioModeCopyIfCompatible:
	case AudioModeTranscode:
		return fmt.Errorf("%w: audio mode transcode is not supported: the native mux copies the source stream", ErrInvalidClipPlan)
	default:
		return fmt.Errorf("%w: invalid audio mode %q", ErrInvalidClipPlan, p.Audio.Mode)
	}
	if p.Audio.Codec == "" || p.Audio.SampleRate <= 0 || p.Audio.Channels <= 0 {
		return fmt.Errorf("%w: audio contract is incomplete", ErrInvalidClipPlan)
	}
	if err := validatePlanSoundEffects(p.Audio.SoundEffects, p.DurationMS); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidClipPlan, err)
	}
	if err := validatePlanExternalAudio(p.Audio.ExternalAudio); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidClipPlan, err)
	}

	// The optional blocks are validated in the SAME order they were
	// inline: background, watermark, subtitles. Each helper is a verbatim
	// move of its block, so a plan with two defects still reports the
	// first one in this order.
	if err := validatePlanBackground(p.Background); err != nil {
		return err
	}

	if err := validatePlanWatermark(p.Watermark); err != nil {
		return err
	}

	if err := validatePlanSubtitles(p.Subtitles); err != nil {
		return err
	}

	if err := validatePlanOverlay(p.Overlay, p.DurationMS); err != nil {
		return err
	}

	if err := ValidatePlanLightLeak(p.LightLeak, p.DurationMS); err != nil {
		return err
	}

	expected, err := p.Hash()
	if err != nil {
		return err
	}
	if p.PlanSHA256 != expected {
		return fmt.Errorf("%w: got %q want %q", ErrClipPlanDrift, p.PlanSHA256, expected)
	}
	return nil
}

// validatePlanBackground enforces the resolved background contract. A nil
// block is no background at all, so it validates. Declaring mode=none or
// blur_source WITH a kind is a contradiction rather than extra information,
// and mode=asset REQUIRES the media family: a sealed plan that cannot say
// whether the plate is an image or a video is exactly the ambiguity the
// kind field removes.
func validatePlanBackground(bg *PlanBackground) error {
	if bg == nil {
		return nil
	}
	switch bg.Mode {
	case BackgroundModeNone, BackgroundModeBlurSource:
		// No asset (and therefore no media family) is required — and a
		// declared kind is a contradiction, not extra information.
		if bg.Kind != "" {
			return fmt.Errorf("%w: background mode=%s must not carry a kind (got %q)", ErrInvalidClipPlan, bg.Mode, bg.Kind)
		}
	case BackgroundModeAsset:
		if bg.AssetID == "" || bg.Path == "" || !digest.IsCanonicalSHA256(bg.SHA256) {
			return fmt.Errorf("%w: background mode=asset requires asset_id, path, and sha256", ErrInvalidClipPlan)
		}
		if !IsBackgroundKind(bg.Kind) {
			return fmt.Errorf("%w: background mode=asset requires kind to be one of %s, %s (got %q)", ErrInvalidClipPlan, BackgroundKindImage, BackgroundKindVideo, bg.Kind)
		}
	default:
		return fmt.Errorf("%w: invalid background mode %q", ErrInvalidClipPlan, bg.Mode)
	}
	if err := ValidateBackgroundTreatment(bg.Mode, bg.BlurPX, bg.Zoom); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidClipPlan, err)
	}
	return nil
}

// validatePlanWatermark enforces the resolved watermark contract. Text and a
// resolved asset are alternatives, not both-or-nothing: a text watermark
// needs no asset, and an asset watermark needs a canonical address.
func validatePlanWatermark(wm *PlanWatermark) error {
	if wm == nil {
		return nil
	}
	if strings.TrimSpace(wm.Text) == "" && (wm.AssetID == "" || wm.Path == "" || !digest.IsCanonicalSHA256(wm.SHA256)) {
		return fmt.Errorf("%w: watermark requires asset_id, path, and sha256", ErrInvalidClipPlan)
	}
	switch wm.Position {
	case PositionTopLeft, PositionTopRight, PositionCenter, PositionBottomLeft, PositionBottomRight:
	default:
		return fmt.Errorf("%w: invalid watermark position %q", ErrInvalidClipPlan, wm.Position)
	}
	if wm.Opacity < 0 || wm.Opacity > 1 {
		return fmt.Errorf("%w: watermark opacity must be within [0,1]", ErrInvalidClipPlan)
	}
	if wm.MarginPX < 0 {
		return fmt.Errorf("%w: watermark margin_px must be >= 0", ErrInvalidClipPlan)
	}
	return nil
}

// validatePlanSubtitles enforces the resolved subtitle contract: the ASS
// artifact is already compiled and addressed, so the worker never
// regenerates it.
func validatePlanSubtitles(sub *PlanSubtitles) error {
	if sub == nil {
		return nil
	}
	switch sub.Mode {
	case SubtitlesModeBurn, SubtitlesModeSidecar:
	default:
		return fmt.Errorf("%w: invalid subtitle mode %q", ErrInvalidClipPlan, sub.Mode)
	}
	if sub.Path == "" || !digest.IsCanonicalSHA256(sub.SHA256) {
		return fmt.Errorf("%w: subtitles require an ASS path + sha256", ErrInvalidClipPlan)
	}
	return nil
}

// validatePlanOverlay enforces the resolved overlay contract. A declared
// overlay with no segment is the single worst outcome — the plan claims an
// overlay and composites nothing — so it fails closed instead of rendering a
// clip whose overlay silently disappeared.
//
// Every segment must be addressed by a canonical render artifact and carry a
// window on the clip timeline: Chronon samples the segment at
// (frame - layer_start), so a window that is inverted or starts before zero
// composites the wrong frames, and a window past the clip duration asks the
// renderer for frames the source does not have.
func validatePlanOverlay(overlay *PlanOverlay, durationMS int64) error {
	if overlay == nil {
		return nil
	}
	if len(overlay.Segments) == 0 {
		return fmt.Errorf("%w: overlay declared with no segments", ErrInvalidClipPlan)
	}
	for i, seg := range overlay.Segments {
		if seg.Path == "" || !digest.IsCanonicalSHA256(seg.SHA256) {
			return fmt.Errorf("%w: overlay segment %d requires a segment path + sha256", ErrInvalidClipPlan, i)
		}
		if seg.StartMS < 0 || seg.EndMS <= seg.StartMS {
			return fmt.Errorf("%w: overlay segment %d window [%d, %d) is invalid", ErrInvalidClipPlan, i, seg.StartMS, seg.EndMS)
		}
		if durationMS > 0 && seg.EndMS > durationMS {
			return fmt.Errorf("%w: overlay segment %d window end %dms exceeds the clip duration %dms", ErrInvalidClipPlan, i, seg.EndMS, durationMS)
		}
	}
	return nil
}

// isSHA256Hex preserves the package-level validation seam used by plan,
// continuation and chunk contracts while delegating to the digest SSOT.
func isSHA256Hex(value string) bool { return digest.IsCanonicalSHA256(value) }
