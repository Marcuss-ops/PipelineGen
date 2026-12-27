// request_specs.go — clip.render payload specs, split out of request.go (600-line file gate).
package cliprender

import (
	"bytes"
	"encoding/json"
	"fmt"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// BackgroundSpec selects the rendered background. mode "" (omitted) is
// normalised to BackgroundModeNone.
//
// Kind is the media family of the background ASSET (see background.go). It is
// optional: empty means "derive it from the resolved asset's canonical
// MediaType"; an explicit value wins. Kind is rejected for mode=none/
// blur_source: those modes carry no asset, so a declared kind is a
// contradiction.
type BackgroundSpec struct {
	Mode    string `json:"mode,omitempty"`
	AssetID string `json:"asset_id,omitempty"` // required when mode == "asset"
	// Revision is the optional content revision (SHA-256 hex) of the
	// background asset. It enters the render fingerprint and is verified
	// against the resolved bytes; see fingerprint.go for the identity rule.
	Revision string `json:"revision,omitempty"`
	// Kind is one of image|video (BackgroundKindImage / BackgroundKindVideo);
	// empty means "derive from the resolved asset media type".
	Kind string `json:"kind,omitempty"`
	// BlurPX is the gaussian blur radius of the DERIVED blur_source plate, in
	// output pixels. Zero means the renderer default (24 px). Declaring it on
	// mode=none/asset is a contradiction and fails closed: those modes have no
	// derived plate. Bounds: [6,48].
	BlurPX float64 `json:"blur_px,omitempty"`
	// Zoom scales the blurred plate before it is composited, as a factor
	// (1.0 = cover, no extra crop). Zero means the renderer default (1.0, no
	// key on the wire). Bounds: [1,10]. It exists because a gaussian blur
	// samples outside the frame at the edges; a small zoom (1.05–1.15) keeps
	// the plate clean and also lets a preset punch the background in.
	Zoom float64 `json:"zoom,omitempty"`

	// present records which keys the decoded document actually carried. Style
	// resolution needs to distinguish "caller left it to the preset" from
	// "caller explicitly asked for 0/false/empty". Unexported so the wire
	// shape is unchanged.
	present map[string]bool
}

// UnmarshalJSON records key presence and keeps the strict-decoding gate
// inside the block (the outer DisallowUnknownFields no longer reaches a type
// with a custom unmarshaler).
func (b *BackgroundSpec) UnmarshalJSON(data []byte) error {
	present, err := strictObjectKeys(data, "mode", "asset_id", "revision", "kind", "blur_px", "zoom")
	if err != nil {
		return err
	}
	type backgroundAlias BackgroundSpec
	var decoded backgroundAlias
	if err := decodeStrictBlock(data, &decoded); err != nil {
		return err
	}
	*b = BackgroundSpec(decoded)
	b.present = present
	return nil
}

// WatermarkSpec overlays a canonical watermark asset. When disabled the
// block may be omitted entirely.
//
// Opacity and MarginPX deliberately carry NO `omitempty`: both have a non-zero
// contract default, so a requested explicit 0 (invisible watermark / flush to
// the edge) must survive the JSON round trip into the persisted job payload.
// With omitempty an explicit 0 was dropped on marshal and re-defaulted by the
// next Normalize(), which silently changed what the caller asked for.
type WatermarkSpec struct {
	Enabled bool   `json:"enabled,omitempty"`
	Text    string `json:"text,omitempty"`
	AssetID string `json:"asset_id,omitempty"` // required when enabled
	// Revision is the optional content revision (SHA-256 hex) of the
	// watermark asset. It enters the render fingerprint and is verified
	// against the resolved bytes; see fingerprint.go for the identity rule.
	Revision string  `json:"revision,omitempty"`
	Position string  `json:"position,omitempty"` // default top_right
	Opacity  float64 `json:"opacity"`            // 0.0–1.0, default 1.0 when absent
	MarginPX int     `json:"margin_px"`          // >= 0, default 100 when absent
	// Style is the canonical visual override block (size, color, shadow,
	// transition). It is the kernel/script SSOT definition — this boundary
	// projects it verbatim, never re-defines it.
	Style *scriptpkg.VideoVisualStyleSpec `json:"style,omitempty"`

	// opacitySet and marginSet record whether the decoded JSON document
	// carried the key at all. "Absent" and "explicit 0" are different
	// contracts and Normalize() must be able to tell them apart.
	// Unexported so the wire shape stays unchanged.
	opacitySet bool
	marginSet  bool
}

// UnmarshalJSON records the presence of the two optional fields whose default
// is non-zero. encoding/json alone cannot distinguish an omitted key from an
// explicit 0, which is exactly the ambiguity that made a requested opacity 0
// render as 1.0. The alias type avoids recursing into this method.
func (w *WatermarkSpec) UnmarshalJSON(data []byte) error {
	var present map[string]json.RawMessage
	if err := json.Unmarshal(data, &present); err != nil {
		return err
	}
	// encoding/json hands the whole subtree to this method, so
	// DisallowUnknownFields on the outer decoder no longer reaches inside it.
	// Re-establish that gate explicitly: a typo such as "enabld" must be a
	// UNKNOWN_FIELD error, not a silently ignored key that applies defaults.
	for key := range present {
		switch key {
		case "enabled", "text", "asset_id", "revision", "position", "opacity", "margin_px", "style":
		default:
			return fmt.Errorf("json: unknown field %q", key)
		}
	}
	type watermarkAlias WatermarkSpec
	var decoded watermarkAlias
	if err := decodeStrictBlock(data, &decoded); err != nil {
		return err
	}
	*w = WatermarkSpec(decoded)
	_, w.opacitySet = present["opacity"]
	_, w.marginSet = present["margin_px"]
	return nil
}

// TranscriptSpec controls canonical transcript resolution. `auto` is the
// default: reuse the canonical READY text track when it exists, otherwise run
// ASR and persist the generated track once into the DB (never a temp WAV).
// `reuse` keeps the deterministic render lane (no ASR, missing READY fails
// closed); `generate` forces ASR and skips the lookup.
//
// Persist defaults to TRUE (see Normalize). Without persistence an `auto` miss
// or an explicit `generate` repair has nothing to reuse: EVERY clip of a batch
// over the same source re-runs speech recognition, which is the single largest
// per-clip cost that is not the render itself. An EXPLICIT `"persist": false`
// still opts out, which is why the presence of the key is recorded separately
// (persistSet).
type TranscriptSpec struct {
	Mode     string `json:"mode,omitempty"` // default auto
	Language string `json:"language,omitempty"`
	// Revision is the optional canonical transcript revision (the text track
	// SHA-256). It enters the render fingerprint and is verified against the
	// resolved transcript, so changing the transcript while mode/language/
	// persist stay identical is a cache miss instead of stale subtitles. See
	// fingerprint.go for the identity rule.
	Revision string `json:"revision,omitempty"`
	// Persist deliberately has NO omitempty: an explicit false must survive the
	// persisted job payload, otherwise the worker's re-decode would see an
	// absent key and re-apply the true default (the same trap the watermark
	// opacity/margin_px contract documents).
	Persist bool `json:"persist"`

	// persistSet records whether the decoded JSON document carried the persist
	// key at all. "Absent" (apply the true default) and "explicit false" (opt
	// out) are different contracts and Normalize must tell them apart.
	// Unexported so the wire shape stays unchanged.
	persistSet bool
}

// UnmarshalJSON records the presence of persist AND preserves the endpoint's
// strict-decoding contract: encoding/json hands a type with a custom
// UnmarshalJSON its WHOLE subtree, so DisallowUnknownFields on the outer
// decoder no longer reaches inside it. The explicit key check below
// re-establishes that gate.
func (t *TranscriptSpec) UnmarshalJSON(data []byte) error {
	var present map[string]json.RawMessage
	if err := json.Unmarshal(data, &present); err != nil {
		return err
	}
	for key := range present {
		switch key {
		case "mode", "language", "persist", "revision":
		default:
			return fmt.Errorf("json: unknown field %q", key)
		}
	}
	type transcriptAlias TranscriptSpec
	var decoded transcriptAlias
	if err := decodeStrictBlock(data, &decoded); err != nil {
		return err
	}
	*t = TranscriptSpec(decoded)
	_, t.persistSet = present["persist"]
	return nil
}

// SubtitlesSpec compiles a deterministic .ass from the canonical
// transcript timing — never re-runs speech recognition for subtitles.
type SubtitlesSpec struct {
	Enabled bool   `json:"enabled,omitempty"`
	Mode    string `json:"mode,omitempty"` // default burn
	StyleID string `json:"style_id,omitempty"`
	// Style is the canonical visual override block (color, size, shadow,
	// transition). It is the kernel/script SSOT definition — this boundary
	// projects it verbatim, never re-defines it.
	Style *scriptpkg.VideoVisualStyleSpec `json:"style,omitempty"`

	present map[string]bool
}

func (s *SubtitlesSpec) UnmarshalJSON(data []byte) error {
	present, err := strictObjectKeys(data, "enabled", "mode", "style_id", "style")
	if err != nil {
		return err
	}
	type subtitlesAlias SubtitlesSpec
	var decoded subtitlesAlias
	if err := decodeStrictBlock(data, &decoded); err != nil {
		return err
	}
	*s = SubtitlesSpec(decoded)
	s.present = present
	return nil
}

// Effect and grid shapes are kernel-owned so generation ingress and clip.render
// share the same wire contract and validator.
type ClipEffectSpec = scriptpkg.VideoClipEffectSpec
type ClipGridSpec = scriptpkg.VideoClipGridSpec

// OutputSpec pins the VeloxEditing-compatible output contract. The
// precise codec/pixel/timebase values are owned by the contract
// (follow-up step); the request only selects it + resolution/fps.
type OutputSpec struct {
	Contract string `json:"contract,omitempty"` // default VELOX_ASSEMBLY_READY_V1
	Width    int    `json:"width,omitempty"`    // default 1920 (YouTube horizontal)
	Height   int    `json:"height,omitempty"`   // default 1080 (YouTube horizontal)
	FPSNum   int    `json:"fps_num,omitempty"`  // default 24
	FPSDen   int    `json:"fps_den,omitempty"`  // default 1
	// ForegroundScalePercent scales the source over the canvas while keeping
	// the resolved background visible. Zero is accepted on the wire as the
	// contract default (100); Normalize promotes it to 100 so identity and the
	// sealed plan carry one value.
	ForegroundScalePercent int `json:"foreground_scale_percent,omitempty"`
	// SourceFrame is the optional card treatment of the rendered clip (border
	// frame behind the clip, drop shadow, clip radius, and/or perimeter stroke).
	// It is transported verbatim into the overlay contract; the renderer owns
	// the geometry.
	SourceFrame *PlanSourceFrame `json:"source_frame,omitempty"`
	// Effects applies native adjustment-layer filters to the complete composite.
	Effects []ClipEffectSpec `json:"effects,omitempty"`
	// Grid is a procedural full-canvas overlay, distinct from image filters.
	Grid *ClipGridSpec `json:"grid,omitempty"`
	// RequiredExtradataSHA256 pins the avcC (SPS/PPS) the episode assembly
	// requires. Empty keeps the renderer profile default lane.
	RequiredExtradataSHA256 string `json:"required_extradata_sha256,omitempty"`

	present map[string]bool
}

func (o *OutputSpec) UnmarshalJSON(data []byte) error {
	present, err := strictObjectKeys(data, "contract", "width", "height", "fps_num", "fps_den", "foreground_scale_percent", "source_frame", "effects", "grid", "required_extradata_sha256")
	if err != nil {
		return err
	}
	type outputAlias OutputSpec
	var decoded outputAlias
	if err := decodeStrictBlock(data, &decoded); err != nil {
		return err
	}
	*o = OutputSpec(decoded)
	o.present = present
	return nil
}

// AudioSpec selects the audio copy policy and, optionally, the sound effects
// mixed over the clip audio before the render. copy_if_compatible never
// re-encodes source audio that already satisfies the target contract; an SFX
// mix necessarily re-encodes the audio track once (video is copied).
type AudioSpec struct {
	Mode string `json:"mode,omitempty"` // default copy_if_compatible
	// SoundEffects is the ordered set of short foley cues mixed into the clip
	// audio. Each cue either names an indexed SFX asset or leaves asset_id
	// empty, in which case a deterministic pick from the indexed library is
	// used. Every cue is capped at 300ms.
	SoundEffects []SoundEffectSpec `json:"sound_effects,omitempty"`
}

// Bounds for clip sound effects. The 300ms ceiling is the same entrance-SFX
// cap the generation lane applies: a longer cue stops being punctuation and
// starts competing with the clip's own audio.
const (
	MaxClipSoundEffects        = 8
	MaxSoundEffectMS     int64 = 300
	DefaultSoundEffectMS       = 300
	MinSoundEffectGainDB       = -60.0
	MaxSoundEffectGainDB       = 0.0
)

// SoundEffectSpec is one foley cue. AssetID empty means "anything from the
// indexed library": Normalize resolves a deterministic pick from
// indexedSoundEffectPool so the same request always renders the same cue and
// the cache identity stays stable.
type SoundEffectSpec struct {
	// AssetID is an indexed sound_effect media asset. Empty selects a
	// deterministic random entry from the indexed library.
	AssetID string `json:"asset_id,omitempty"`
	// AtMS is the cue start on the clip timeline. Zero means the clip start.
	AtMS int64 `json:"at_ms,omitempty"`
	// DurationMS is the cue length. Zero means the 300ms default; values above
	// 300 are rejected, never clamped.
	DurationMS int64 `json:"duration_ms,omitempty"`
	// GainDB is the cue gain relative to full scale, in [-60,0]. Zero is unity.
	GainDB float64 `json:"gain_db,omitempty"`
	// Anchor selects the timeline origin AtMS is measured from:
	//   - "" / "clip_start": the clip timeline start (historical behaviour);
	//   - "light_leak_start": the first frame of the clip-opening light leak.
	// When a clip declares a light leak and the cue has no explicit anchor and
	// at_ms == 0, the cue anchors automatically to the light leak start so the
	// foley lands on the transition instead of being buried at the clip head.
	Anchor string `json:"anchor,omitempty"`
}

// Sound effect timeline anchors.
const (
	SoundEffectAnchorClipStart      = "clip_start"
	SoundEffectAnchorLightLeakStart = "light_leak_start"
)

// DestinationSpec routes the validated artifacts on Drive.
type DestinationSpec struct {
	DriveFolderID string `json:"drive_folder_id,omitempty"` // default DefaultDriveRootFolderID
	// SubfolderName is the optional human-readable leaf folder the clip is
	// published into, created/reused under DriveFolderID by the worker via
	// the canonical DestinationFolderResolver (never by the publisher). All
	// clips of one script/batch carry the SAME subfolder_name (e.g. the
	// script title), so each job resolves create-or-reuse and they converge
	// on a single shared Drive folder: ROOT/<SafeName(SubfolderName)>/
	// <clip>.mp4. Empty = publish directly into DriveFolderID (legacy
	// pre-resolved leaf behaviour).
	SubfolderName string `json:"subfolder_name,omitempty"`
	// Drive selects the delivery policy for THIS request, independently of the
	// deployment-wide mode:
	//   - "" / "optional": deliver through the configured mode (object_store
	//     only, or object_store + asynchronous Drive) without failing the
	//     render if Drive is unavailable;
	//   - "none": object store only, no Drive intent at all;
	//   - "required": the certified artifact MUST be committed with a Drive
	//     delivery intent; a deployment without Drive wiring rejects the
	//     request at the edge instead of silently downgrading.
	// An upload failure never triggers a rerender: the outbox retries the
	// certified artifact.
	Drive string `json:"drive,omitempty"`
}

// ExecutionSpec selects the render execution policy. It never names a
// backend: PipelineGen describes WHAT to render and RenderingGen decides HOW
// (asset resolution, semantic plan lowering, backend selection, Chronon
// execution).
type ExecutionSpec struct {
	// RequireGPU fails the render unless the artifact reports a GPU backend.
	// The worker enforces it via RenderBackend.IsGPUBackend (Chronon is the
	// only render backend and is GPU-native), so a request demanding GPU is
	// never satisfied by a non-GPU artifact. Default false skips the extra
	// assertion without weakening the unconditional Chronon-only gate.
	RequireGPU bool `json:"require_gpu,omitempty"`
	// RequireZeroCopy demands a device-local video path. It is UNSATISFIABLE
	// by construction: after the PATH B CUDA hybrid removal no backend
	// certifies video_zero_copy. RenderRequest.Validate therefore rejects a
	// request that sets it at the EDGE — 400 INVALID_PAYLOAD (typed
	// ErrInvalidRequest) before any enqueue, and typed ErrInvalidJobPayload on
	// a payload replay — never a silent downgrade and never a GPU render that
	// can only fail.
	RequireZeroCopy bool `json:"require_zero_copy,omitempty"`
	// Force bypasses the deterministic render cache and the destination-
	// independent reuse for THIS submission: a new child job is enqueued and a
	// fresh artifact is rendered even when an identical certified one exists.
	// It is a cache-bypass control, not render identity: it is deliberately
	// absent from the fingerprint (two submissions of the same pixels remain
	// one identity), and the job result records force_render=true so the
	// bypass is auditable instead of invisible.
	Force bool `json:"force,omitempty"`
}

// OverlayRefSpec carries the artifact lineage of the overlay the final video
// composites: the overlay.render queue job id, the frozen OverlayPlan
// fingerprint, the item render key, the source video asset the overlay
// was rendered over, and the declared compositing window (start_us/end_us)
// on the final timeline. It is the join that proves "this final video
// contains THAT overlay" — the final video asset record carries the same
// identity the OverlayPlan / EditingOverlaySpan declared, never a re-derived
// reference.
//
// Omitted (nil) means the final video carries no entity overlay (a plain
// subtitles/watermark clip). When present, every field is required: a
// partial lineage is fail-closed, never a half-proven composition.
type OverlayRefSpec struct {
	// RenderJobID is the overlay.render queue job id that produced the
	// composited overlay artifact.
	RenderJobID string `json:"render_job_id"`
	// PlanFingerprint is the frozen OverlayPlan fingerprint the render was
	// validated against (plan fingerprint == result fingerprint).
	PlanFingerprint string `json:"plan_fingerprint"`
	// RenderKey is the content-addressed render key of the plan item.
	RenderKey string `json:"render_key"`
	// SourceVideoAssetID is the video asset the overlay is composited over
	// (the OverlayPlan's VideoID).
	SourceVideoAssetID string `json:"source_video_asset_id"`
	// StartUS is the declared compositing window start on the final video
	// timeline (integer microseconds, the EditingOverlaySpan.StartUS the
	// request was built from).
	StartUS int64 `json:"start_us"`
	// EndUS is the declared compositing window end on the final video
	// timeline (integer microseconds, the EditingOverlaySpan.EndUS).
	EndUS int64 `json:"end_us"`
}

// TrimSpec selects one window of the source BEFORE the render. Video, audio,
// subtitles and every timeline field are expressed on the TRIMMED timeline:
// the cut is applied first, so a 10-second window always yields a 10-second
// clip regardless of the source duration.
//
// The window is resolved during preparation (ticket 04). Subtitles are
// intersected with the window and rebased to zero; overlay/SFX windows are
// declared on the resulting timeline; light_leak stays anchored to the new
// clip tail.
type TrimSpec struct {
	StartMS int64 `json:"start_ms"`
	EndMS   int64 `json:"end_ms"`
}

// DurationMS is the requested window length.
func (t *TrimSpec) DurationMS() int64 {
	if t == nil || t.EndMS <= t.StartMS {
		return 0
	}
	return t.EndMS - t.StartMS
}

// decodeStrictBlock re-establishes DisallowUnknownFields INSIDE a block with a
// custom unmarshaler. The outer decoder cannot reach through it, so without
// this a typo in a nested object (source_frame, style…) would be silently
// ignored and the block defaults applied.
func decodeStrictBlock(data []byte, out any) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	return decoder.Decode(out)
}

// strictObjectKeys enforces the unknown-field gate inside a nested block that
// owns a custom UnmarshalJSON, and records which keys the document carried.
func strictObjectKeys(data []byte, allowed ...string) (map[string]bool, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, err
	}
	allowedSet := make(map[string]bool, len(allowed))
	for _, key := range allowed {
		allowedSet[key] = true
	}
	present := make(map[string]bool, len(raw))
	for key := range raw {
		if !allowedSet[key] {
			return nil, fmt.Errorf("json: unknown field %q", key)
		}
		present[key] = true
	}
	return present, nil
}
