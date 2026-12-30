package script

import (
	"encoding/json"
	"fmt"
	"strings"

	audio "github.com/Marcuss-ops/PipelineGen/internal/kernel/audio"
)

// OutputSpec declares which post-generation artifacts to produce.
// ExtractEntities and GenerateMetadata are Toggle tri-state values.
// Caller-explicit ToggleDisabled survives the applySafetyDefaults +
// ApplyPreset chain. SaveToDB is a bool persistence flag.
type OutputSpec struct {
	// SkipScriptJSONDrivePublication is the LEGACY opt-out for the script.json
	// Drive copy. It is a pointer so an omitted field means "not stated" and
	// the default can be local-only without breaking old payloads that wrote
	// `skip_script_json_drive_publication: false` explicitly.
	SkipScriptJSONDrivePublication *bool `json:"skip_script_json_drive_publication,omitempty"`
	// PublishScriptJSONToDrive is the explicit opt-in for the script.json Drive
	// copy. The full result is already durable in job_results (/api/jobs/{id}
	// /full) and on the job filesystem, and no downstream consumer reads it
	// from Drive, so the default is local-only.
	PublishScriptJSONToDrive bool `json:"publish_script_json_to_drive,omitempty"`
	// PublishFinalAudioToDrive opts the certified master back into Drive. Final
	// jobs hand the audio to the Master 51 through the ObjectStore, so the
	// default (false) keeps it local.
	PublishFinalAudioToDrive bool `json:"publish_final_audio_to_drive,omitempty"`
	// PublishFinalVideoToDrive opts the composite into Drive when the plan did
	// not resolve render.drive_folder_id. The default (false) keeps it local
	// instead of falling back to the youtube_clip catalog folder.
	PublishFinalVideoToDrive bool `json:"publish_final_video_to_drive,omitempty"`
	// Delivery says whether the job's terminal state depends on the composite
	// reaching Drive. Omitted means required (the historical contract);
	// optional keeps the copy best-effort on the Producer outbox; none asks for
	// no Drive copy at all. It is separate from the two flags above because
	// those answer WHERE a copy belongs, this answers WHETHER the run waits.
	Delivery DeliverySpec `json:"delivery,omitempty"`

	// VideoRender requests reconstruction of every resolved clip with the
	// selected subtitle/watermark layers. It is opt-in and is carried through
	// script.generate into the localized render fan-out.
	Render VideoRenderSpec `json:"render,omitempty"`
	// SSOT: watermark/subtitles configuration lives ONLY in output.render.
	// The former top-level compatibility spellings (output.watermark /
	// output.subtitles) were removed — two spellings for one fact caused the
	// watermark drift fixed in the visual-contract cleanup.
	// Audio is a decode tombstone for the retired `output.audio` spelling.
	// Canonical audio intent lives on GenerationItem.Audio; this field is
	// rejected at ingress and never read by runtime builders.
	Audio AudioOutputConfig `json:"audio,omitempty"`
	// TTSRate overrides the Edge TTS speaking rate for this generation item
	// (for example "+10%"). Empty preserves the canonical script voiceover rate.
	TTSRate string `json:"tts_rate,omitempty"`
	// ── Postprocessors (Toggle tri-state) ──────────────────────────
	//
	// ExtractEntities is resolved by the semantic runner before the
	// postprocessor walk. Caller
	// explicit ToggleDisabled is preserved through the resolution
	// chain.
	ExtractEntities Toggle `json:"extract_entities,omitempty"`

	// GenerateMetadata is an ACTIVE inline postprocessor
	// (ProcessorMetadata). See ExtractEntities comment for
	// Toggle semantics.
	GenerateMetadata Toggle `json:"generate_metadata,omitempty"`
	// GenerateSceneImages enables the canonical per-scene AI image
	// postprocessor. It is opt-in; omitted and disabled both leave the
	// image processor out of the plan.
	GenerateSceneImages Toggle `json:"generate_scene_images,omitempty"`

	StockEnabled  Toggle              `json:"stock_enabled,omitempty"`
	StockBindings []StockBindingInput `json:"stock_bindings,omitempty"`

	// ── Persistence (bool — out of PR-3 scope per action plan) ──
	SaveToDB bool `json:"save_to_db,omitempty"`
	// GenerateTimeline requests the canonical timeline metadata artifact
	// (scene durations, video segments) WITHOUT binary render
	// materialization. It only needs transcripts and Drive references;
	// no local media is staged and no render job is enqueued.
	GenerateTimeline bool `json:"generate_timeline,omitempty"`

	// ── Voiceover options ────────────────────────────────────────────
	// VoiceoverEnabled is the canonical capability toggle. Routing fields
	// below select the destination only; they are not consulted as an
	// implicit enable switch after normalization.
	VoiceoverEnabled  Toggle `json:"voiceover_enabled,omitempty"`
	VoiceoverGroup    string `json:"voiceover_group,omitempty"`
	VoiceoverFolderID string `json:"voiceover_folder_id,omitempty"`

	// ── Document options ─────────────────────────────────────────────
	DriveFolderID string `json:"drive_folder_id,omitempty"`

	// ── Formatting ──────────────────────────────────────────────────
	MaxChars  int    `json:"max_chars,omitempty"`
	OutputFmt string `json:"output_fmt,omitempty"`

	// ── Translations ────────────────────────────────────────────────
	Languages []string `json:"languages,omitempty"`

	// PR-TRANSLATE-SCRIPT-SPEC PR-5+PR-6 (2026-07-09): the canonical
	// opt-in trigger for the TranslationProcessor. When non-empty,
	// buildPostprocessorList appends ProcessorTranslation between
	// metadata and clip_bindings in the EXECUTION order so the
	// translated SpecScene is visible to the downstream clip binder
	// (localised Drive links + clip titles). Empty string is the
	// "no translation requested" sentinel — caller-omission is
	// distinguishable from caller-explicit-empty because callers
	// that want "explicit no translation" pass TranslateTo="". The
	// resolution chain (caller > preset > config > safety) applies
	// unchanged from PR-3.
	//
	// godlike/07 NO-FAKE-AVAILABILITY: a caller that supplies
	// TranslateTo="en" (the script's primary language) intentionally
	// bypasses translation (translator would no-op into ErrTranslationEqualToSource)
	// — this is the canonical explicit opt-in for "I already wrote in
	// the target language, don't waste LLM tokens". The processor
	// surfaces the no-op soft-warning + the bounded-reason metric so
	// operator dashboards can distinguish "translator idle" from
	// "translator absent".
	//
	// godlike/06 SSOT (one-canonical-owner-per-fact): TranslateTo lives
	// ONLY here on OutputSpec. BuildPlan copies it onto the
	// canonical ResolvedGenerationPlan so the postprocessor reads
	// a single source (the plan); no duplicate expression in
	// ResolvedGenerationPlan or in processor_translation.go.
	TranslateTo string `json:"translate_to,omitempty"`
}

type AudioOutputConfig struct {
	Mode string `json:"mode,omitempty"`
	// OverlaySFX is the run-level YES/NO switch for EVERY overlay-bound cue
	// (group policies, legacy random lanes, explicit image pins and overlay
	// transitions). "off" means zero overlay cues; clip-start audio and the
	// voiceover are independent. Omitted keeps the historical on behaviour.
	OverlaySFX string `json:"overlay_sfx,omitempty"`
	// TypingSound is the per-reveal lane for typewriter overlay motions:
	// off (default), auto (indexed typing family, skip when absent), or fixed
	// (typing_sound_asset_id is mandatory). Unlike a group entrance cue, a
	// typing cue follows the renderer's grapheme/word reveal schedule.
	TypingSound            string   `json:"typing_sound,omitempty"`
	TypingSoundAssetID     string   `json:"typing_sound_asset_id,omitempty"`
	TypingSoundGainDB      *float64 `json:"typing_sound_gain_db,omitempty"`
	TypingSoundMinGapMS    int64    `json:"typing_sound_min_gap_ms,omitempty"`
	TypingSoundMaxTicksSec int      `json:"typing_sound_max_ticks_per_second,omitempty"`
	// OverlayGroupSFX selects the sound-effect policy independently for each
	// visual group. Missing policies remain silent unless a legacy random flag
	// explicitly enables that lane.
	OverlayGroupSFX map[string]GroupSFXPolicy `json:"overlay_group_sfx,omitempty"`
	// RandomSFXOnClipStart adds a deterministic random whoosh at the start
	// of every real video clip in the generated timeline. It is opt-in.
	RandomSFXOnClipStart bool `json:"random_sfx_on_clip_start,omitempty"`
	// RandomSFXOnImageOverlay pairs an independently mixed cue with each
	// image overlay (including entity-image cards with text). The producer
	// selects concrete assets before queueing.
	RandomSFXOnImageOverlay bool `json:"random_sfx_on_image_overlay,omitempty"`
	// ClipStartSoundEffects pins one explicit cue at the start of each named
	// clip. The random clip-start lane still covers every clip left
	// unclaimed when RandomSFXOnClipStart is true.
	ClipStartSoundEffects []ClipStartSoundEffectIntent `json:"clip_start_sound_effects,omitempty"`
	// RandomSFXOnPhraseOverlay pairs a deterministic cue with each phrase
	// overlay (including each text segment in a fused phrase chain).
	RandomSFXOnPhraseOverlay bool `json:"random_sfx_on_phrase_overlay,omitempty"`
	// VoiceoverLanguages limits speech synthesis independently from the
	// translated output languages. Nil preserves legacy synthesis for the
	// source and every requested translation; a non-nil list selects the
	// exact languages to synthesize.
	VoiceoverLanguages []string `json:"voiceover_languages,omitempty"`
	// Timing is the canonical voiceover timing policy nested inside the
	// existing audio config (wire key "timing"). nil means the pipeline
	// applies the canonical defaults (best_effort / word / [json]) —
	// timing capture is never implicitly mandatory.
	Timing *audio.TimingRequest `json:"timing,omitempty"`

	// MixPolicy is the editorial mix decision applied when compiling the
	// audio plan: "VOICEOVER_ONLY" or "VOICEOVER_DUCKED_CLIP" (the wire
	// spelling "voiceover_with_ducked_clip" normalizes to the latter).
	// Empty means no policy (legacy full-volume overlap).
	MixPolicy audio.AudioMixPolicy `json:"mix_policy,omitempty"`

	// BackgroundMusic is the ordered list of BGM layer intents. Each entry
	// references an asset by asset_id only — filesystem paths are never
	// accepted at the wire boundary. Entries may cover disjoint windows of
	// the timeline (start_ms/end); the compiler resolves each window into
	// fully determined timeline events.
	BackgroundMusic []BackgroundMusicIntent `json:"background_music,omitempty"`

	// SoundEffects is the list of SFX intents, placed either at absolute
	// timeline offsets (at_ms) or relative to a scene (scene_id + anchor +
	// offset_ms). Each entry references an asset by asset_id only.
	SoundEffects []SoundEffectIntent `json:"sound_effects,omitempty"`
}

// GroupSFXPolicy is the per-animation-group sound-effect policy. Random
// selection is deterministic for a given render; fixed repeats one asset.
type GroupSFXPolicy struct {
	Mode       string   `json:"mode"`
	AssetID    string   `json:"asset_id,omitempty"`
	Family     string   `json:"family,omitempty"`
	GainDB     *float64 `json:"gain_db,omitempty"`
	DurationMS *int64   `json:"duration_ms,omitempty"`
}

// HasAnyPostprocessor returns true when at least one active postprocessor
// flag is non-disabled (ToggleEnabled or ToggleDefault resolve to true;
// ToggleDisabled resolves to false). SaveToDB is intentionally out of scope.
func (o *OutputSpec) HasAnyPostprocessor() bool {
	return o.ExtractEntities.AsBool() ||
		o.GenerateMetadata.AsBool() ||
		o.GenerateSceneImages.AsBool()
}

// VideoRenderSpec is the opt-in video reconstruction contract carried by
// POST /api/script/generate. It is deliberately independent from the
// narration contract: generation decides the scenes, while the localized
// render fan-out materializes each selected clip.
//
// The block is the SSOT for the full visual stack: background, watermark,
// and subtitles. Style/shadow/transition live ONLY here (canonical
// definition in the kernel); the capability boundaries project them into
// their typed equivalents instead of re-defining parallel structs.
type VideoRenderSpec struct {
	Enabled      bool                 `json:"enabled,omitempty"`
	OverlaysOnly bool                 `json:"overlays_only,omitempty"`
	Background   *VideoBackgroundSpec `json:"background,omitempty"`
	Watermark    *VideoWatermarkSpec  `json:"watermark,omitempty"`
	Subtitles    *VideoSubtitlesSpec  `json:"subtitles,omitempty"`
	// SourceFrame is the optional card treatment of each rendered clip: the
	// bounding frame behind the clip plus its drop shadow, perimeter stroke
	// and corner radius. It is the payload owner of "the clip is a card with
	// a visible box"; the clip.render boundary transports it verbatim.
	SourceFrame *VideoSourceFrameSpec `json:"source_frame,omitempty"`
	// Effects and Grid are native Chronon treatments for every localized clip
	// rendered by script.generate. Their shapes mirror clip.render's output
	// contract while keeping kernel/script independent of that capability.
	Effects []VideoClipEffectSpec `json:"effects,omitempty"`
	// EffectProfile is the requested intensity envelope for Effects:
	// "clean" (no effect), "light" (default for longform documentary),
	// "standard", "strong". Empty keeps legacy validation for archived payloads.
	EffectProfile string             `json:"effect_profile,omitempty"`
	Grid          *VideoClipGridSpec `json:"grid,omitempty"`
	// SubtitlePresets are reusable request-local styles selected by
	// subtitles.preset or subtitles.style_id.
	SubtitlePresets        map[string]VideoVisualStyleSpec `json:"subtitle_presets,omitempty"`
	RenderConcurrency      int                             `json:"render_concurrency,omitempty"`
	ForegroundScalePercent int                             `json:"foreground_scale_percent,omitempty"`
	OutputDir              string                          `json:"output_dir,omitempty"`
	// DriveFolderID is the parent Drive folder for rendered clips. When
	// DriveSubfolderName is set, the renderer creates/reuses that child.
	DriveFolderID      string `json:"drive_folder_id,omitempty"`
	DriveSubfolderName string `json:"drive_subfolder_name,omitempty"`
	// DriveRootOnly keeps rendered files directly in DriveFolderID when true.
	// The normal run-scoped subfolder default remains enabled otherwise.
	DriveRootOnly bool `json:"drive_root_only,omitempty"`
	// RequireGPU is the request's explicit GPU demand. It is tri-state on
	// purpose: absent (nil) keeps the renderer's own execution policy, which is
	// what every payload written before this field was honoured expects.
	// true demands the GPU lane (a software backend fails the render) and
	// false explicitly releases the demand, so a render may take the software
	// lane instead of failing when the device cannot satisfy it. The value is
	// propagated verbatim onto every overlay child render job.
	RequireGPU *bool `json:"require_gpu,omitempty"`
}

// RequiresGPU reports whether the request EXPLICITLY demands the GPU lane.
// An absent declaration is not a demand: the renderer keeps its own policy.
func (s *VideoRenderSpec) RequiresGPU() bool {
	return s != nil && s.RequireGPU != nil && *s.RequireGPU
}

// ReleasesGPU reports whether the request EXPLICITLY releases the GPU
// requirement, so a render may use the software lane instead of failing.
func (s *VideoRenderSpec) ReleasesGPU() bool {
	return s != nil && s.RequireGPU != nil && !*s.RequireGPU
}

// VideoBackgroundSpec selects the rendered background behind the source
// clip. Mode is one of none, blur_source, asset (canonical literals owned
// by the cliprender capability): blur_source derives the blurred background
// from the source itself, asset requires AssetID. Mode "" (omitted)
// normalises to none.
type VideoBackgroundSpec struct {
	Mode    string `json:"mode,omitempty"`
	AssetID string `json:"asset_id,omitempty"`
	// Profile is a human-friendly editorial label (for example "Boxe" or
	// "Discovery"). The script-generation boundary resolves it to AssetID
	// before the request enters the durable pipeline.
	Profile string `json:"profile,omitempty"`
	// BlurPX and Zoom are the blurred-plate treatment of mode=blur_source:
	// the gaussian radius of the plate DERIVED from the source clip and the
	// scale of that plate. Zero means the renderer's certified default
	// (cliprender.DefaultBackgroundBlurPX / cover). They are rejected on
	// none/asset, which carry no derived plate, and both participate in the
	// localized render fingerprint. The bounds are owned by
	// cliprender.ValidateBackgroundTreatment; this struct only transports the
	// caller's intent.
	BlurPX float64 `json:"blur_px,omitempty"`
	Zoom   float64 `json:"zoom,omitempty"`
}

// UnmarshalJSON keeps the payload ergonomic: `background: "Boxe"` is
// accepted alongside the canonical object form. Resolution remains outside
// this kernel package so the kernel does not depend on the media registry.
func (s *VideoBackgroundSpec) UnmarshalJSON(data []byte) error {
	if s == nil {
		return fmt.Errorf("video background: cannot unmarshal into nil receiver")
	}
	if len(data) > 0 && data[0] == '"' {
		var profile string
		if err := json.Unmarshal(data, &profile); err != nil {
			return fmt.Errorf("video background profile: %w", err)
		}
		*s = VideoBackgroundSpec{Profile: profile}
		return nil
	}
	type plainVideoBackgroundSpec VideoBackgroundSpec
	var decoded plainVideoBackgroundSpec
	if err := decodeStrictJSON(data, &decoded); err != nil {
		return fmt.Errorf("video background object: %w", err)
	}
	*s = VideoBackgroundSpec(decoded)
	return nil
}

// VideoVisualStyleSpec is the canonical shared visual override block for
// video layers (watermark + subtitles). Every field is optional so existing
// payloads keep their exact behaviour; the render boundary projects these
// into the strongly-typed Chronon/Rust layer style.
type VideoVisualStyleSpec struct {
	// Concise payload aliases used by clip subtitle presets.
	Font         string               `json:"font,omitempty"`
	Position     string               `json:"position,omitempty"`
	Size         float64              `json:"size,omitempty"`
	Color        string               `json:"color,omitempty"`
	FontSizePX   float64              `json:"font_size_px,omitempty"`
	WidthPX      int                  `json:"width_px,omitempty"`
	HeightPX     int                  `json:"height_px,omitempty"`
	ScalePercent float64              `json:"scale_percent,omitempty"`
	Stroke       *VideoStrokeSpec     `json:"stroke,omitempty"`
	Shadow       *VideoShadowSpec     `json:"shadow,omitempty"`
	TransitionIn *VideoTransitionSpec `json:"transition_in,omitempty"`
	// Background is the optional rounded plate behind the text. It applies to
	// clip subtitles and text watermarks; RenderingGen lowers it to a native
	// shape layer instead of dropping it as a text box_style.
	Background *VideoTextBackgroundSpec `json:"background,omitempty"`
}

// VideoStrokeSpec is the canonical solid outline block shared by every video
// text layer. Color is a CSS-style hex string ("#RRGGBB"); Width is in
// render pixels. When a layer declares only a shadow, the plan boundary
// derives a stroke from the shadow color so subtitle text always carries a
// readable black contour; an explicit stroke always wins over that fallback.
type VideoStrokeSpec struct {
	Color string  `json:"color,omitempty"`
	Width float64 `json:"width,omitempty"`
}

// VideoShadowSpec is the canonical drop-shadow block shared by every video
// layer. Color is a CSS-style hex string ("#RRGGBB"); offsets are in pixels.
type VideoShadowSpec struct {
	Color   string  `json:"color,omitempty"`
	Opacity float64 `json:"opacity,omitempty"`
	BlurPX  float64 `json:"blur_px,omitempty"`
	OffsetX float64 `json:"offset_x,omitempty"`
	OffsetY float64 `json:"offset_y,omitempty"`
}

// VideoTransitionSpec is the canonical entry-animation block for a video
// layer. Preset selects the animation intent (e.g. fade_in); DurationMS is
// the animation length in milliseconds.
type VideoTransitionSpec struct {
	Preset     string `json:"preset,omitempty"`
	DurationMS int64  `json:"duration_ms,omitempty"`
}

// VideoSourceFrameSpec is the canonical card declaration of a rendered clip:
// the bounding frame painted BEHIND the clip, the card's drop shadow, a thin
// perimeter stroke and the clip's own corner radius. The JSON keys are the
// clip.render output contract's keys, so the script boundary projects the
// caller's block verbatim instead of spelling it a second time.
//
// It is what makes the payload express "show this clip inside a box of this
// size with this shadow colour over this background" without business logic in
// the render worker: the producer owns the intent, the renderer owns geometry.
type VideoSourceFrameSpec struct {
	Border       *VideoFrameBorderSpec `json:"border,omitempty"`
	Shadow       *VideoFrameShadowSpec `json:"shadow,omitempty"`
	Stroke       *VideoFrameStrokeSpec `json:"stroke,omitempty"`
	ClipRadiusPX float64               `json:"clip_radius_px,omitempty"`
}

// VideoFrameBorderSpec is the visible frame around the clip. WidthPX is the
// thickness in output pixels, Color is #RRGGBB, RadiusPX the outer radius.
type VideoFrameBorderSpec struct {
	WidthPX  float64 `json:"width_px"`
	Color    string  `json:"color"`
	RadiusPX float64 `json:"radius_px,omitempty"`
}

// VideoFrameShadowSpec is the drop shadow of the card (the frame when a border
// exists, the clip itself otherwise). Color is #RRGGBB; offsets are pixels.
type VideoFrameShadowSpec struct {
	Color    string  `json:"color"`
	Opacity  float64 `json:"opacity,omitempty"`
	BlurPX   float64 `json:"blur_px,omitempty"`
	OffsetXP float64 `json:"offset_x_px,omitempty"`
	OffsetYP float64 `json:"offset_y_px,omitempty"`
}

// VideoFrameStrokeSpec is a thin outline painted ON the clip perimeter (unlike
// the border, it adds no padded plate behind the media).
type VideoFrameStrokeSpec struct {
	WidthPX float64 `json:"width_px"`
	Color   string  `json:"color"`
}

// VideoClipEffectSpec selects a bounded native Chronon effect for the clip
// composite. Its shared kernel validator is also used by cliprender planning.
type VideoClipEffectSpec struct {
	Type string `json:"type" yaml:"type"`
	// Preset is a closed, perceptibility-tested scanline look
	// (crt_subtle/crt_visible/crt_strong). It is mutually exclusive with
	// explicit amount/wavelength and is expanded during normalization.
	Preset     string  `json:"preset,omitempty" yaml:"preset,omitempty"`
	Amount     float64 `json:"amount,omitempty" yaml:"amount,omitempty"`
	Radius     float64 `json:"radius,omitempty" yaml:"radius,omitempty"`
	Softness   float64 `json:"softness,omitempty" yaml:"softness,omitempty"`
	BlockSize  int     `json:"block_size,omitempty" yaml:"block_size,omitempty"`
	Size       int     `json:"size,omitempty" yaml:"size,omitempty"`
	Angle      float64 `json:"angle,omitempty" yaml:"angle,omitempty"`
	Intensity  float64 `json:"intensity,omitempty" yaml:"intensity,omitempty"`
	Amplitude  float64 `json:"amplitude,omitempty" yaml:"amplitude,omitempty"`
	Wavelength float64 `json:"wavelength,omitempty" yaml:"wavelength,omitempty"`
	Seed       uint32  `json:"seed,omitempty" yaml:"seed,omitempty"`
	Animated   bool    `json:"animated,omitempty" yaml:"animated,omitempty"`
	Curvature  float64 `json:"curvature,omitempty" yaml:"curvature,omitempty"`
	Scale      float64 `json:"scale,omitempty" yaml:"scale,omitempty"`
	Threshold  float64 `json:"threshold,omitempty" yaml:"threshold,omitempty"`
	Speed      float64 `json:"speed,omitempty" yaml:"speed,omitempty"`
}

// VideoClipGridSpec draws a procedural grid over the full localized clip.
type VideoClipGridSpec struct {
	// Scope selects the area covered by the grid. Empty/full_canvas preserves
	// the original full-composite behavior; foreground bounds it to the scaled clip.
	Scope       string  `json:"scope,omitempty"`
	Style       string  `json:"style,omitempty"`
	SpacingPX   float64 `json:"spacing_px"`
	LineWidthPX float64 `json:"line_width_px,omitempty"`
	DotRadiusPX float64 `json:"dot_radius_px,omitempty"`
	Color       string  `json:"color"`
	Opacity     float64 `json:"opacity"`
}

type VideoWatermarkSpec struct {
	Enabled  bool                  `json:"enabled,omitempty"`
	Text     string                `json:"text,omitempty"`
	AssetID  string                `json:"asset_id,omitempty"`
	Position string                `json:"position,omitempty"`
	Opacity  float64               `json:"opacity,omitempty"`
	MarginPX int                   `json:"margin_px,omitempty"`
	Style    *VideoVisualStyleSpec `json:"style,omitempty"`
}

type VideoSubtitlesSpec struct {
	Enabled bool                  `json:"enabled,omitempty"`
	Mode    string                `json:"mode,omitempty"`
	StyleID string                `json:"style_id,omitempty"`
	Preset  string                `json:"preset,omitempty"`
	Style   *VideoVisualStyleSpec `json:"style,omitempty"`
}

// The canonical preset table is OWNED by subtitle_presets.go: one registry,
// two projections (generation-time text layer and burned ASS). Every lookup
// goes directly to that registry; there is no second stored table to drift.

// IsValidSubtitlePreset reports whether id names a CANONICAL subtitle preset
// (the table above). Request-local presets are deliberately out of scope: they
// live inside one request and a durable channel profile can never reference
// them. It exists so a durable profile naming a preset this build does not
// ship is rejected at load time instead of silently falling back to another
// typography at render time.
func IsValidSubtitlePreset(id string) bool {
	trimmed := strings.ToLower(strings.TrimSpace(id))
	if trimmed == "" {
		return false
	}
	_, ok := LookupSubtitlePreset(trimmed)
	return ok
}

// ResolveSubtitleStyle projects a canonical subtitle preset (by id) UNDER an
// inline style override (explicit inline fields win), the same precedence rule
// Normalize applies. Empty presetID returns the inline style untouched; an
// unknown preset fails closed. Color/font/position defaulting stays in
// VideoRenderSpec.Normalize, AFTER this merge.
func ResolveSubtitleStyle(presetID string, inline *VideoVisualStyleSpec) (*VideoVisualStyleSpec, error) {
	id := strings.ToLower(strings.TrimSpace(presetID))
	if id == "" {
		return inline, nil
	}
	preset, ok := SubtitlePresetStyle(id)
	if !ok {
		return nil, fmt.Errorf("script: unknown subtitle preset %q", strings.TrimSpace(presetID))
	}
	merged := mergeSubtitlePreset(inline, preset)
	return &merged, nil
}

// Normalize preserves the caller's explicit choices and enables the video
// path whenever the background is a real layer or either requested overlay
// is enabled. Empty values receive the same safe defaults as clip.render.
func (r *VideoRenderSpec) Normalize() {
	if r == nil {
		return
	}
	if r.RenderConcurrency < 1 {
		r.RenderConcurrency = 2
	}
	if r.ForegroundScalePercent < 0 || r.ForegroundScalePercent > 100 {
		r.ForegroundScalePercent = 100
	}
	if r.Background != nil {
		if r.Background.Mode == "" {
			r.Background.Mode = "none"
		}
		if r.Background.Mode != "none" {
			r.Enabled = true
		}
	}
	if r.SourceFrame != nil {
		// A declared card is a visual layer: the clip must be rendered.
		r.Enabled = true
	}
	if len(r.Effects) != 0 || r.Grid != nil {
		r.Enabled = true
	}
	if r.Watermark != nil && r.Watermark.Enabled {
		r.Enabled = true
		if r.Watermark.Position == "" {
			r.Watermark.Position = "top_right"
		}
		if r.Watermark.Opacity == 0 {
			r.Watermark.Opacity = 1
		}
		if r.Watermark.MarginPX <= 0 {
			r.Watermark.MarginPX = 40
		}
		if r.Watermark.Style == nil {
			r.Watermark.Style = &VideoVisualStyleSpec{}
		}
		if r.Watermark.Style.Color == "" {
			r.Watermark.Style.Color = "#FFFFFF"
		}
		if r.Watermark.Style.FontSizePX == 0 {
			if r.Watermark.Style.Size > 0 {
				r.Watermark.Style.FontSizePX = r.Watermark.Style.Size
			} else {
				r.Watermark.Style.FontSizePX = 42
			}
		}
	}
	if r.Subtitles != nil && r.Subtitles.Enabled {
		r.Enabled = true
		if r.Subtitles.Mode == "" {
			r.Subtitles.Mode = "burn"
		}
		presetID := strings.ToLower(strings.TrimSpace(r.Subtitles.Preset))
		if presetID == "" {
			presetID = strings.ToLower(strings.TrimSpace(r.Subtitles.StyleID))
		}
		if r.Subtitles.Style == nil {
			r.Subtitles.Style = &VideoVisualStyleSpec{}
		}
		if r.Subtitles.Style.Font == "" && presetID != "" {
			// Named presets resolve through the single preset registry —
			// canonical table first, then request-local presets. Explicit
			// fields in an inline style remain authoritative: in particular,
			// a caller-provided stroke/shadow must not disappear merely because
			// the font and size came from a named preset.
			if preset, ok := SubtitlePresetStyle(presetID); ok {
				style := mergeSubtitlePreset(r.Subtitles.Style, preset)
				r.Subtitles.Style = &style
			} else if preset, ok := r.SubtitlePresets[presetID]; ok {
				style := mergeSubtitlePreset(r.Subtitles.Style, preset)
				r.Subtitles.Style = &style
			}
		}
		if r.Subtitles.Style.Color == "" {
			r.Subtitles.Style.Color = "#FFFFFF"
		}
		if r.Subtitles.Style.Font == "" {
			r.Subtitles.Style.Font = "Montserrat"
		}
		if r.Subtitles.Style.Position == "" {
			r.Subtitles.Style.Position = "bottom_center"
		}
		if r.Subtitles.Style.FontSizePX == 0 {
			if r.Subtitles.Style.Size > 0 {
				r.Subtitles.Style.FontSizePX = r.Subtitles.Style.Size
			} else {
				r.Subtitles.Style.FontSizePX = 54
			}
		}
		if r.Subtitles.Style.Background != nil {
			r.Subtitles.Style.Background.ApplyDefaults()
		}
	}
	if r.Watermark != nil && r.Watermark.Style != nil && r.Watermark.Style.Background != nil {
		r.Watermark.Style.Background.ApplyDefaults()
	}
}
