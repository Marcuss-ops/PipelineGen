// Package audio owns the canonical, implementation-independent audio timeline
// contract. It deliberately contains no FFmpeg, filesystem, or transport code.
//
// Internal timing is exclusively integer microseconds. Millisecond fields are
// accepted only by the legacy wire DTO and normalized at the boundary.
package audio

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/audio"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
	kernelmedia "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
)

const (
	TimelineVersion        = "canonical-timeline.v2"
	AudioPlanVersion       = "compiled-audio-plan.v2"
	LegacyAudioPlanVersion = "compiled-audio-plan.v1"

	// FinalAudioAsset remains a separately versioned artifact contract; the
	// timeline migration does not invalidate certified media metadata.
	AudioContractVersion = "canonical-audio.v1"
)

type AudioSegmentMode string

const (
	AudioVoiceover AudioSegmentMode = "VOICEOVER"
	AudioClip      AudioSegmentMode = "CLIP_AUDIO"
	AudioSilence   AudioSegmentMode = "SILENCE"
)

type VideoSegment struct {
	AssetID            string `json:"asset_id,omitempty"`
	SourceInUS         int64  `json:"source_in_us,omitempty"`
	SourceDurationUS   int64  `json:"source_duration_us,omitempty"`
	TimelineOffsetUS   int64  `json:"timeline_offset_us,omitempty"`
	TimelineDurationUS int64  `json:"timeline_duration_us,omitempty"`
	// Freeze marks a synthetic tail that holds the clip's last frame for
	// TimelineDurationUS (a scene whose narration outlasts its clip). Its
	// SourceInUS is the exclusive source end of the preceding real segment;
	// SourceDurationUS is 0 and ignored.
	Freeze bool `json:"freeze,omitempty"`
}

type AudioIntent struct {
	Mode             AudioSegmentMode `json:"mode"`
	VoiceoverAssetID string           `json:"voiceover_asset_id,omitempty"`
	// VoiceoverSynthesisFingerprint and VoiceoverArtifactSHA256 bind the
	// canonical plan (and therefore final-audio cache key) to the exact TTS
	// request profile and source bytes. Asset IDs alone are not immutable.
	VoiceoverSynthesisFingerprint string `json:"voiceover_synthesis_fingerprint,omitempty"`
	VoiceoverArtifactSHA256       string `json:"voiceover_artifact_sha256,omitempty"`
	ClipAssetID                   string `json:"clip_asset_id,omitempty"`
	SourceInUS                    int64  `json:"source_in_us,omitempty"`
	SourceDurationUS              int64  `json:"source_duration_us,omitempty"`
	// TimelineOffsetUS is serialized without omitempty: a voiceover at the
	// scene origin must still carry timeline_offset_us=0 explicitly, so the
	// canonical timeline JSON never silently drops the placement decision.
	TimelineOffsetUS   int64 `json:"timeline_offset_us"`
	TimelineDurationUS int64 `json:"timeline_duration_us,omitempty"`
	UseOriginalAudio   bool  `json:"use_original_audio,omitempty"`
	// ProtectedOriginalAudio marks fixed_media audio whose original clip
	// stream is authoritative and must survive every global mix policy.
	ProtectedOriginalAudio bool `json:"protected_original_audio,omitempty"`
	// StockOriginalAudio marks an original clip-audio intent the caller
	// explicitly asked to hear at full volume while the clip is used as stock
	// (payload stock_clip_ids). Unlike ProtectedOriginalAudio it is NOT the
	// fixed-media firewall: the scene keeps its generated voiceover and
	// BGM/SFX keep covering the scene window, while the event itself is never
	// removed by a global VOICEOVER_ONLY policy and never ducked.
	StockOriginalAudio bool    `json:"stock_original_audio,omitempty"`
	GainDB             float64 `json:"gain_db,omitempty"`
}

type AudioTrackRole string

const (
	TrackVoiceover AudioTrackRole = "VOICEOVER"
	TrackClipAudio AudioTrackRole = "CLIP_AUDIO"
	TrackBGM       AudioTrackRole = "BGM"
	TrackSFX       AudioTrackRole = "SFX"
)

type TimelineSegment struct {
	ID              string `json:"id"`
	Index           int    `json:"index"`
	TimelineStartUS int64  `json:"timeline_start_us"`
	DurationUS      int64  `json:"duration_us"`
	// FixedMedia marks an authoritative protected intro/outro span. The
	// renderer must preserve its declared clip order/source windows; its
	// corresponding audio intents must be protected original clip streams.
	FixedMedia    bool           `json:"fixed_media,omitempty"`
	Video         VideoSegment   `json:"video"`
	VideoSegments []VideoSegment `json:"video_segments,omitempty"`
	// Audio is retained for v1 compatibility. New plans use AudioIntents.
	Audio        AudioIntent   `json:"audio"`
	AudioIntents []AudioIntent `json:"audio_intents,omitempty"`
}

// EffectiveVideoSegments preserves the legacy Video alias while exposing all
// visual clips owned by one editorial scene.
func (s TimelineSegment) EffectiveVideoSegments() []VideoSegment {
	if len(s.VideoSegments) > 0 {
		return append([]VideoSegment(nil), s.VideoSegments...)
	}
	if s.Video.AssetID == "" {
		return nil
	}
	video := s.Video
	if video.TimelineDurationUS == 0 {
		video.TimelineDurationUS = s.DurationUS
	}
	return []VideoSegment{video}
}

func (s TimelineSegment) EffectiveAudioIntents() []AudioIntent {
	if len(s.AudioIntents) > 0 {
		return append([]AudioIntent(nil), s.AudioIntents...)
	}
	if s.Audio.Mode == "" {
		return []AudioIntent{{Mode: AudioSilence}}
	}
	return []AudioIntent{s.Audio}
}

type CanonicalTimeline struct {
	Version    string            `json:"version"`
	DurationUS int64             `json:"duration_us"`
	Segments   []TimelineSegment `json:"segments"`
}

// UnmarshalJSON prevents internal consumers from silently accepting legacy
// millisecond fields by unmarshalling directly into the canonical type. Legacy
// wire payloads must use NormalizeTimelineJSON at the boundary.
func (t *CanonicalTimeline) UnmarshalJSON(data []byte) error {
	if t == nil {
		return fmt.Errorf("cannot unmarshal canonical timeline into nil receiver")
	}
	if hasLegacyTimelineFields(data) {
		return fmt.Errorf("canonical timeline accepts only microsecond fields; use NormalizeTimelineJSON for legacy input")
	}
	type canonicalTimeline CanonicalTimeline
	var decoded canonicalTimeline
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	*t = CanonicalTimeline(decoded)
	return nil
}

type AudioEventType string

const (
	EventVoiceover AudioEventType = "VOICEOVER"
	EventClip      AudioEventType = "CLIP_AUDIO"
	EventSilence   AudioEventType = "SILENCE"
	EventBGM       AudioEventType = "BGM"
	EventSFX       AudioEventType = "SFX"
)

type AudioEvent struct {
	EventID string         `json:"event_id"`
	Type    AudioEventType `json:"type"`
	AssetID string         `json:"asset_id,omitempty"`
	// These fields preserve the exact TTS source identity in the sealed
	// audio plan so two artifacts with a reused asset ID cannot share a cache
	// entry or be mistaken for the same voiceover.
	VoiceoverSynthesisFingerprint string `json:"voiceover_synthesis_fingerprint,omitempty"`
	VoiceoverArtifactSHA256       string `json:"voiceover_artifact_sha256,omitempty"`
	TimelineStartUS               int64  `json:"timeline_start_us"`
	DurationUS                    int64  `json:"duration_us"`
	SourceInUS                    int64  `json:"source_in_us,omitempty"`
	SourceDurationUS              int64  `json:"source_duration_us,omitempty"`
	UseOriginalAudio              bool   `json:"use_original_audio,omitempty"`
	// ProtectedOriginalAudio is copied from the fixed_media scene contract;
	// it prevents VO-only removal and clip ducking from mutating the span.
	ProtectedOriginalAudio bool `json:"protected_original_audio,omitempty"`
	// StockOriginalAudio is copied from the used-as-stock clip contract; it
	// prevents VO-only removal and clip ducking from mutating the span while
	// the scene keeps its voiceover and BGM/SFX coverage.
	StockOriginalAudio bool    `json:"stock_original_audio,omitempty"`
	GainDB             float64 `json:"gain_db,omitempty"`
}

type AudioLayer struct {
	AssetID         string `json:"asset_id"`
	TimelineStartUS int64  `json:"timeline_start_us"`
	DurationUS      int64  `json:"duration_us"`
	// SourceInUS trims the source inside the layer event (SFX with
	// source_in_ms). Zero means the source plays from its start. BGM loop
	// events always restart from 0.
	SourceInUS int64   `json:"source_in_us,omitempty"`
	GainDB     float64 `json:"gain_db,omitempty"`
	// FadeOutUS adds a release ramp to a one-shot layer (SFX). Zero keeps
	// the historical hard stop; the compiler emits canonical automation.
	FadeOutUS int64 `json:"fade_out_us,omitempty"`
}

// ResolvedBGM is one fully resolved background-music layer: an absolute
// timeline window (start + duration, integer microseconds) that the layer
// must cover. The window comes from the caller's start_ms/end intent
// resolved against the canonical timeline; the loop expander turns it
// into deterministic events. DurationUS == 0 means "no window" and is
// rejected by the expander.
type ResolvedBGM struct {
	AssetID         string  `json:"asset_id"`
	TimelineStartUS int64   `json:"timeline_start_us"`
	DurationUS      int64   `json:"duration_us"`
	Loop            bool    `json:"loop,omitempty"`
	GainDB          float64 `json:"gain_db,omitempty"`
	// FadeInUS ramps the layer from silence to GainDB at the window start;
	// FadeOutUS ramps it back to silence at the window end. Zero means no
	// fade. The automation compiler turns these into canonical
	// AudioAutomation entries so the master never cuts the music brutally
	// at the window/video end.
	FadeInUS  int64 `json:"fade_in_us,omitempty"`
	FadeOutUS int64 `json:"fade_out_us,omitempty"`
	// DuckUnderVoiceover lowers the layer while the voiceover speaks:
	// during each speech window overlapping this layer, the automation
	// compiler emits one AudioAutomation entry on the "bgm" track
	// (triggered by "voiceover") targeting DuckGainDB with the given ramps.
	// Zero DuckGainDB / DuckAttackUS / DuckReleaseUS mean "use the plan
	// defaults" (-30 dB, 120 ms, 350 ms) when ducking is enabled.
	DuckUnderVoiceover bool    `json:"duck_under_voiceover,omitempty"`
	DuckGainDB         float64 `json:"duck_gain_db,omitempty"`
	DuckAttackUS       int64   `json:"duck_attack_us,omitempty"`
	DuckReleaseUS      int64   `json:"duck_release_us,omitempty"`
}

// ResolvedSFX is one fully resolved sound-effect placement: an absolute
// timeline start plus optional source trim, in integer microseconds. It is
// the canonical fact the intent resolver produces — scene-relative
// commands (scene_id + anchor + offset_ms) are already collapsed to
// absolute offsets BEFORE the compiled plan — and the layer resolver
// feeds into CompileWithLayers. DurationUS == 0 means "play the whole
// source" (the asset probe supplies the real length at layer compile).
type ResolvedSFX struct {
	AssetID         string  `json:"asset_id"`
	TimelineStartUS int64   `json:"timeline_start_us"`
	SourceInUS      int64   `json:"source_in_us,omitempty"`
	DurationUS      int64   `json:"duration_us,omitempty"`
	GainDB          float64 `json:"gain_db,omitempty"`
	FadeOutUS       int64   `json:"fade_out_us,omitempty"`
}

type AudioAutomation struct {
	TargetTrackID  string `json:"target_track_id"`
	TriggerTrackID string `json:"trigger_track_id,omitempty"`
	// TargetLayer is read only for legacy v1 checkpoints. New v2 plans must
	// use TargetTrackID.
	TargetLayer string  `json:"target_layer,omitempty"`
	StartUS     int64   `json:"start_us"`
	EndUS       int64   `json:"end_us"`
	GainDB      float64 `json:"gain_db"`
	AttackUS    int64   `json:"attack_us"`
	ReleaseUS   int64   `json:"release_us"`
}

type AudioTrack struct {
	TrackID       string         `json:"track_id"`
	Role          AudioTrackRole `json:"role"`
	OverlapPolicy string         `json:"overlap_policy,omitempty"`
	Events        []AudioEvent   `json:"events"`
}

type AudioOutputContract struct {
	Codec         string `json:"codec"`
	Profile       string `json:"profile"`
	SampleRate    int    `json:"sample_rate"`
	Channels      int    `json:"channels"`
	ChannelLayout string `json:"channel_layout"`
	Bitrate       string `json:"bitrate"`
}

type CanonicalAudioProfile struct {
	Codec         string
	Profile       string
	SampleRate    int
	Channels      int
	ChannelLayout string
	Bitrate       string
}

// DefaultAudioProfile projects the audio portion of the canonical assembly
// V2 contract. The media contract remains the single owner of codec, sample
// rate, channel layout, and bitrate values.
func DefaultAudioProfile() CanonicalAudioProfile {
	contract := kernelmedia.DefaultAssemblyMediaContractV2()
	return CanonicalAudioProfile{
		Codec:         contract.AudioCodec,
		Profile:       contract.AudioProfile,
		SampleRate:    contract.AudioSampleRate,
		Channels:      contract.AudioChannels,
		ChannelLayout: contract.AudioChannelLayout,
		Bitrate:       contract.AudioBitrate,
	}
}

func (p CanonicalAudioProfile) Output() AudioOutputContract {
	if p == (CanonicalAudioProfile{}) {
		p = DefaultAudioProfile()
	}
	profile := strings.TrimSpace(p.Profile)
	if strings.EqualFold(profile, "aac_low") {
		profile = "LC"
	}
	return AudioOutputContract{Codec: strings.ToLower(strings.TrimSpace(p.Codec)), Profile: profile, SampleRate: p.SampleRate, Channels: p.Channels, ChannelLayout: strings.ToLower(strings.TrimSpace(p.ChannelLayout)), Bitrate: strings.TrimSpace(p.Bitrate)}
}

type CompiledAudioPlan struct {
	Version         string `json:"audio_plan_version"`
	TimelineVersion string `json:"timeline_version"`
	DurationUS      int64  `json:"duration_us"`
	// MasterDurationUS is the duration the mixer pads the mastered file to
	// (the frame-aligned video duration). It must be >= DurationUS. Zero means
	// "use DurationUS" (audio-only runs, where there is no video to cover).
	MasterDurationUS int64               `json:"master_duration_us,omitempty"`
	Events           []AudioEvent        `json:"primary_events,omitempty"`
	Tracks           []AudioTrack        `json:"tracks,omitempty"`
	BackgroundMusic  []AudioLayer        `json:"background_music,omitempty"`
	SFX              []AudioLayer        `json:"sfx,omitempty"`
	Automation       []AudioAutomation   `json:"automation,omitempty"`
	Output           AudioOutputContract `json:"canonical_audio_profile"`
	// MixPolicy records the editorial mix decision applied by the compiler
	// (VOICEOVER_ONLY vs VOICEOVER_DUCKED_CLIP). Empty means no policy was
	// applied (legacy full-volume overlap). It is part of the plan hash.
	MixPolicy  audio.AudioMixPolicy `json:"mix_policy,omitempty"`
	PlanSHA256 string               `json:"audio_plan_sha256"`
}

type ResolvedAudioAsset struct {
	AssetID string `json:"asset_id"`
	Path    string `json:"path"`
	// DurationUS is the certified source duration in microseconds (from
	// the asset registry probe). Zero means unknown — the loop expander
	// fails closed on unknown BGM durations.
	DurationUS int64 `json:"duration_us,omitempty"`
	// VideoDurationUS is the containing clip's measured video/container
	// duration when this asset is a video with embedded audio. It differs from
	// DurationUS when the audio stream ends before the last video frame.
	VideoDurationUS int64 `json:"video_duration_us,omitempty"`
}

type ResolvedAudioAssets []ResolvedAudioAsset

var (
	ErrInvalidTimeline  = errors.New("invalid canonical timeline")
	ErrInvalidAudioPlan = errors.New("invalid compiled audio plan")
)

func hasFixedMediaAudioPolicy(intents []AudioIntent, durationUS int64) bool {
	if hasProtectedOriginalAudio(intents) {
		return true
	}
	for _, intent := range intents {
		if intent.Mode == AudioSilence && intent.TimelineOffsetUS == 0 && intent.TimelineDurationUS == durationUS &&
			intent.SourceDurationUS == 0 && intent.ClipAssetID == "" && !intent.UseOriginalAudio && !intent.ProtectedOriginalAudio {
			return true
		}
	}
	return false
}

func (t CanonicalTimeline) Validate() error {
	if t.Version != TimelineVersion || t.DurationUS <= 0 || len(t.Segments) == 0 {
		return fmt.Errorf("%w: version or duration", ErrInvalidTimeline)
	}
	var end int64
	for i, s := range t.Segments {
		if s.Index != i || strings.TrimSpace(s.ID) == "" || s.DurationUS <= 0 || s.TimelineStartUS != end {
			return fmt.Errorf("%w: segment %d is not contiguous", ErrInvalidTimeline, i)
		}
		if end > math.MaxInt64-s.DurationUS {
			return fmt.Errorf("%w: segment %d duration overflows", ErrInvalidTimeline, i)
		}
		end += s.DurationUS
		videos := s.EffectiveVideoSegments()
		var videoEnd int64
		for _, video := range videos {
			if video.AssetID == "" || video.TimelineOffsetUS < 0 || video.TimelineDurationUS <= 0 || video.TimelineOffsetUS != videoEnd || video.TimelineDurationUS > s.DurationUS-video.TimelineOffsetUS {
				return fmt.Errorf("%w: segment %d video source range", ErrInvalidTimeline, i)
			}
			if !video.Freeze && (video.SourceInUS < 0 || video.SourceDurationUS <= 0) {
				return fmt.Errorf("%w: segment %d video source range", ErrInvalidTimeline, i)
			}
			videoEnd += video.TimelineDurationUS
		}
		if len(videos) > 0 && videoEnd != s.DurationUS {
			return fmt.Errorf("%w: segment %d video does not cover scene duration", ErrInvalidTimeline, i)
		}
		intents := s.EffectiveAudioIntents()
		if s.FixedMedia && !hasFixedMediaAudioPolicy(intents, s.DurationUS) {
			return fmt.Errorf("%w: segment %d fixed media lacks a valid original-audio or silence policy", ErrInvalidTimeline, i)
		}
		for _, intent := range intents {
			if intent.SourceInUS < 0 || intent.SourceDurationUS < 0 || intent.TimelineOffsetUS < 0 || intent.TimelineOffsetUS > s.DurationUS || intent.TimelineDurationUS < 0 || intent.TimelineDurationUS > s.DurationUS-intent.TimelineOffsetUS || (intent.Mode == AudioClip && intent.SourceDurationUS <= 0) {
				return fmt.Errorf("%w: segment %d audio source range", ErrInvalidTimeline, i)
			}
			if intent.ProtectedOriginalAudio && (intent.Mode != AudioClip || !intent.UseOriginalAudio || intent.ClipAssetID == "") {
				return fmt.Errorf("%w: segment %d protected audio must be an original clip stream", ErrInvalidTimeline, i)
			}
			if intent.StockOriginalAudio && (intent.Mode != AudioClip || !intent.UseOriginalAudio || intent.ClipAssetID == "") {
				return fmt.Errorf("%w: segment %d stock audio must be an original clip stream", ErrInvalidTimeline, i)
			}
			switch intent.Mode {
			case AudioVoiceover, AudioClip, AudioSilence:
			default:
				return fmt.Errorf("%w: segment %d audio mode", ErrInvalidTimeline, i)
			}
		}
	}
	if end != t.DurationUS {
		return fmt.Errorf("%w: duration %d does not equal segment end %d", ErrInvalidTimeline, t.DurationUS, end)
	}
	return nil
}

func (p *CompiledAudioPlan) Validate() error {
	if p == nil || (p.Version != AudioPlanVersion && p.Version != LegacyAudioPlanVersion) || p.TimelineVersion != TimelineVersion || p.DurationUS < 0 {
		return fmt.Errorf("%w: version or duration", ErrInvalidAudioPlan)
	}
	if p.MasterDurationUS < 0 || (p.MasterDurationUS > 0 && p.MasterDurationUS < p.DurationUS) {
		return fmt.Errorf("%w: master duration must be zero or >= duration_us", ErrInvalidAudioPlan)
	}
	if p.Output != (AudioOutputContract{}) && (p.Output.Codec == "" || p.Output.SampleRate <= 0 || p.Output.Channels <= 0 || p.Output.ChannelLayout == "") {
		return fmt.Errorf("%w: incomplete output contract", ErrInvalidAudioPlan)
	}
	if p.Version == AudioPlanVersion {
		if len(p.Tracks) == 0 {
			return fmt.Errorf("%w: v2 requires tracks", ErrInvalidAudioPlan)
		}
		if len(p.Events) > 0 || len(p.BackgroundMusic) > 0 || len(p.SFX) > 0 {
			return fmt.Errorf("%w: v2 cannot contain legacy primary/layer fields", ErrInvalidAudioPlan)
		}
		seenTracks := map[string]struct{}{}
		seenEvents := map[string]struct{}{}
		for _, track := range p.Tracks {
			if track.TrackID == "" || (track.Role != TrackVoiceover && track.Role != TrackClipAudio && track.Role != TrackBGM && track.Role != TrackSFX) {
				return fmt.Errorf("%w: invalid audio track", ErrInvalidAudioPlan)
			}
			if _, ok := seenTracks[track.TrackID]; ok {
				return fmt.Errorf("%w: duplicate audio track %s", ErrInvalidAudioPlan, track.TrackID)
			}
			seenTracks[track.TrackID] = struct{}{}
			var previousEnd int64 = -1
			for _, event := range track.Events {
				if strings.TrimSpace(event.EventID) == "" {
					return fmt.Errorf("%w: event id is required", ErrInvalidAudioPlan)
				}
				if _, ok := seenEvents[event.EventID]; ok {
					return fmt.Errorf("%w: duplicate event id %s", ErrInvalidAudioPlan, event.EventID)
				}
				seenEvents[event.EventID] = struct{}{}
				if event.TimelineStartUS < 0 || event.DurationUS <= 0 || event.TimelineStartUS > math.MaxInt64-event.DurationUS || event.TimelineStartUS+event.DurationUS > p.DurationUS {
					return fmt.Errorf("%w: track %s event range", ErrInvalidAudioPlan, track.TrackID)
				}
				if (track.Role == TrackVoiceover || track.Role == TrackClipAudio) && previousEnd >= 0 && event.TimelineStartUS < previousEnd {
					return fmt.Errorf("%w: overlapping events on exclusive track %s", ErrInvalidAudioPlan, track.TrackID)
				}
				previousEnd = event.TimelineStartUS + event.DurationUS
				if err := validateEvent(event, track.Role); err != nil {
					return err
				}
			}
		}
		return p.validateAutomation()
	}
	var previous int64
	for i, e := range p.Events {
		if e.TimelineStartUS != previous || e.TimelineStartUS < 0 || e.DurationUS <= 0 || e.TimelineStartUS > math.MaxInt64-e.DurationUS || e.TimelineStartUS+e.DurationUS > p.DurationUS {
			return fmt.Errorf("%w: event %d range", ErrInvalidAudioPlan, i)
		}
		previous = e.TimelineStartUS + e.DurationUS
		if err := validateEvent(e, ""); err != nil {
			return err
		}
	}
	if previous != p.DurationUS {
		return fmt.Errorf("%w: duration does not equal event end", ErrInvalidAudioPlan)
	}
	return p.validateLayersAndAutomation()
}

func validateEvent(e AudioEvent, role AudioTrackRole) error {
	if e.Type != EventVoiceover && e.Type != EventClip && e.Type != EventSilence && e.Type != EventBGM && e.Type != EventSFX {
		return fmt.Errorf("%w: event type", ErrInvalidAudioPlan)
	}
	if e.Type != EventSilence && strings.TrimSpace(e.AssetID) == "" {
		return fmt.Errorf("%w: event asset", ErrInvalidAudioPlan)
	}
	if e.Type == EventClip && (!e.UseOriginalAudio || e.SourceDurationUS <= 0) {
		return fmt.Errorf("%w: clip audio requires original source range", ErrInvalidAudioPlan)
	}
	if e.ProtectedOriginalAudio && (e.Type != EventClip || !e.UseOriginalAudio) {
		return fmt.Errorf("%w: protected audio must be an original clip event", ErrInvalidAudioPlan)
	}
	if e.StockOriginalAudio && (e.Type != EventClip || !e.UseOriginalAudio) {
		return fmt.Errorf("%w: stock audio must be an original clip event", ErrInvalidAudioPlan)
	}
	if role == TrackVoiceover && e.Type != EventVoiceover && e.Type != EventSilence {
		return fmt.Errorf("%w: voiceover track contains %s", ErrInvalidAudioPlan, e.Type)
	}
	if role == TrackClipAudio && e.Type != EventClip {
		return fmt.Errorf("%w: clip track contains %s", ErrInvalidAudioPlan, e.Type)
	}
	if role == TrackBGM && e.Type != EventBGM {
		return fmt.Errorf("%w: BGM track contains %s", ErrInvalidAudioPlan, e.Type)
	}
	if role == TrackSFX && e.Type != EventSFX {
		return fmt.Errorf("%w: SFX track contains %s", ErrInvalidAudioPlan, e.Type)
	}
	return nil
}

func (p *CompiledAudioPlan) validateLayersAndAutomation() error {
	for _, layer := range append(append([]AudioLayer{}, p.BackgroundMusic...), p.SFX...) {
		if strings.TrimSpace(layer.AssetID) == "" || layer.TimelineStartUS < 0 || layer.DurationUS <= 0 || layer.TimelineStartUS > math.MaxInt64-layer.DurationUS || layer.TimelineStartUS+layer.DurationUS > p.DurationUS {
			return fmt.Errorf("%w: layer range or asset", ErrInvalidAudioPlan)
		}
	}
	return p.validateAutomation()
}

func (p *CompiledAudioPlan) validateAutomation() error {
	for _, automation := range p.Automation {
		if p.Version == AudioPlanVersion && strings.TrimSpace(automation.TargetTrackID) == "" || p.Version != AudioPlanVersion && strings.TrimSpace(automation.TargetTrackID) == "" && strings.TrimSpace(automation.TargetLayer) == "" || automation.StartUS < 0 || automation.EndUS <= automation.StartUS || automation.EndUS > p.DurationUS || automation.AttackUS < 0 || automation.ReleaseUS < 0 {
			return fmt.Errorf("%w: automation range", ErrInvalidAudioPlan)
		}
	}
	return nil
}

func (p CompiledAudioPlan) Hash() (string, error) {
	copyPlan := p
	copyPlan.PlanSHA256 = ""
	if err := copyPlan.Validate(); err != nil {
		return "", err
	}
	b, err := json.Marshal(copyPlan)
	if err != nil {
		return "", fmt.Errorf("hash audio plan: %w", err)
	}
	sum := digest.SHA256Bytes(b)
	return sum, nil
}

func (p *CompiledAudioPlan) Seal() error {
	h, err := p.Hash()
	if err != nil {
		return err
	}
	p.PlanSHA256 = h
	return nil
}

func (t CanonicalTimeline) Hash() (string, error) {
	if err := t.Validate(); err != nil {
		return "", err
	}
	b, err := json.Marshal(t)
	if err != nil {
		return "", fmt.Errorf("hash canonical timeline: %w", err)
	}
	sum := digest.SHA256Bytes(b)
	return sum, nil
}
