package audio

import (
	"fmt"
	"math"
	"os"
	"strings"
	"time"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	audiocontract "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contracts/audio"
	scenetimeline "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/timeline"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
)

// The AAC encoder may pad the final m4a by up to a frame or two (~40ms)
// beyond the canonical timeline without violating the contract. Both
// ValidateFinalAudioReference (the final-audio reference check) and
// ValidateMasterAudioInvariants (the master invariant) consume the single
// tolerance owned by the audio package, which mirrors the Rust
// render_audio_probe window (0.040s). The copy-only mux keeps its own wider
// window because it compares the frame-aligned video container against the
// audio master.
func ValidateFinalAudioReference(ref contract.FinalAudioReference, plan audio.CompiledAudioPlan) error {
	if err := plan.Validate(); err != nil {
		return err
	}
	if ref.AudioContractVersion != audio.AudioContractVersion || ref.AudioPlanVersion != plan.Version || ref.PlanSHA256 != plan.PlanSHA256 || ref.FinalAudioSHA256 == "" || ref.Path == "" || !ref.FinalMix || !ref.CopyEligible || ref.Bitrate <= 0 || ref.SizeBytes <= 0 || ref.StartPTS < 0 || ref.DurationMS <= 0 || math.Abs(float64(ref.DurationMS-(plan.DurationUS/1000))) > float64(audio.FinalAudioDurationToleranceUS)/1000 {
		return fmt.Errorf("final audio reference does not satisfy canonical contract")
	}
	output := plan.Output
	if ref.Codec != output.Codec || ref.Profile != output.Profile || ref.SampleRate != output.SampleRate || ref.Channels != output.Channels || ref.ChannelLayout != output.ChannelLayout {
		return fmt.Errorf("final audio reference profile is incompatible")
	}
	return nil
}

// ValidateMasterAudioInvariants turns the audio-only master invariants into
// automatic cert-time assertions (never manual checks):
//
//  1. scene contiguity + SUM(scene durations) == CanonicalTimeline.duration_us
//     (scene[0] starts at 0 and scene[i+1] starts where scene[i] ends —
//     enforced by CanonicalTimeline.Validate and re-asserted here);
//
//  2. the compiled plan shares one duration with the canonical timeline;
//
//  3. SUM(voiceover timeline durations) == CanonicalTimeline.duration_us for a
//     narration-driven master: when the plan carries no clip-audio track, the
//     voiceover track (VO + explicit silence) must tile the timeline exactly —
//     contiguous events starting at the origin and ending at the timeline
//     duration, with no gaps;
//
//  4. abs(final_audio.duration_us - CanonicalTimeline.duration_us) <=
//     FinalAudioDurationToleranceUS.
func ValidateMasterAudioInvariants(timeline audio.CanonicalTimeline, plan audio.CompiledAudioPlan, finalAudio contract.FinalAudioReference) error {
	if err := timeline.Validate(); err != nil {
		return fmt.Errorf("master audio invariant: %w", err)
	}
	if err := plan.Validate(); err != nil {
		return fmt.Errorf("master audio invariant: %w", err)
	}
	if plan.DurationUS != timeline.DurationUS {
		return fmt.Errorf("master audio invariant: plan duration %dus != canonical timeline %dus", plan.DurationUS, timeline.DurationUS)
	}
	if err := validateNarrationTimelineTiling(plan, timeline.DurationUS); err != nil {
		return err
	}
	finalUS := finalAudio.DurationUS
	if finalUS <= 0 {
		finalUS = finalAudio.DurationMS * 1000
	}
	delta := finalUS - timeline.DurationUS
	if delta < 0 {
		delta = -delta
	}
	if delta > audio.FinalAudioDurationToleranceUS {
		return fmt.Errorf("master audio invariant: final_audio=%dus diverges from CanonicalTimeline=%dus by %dus (tolerance %dus)", finalUS, timeline.DurationUS, delta, audio.FinalAudioDurationToleranceUS)
	}
	return nil
}

// validateNarrationTimelineTiling enforces, for a narration-driven master
// (a plan with no clip-audio track), that the voiceover track tiles the
// canonical timeline: contiguous VO/silence events from the origin to the
// timeline end. For a pure narration master (no silence either) this is
// exactly SUM(voiceover timeline durations) == CanonicalTimeline.duration_us.
// Clip-driven masters are exempt: the clip track owns part of the coverage.
func validateNarrationTimelineTiling(plan audio.CompiledAudioPlan, durationUS int64) error {
	for _, track := range plan.Tracks {
		if track.Role == audio.TrackClipAudio && len(track.Events) > 0 {
			return nil
		}
	}
	var firstStartUS int64 = -1
	var prevEndUS int64 = -1
	var voEvents, silenceEvents int
	contiguous := true
	for _, track := range plan.Tracks {
		if track.Role != audio.TrackVoiceover {
			continue
		}
		for _, event := range track.Events {
			switch event.Type {
			case audio.EventVoiceover:
				voEvents++
			case audio.EventSilence:
				silenceEvents++
			}
			if firstStartUS < 0 {
				firstStartUS = event.TimelineStartUS
			}
			if prevEndUS >= 0 && event.TimelineStartUS != prevEndUS {
				contiguous = false
			}
			prevEndUS = event.TimelineStartUS + event.DurationUS
		}
	}
	if voEvents+silenceEvents == 0 {
		return fmt.Errorf("master audio invariant: narration-driven master has no voiceover track")
	}
	if firstStartUS != 0 {
		return fmt.Errorf("master audio invariant: voiceover track starts at %dus, want 0", firstStartUS)
	}
	if !contiguous {
		return fmt.Errorf("master audio invariant: voiceover track has gaps")
	}
	if prevEndUS != durationUS {
		return fmt.Errorf("master audio invariant: voiceover track ends at %dus != CanonicalTimeline %dus", prevEndUS, durationUS)
	}
	return nil
}

// ValidateVoiceoverSourceDurations enforces the cert-time invariant
// "M4A probe duration == VO source_duration_us": every voiceover event in the
// canonical audio plan must record a source_duration_us equal to the certified
// probe duration of its scene voiceover (seconds rounded to microseconds),
// unless the certified file is longer than the scene window — the event is then
// legitimately clamped to the window, mirroring CompileCanonicalAudioPlan.
//
// Scenes whose voiceover reference carries no certified probe stay lenient
// (the plan falls back to the scene window at compile time). The check runs at
// certification, where the probe is guaranteed known, so it can only fire when
// the plan's recorded source_duration_us drifted from what the compiler must
// have derived for that scene.
func ValidateVoiceoverSourceDurations(result contract.GenerateResult, language contract.Language, timeline audio.CanonicalTimeline, plan audio.CompiledAudioPlan) error {
	if len(result.Scenes) != len(timeline.Segments) {
		return fmt.Errorf("voiceover source-duration certification: scene/timeline count mismatch (%d != %d)", len(result.Scenes), len(timeline.Segments))
	}
	windowByAsset := make(map[string]int64, len(result.Scenes))
	probeByAsset := make(map[string]int64, len(result.Scenes))
	for i, scene := range result.Scenes {
		ref, ok := scene.Voiceover[language]
		if !ok || strings.TrimSpace(ref.ID) == "" {
			continue
		}
		windowByAsset[ref.ID] = timeline.Segments[i].DurationUS
		if ref.Duration > 0 {
			probeByAsset[ref.ID] = int64(math.Round(ref.Duration * 1_000_000))
		}
	}
	for _, track := range plan.Tracks {
		for _, event := range track.Events {
			if event.Type != audio.EventVoiceover {
				continue
			}
			window, ok := windowByAsset[event.AssetID]
			if !ok {
				return fmt.Errorf("voiceover source-duration certification: plan event %s references unknown voiceover asset %q", event.EventID, event.AssetID)
			}
			probe, probed := probeByAsset[event.AssetID]
			if !probed {
				continue // lenient: no certified probe, window fallback is allowed
			}
			allowed := window
			if probe > 0 && probe < allowed {
				allowed = probe
			}
			if event.SourceDurationUS != allowed {
				return fmt.Errorf("voiceover source-duration certification: asset %s records source_duration_us=%d but the certified probe is %d within a %d window", event.AssetID, event.SourceDurationUS, probe, window)
			}
		}
	}
	return nil
}

// ValidateVoiceoverSourceIdentity certifies that every TTS event in the sealed
// plan names the same request fingerprint and bytes as its scene reference,
// and that the renderer's resolved asset table points at those exact bytes.
// The fingerprint and SHA are part of AudioIntent/AudioEvent, so changing TTS
// bytes changes the plan hash and cannot hit a stale final-audio cache entry
// even when a producer reuses an asset ID.
func ValidateVoiceoverSourceIdentity(result contract.GenerateResult, language contract.Language, plan audio.CompiledAudioPlan, assets audio.ResolvedAudioAssets) error {
	refs := make(map[string]contract.AudioReference)
	for _, scene := range result.Scenes {
		ref, ok := scene.Voiceover[language]
		if !ok || strings.TrimSpace(ref.ID) == "" {
			continue
		}
		if prior, exists := refs[ref.ID]; exists && (prior.SynthesisFingerprint != ref.SynthesisFingerprint || prior.ArtifactSHA256 != ref.ArtifactSHA256 || prior.FilePath != ref.FilePath) {
			return fmt.Errorf("voiceover source identity: asset %q has conflicting scene references", ref.ID)
		}
		refs[ref.ID] = ref
	}
	paths := make(map[string]string, len(assets))
	for _, asset := range assets {
		paths[asset.AssetID] = asset.Path
	}
	for _, track := range plan.Tracks {
		for _, event := range track.Events {
			if event.Type != audio.EventVoiceover {
				continue
			}
			ref, ok := refs[event.AssetID]
			if !ok {
				return fmt.Errorf("voiceover source identity: plan event %s references unknown asset %q", event.EventID, event.AssetID)
			}
			if strings.TrimSpace(ref.SynthesisFingerprint) == "" || strings.TrimSpace(ref.ArtifactSHA256) == "" || strings.TrimSpace(ref.FilePath) == "" {
				return fmt.Errorf("voiceover source identity: asset %q lacks fingerprint, SHA-256, or local path", event.AssetID)
			}
			if event.VoiceoverSynthesisFingerprint != ref.SynthesisFingerprint || event.VoiceoverArtifactSHA256 != ref.ArtifactSHA256 {
				return fmt.Errorf("voiceover source identity: plan event %s identity differs from scene asset %q", event.EventID, event.AssetID)
			}
			resolvedPath, ok := paths[event.AssetID]
			if !ok || resolvedPath != ref.FilePath {
				return fmt.Errorf("voiceover source identity: plan asset %q resolves to %q, want scene path %q", event.AssetID, resolvedPath, ref.FilePath)
			}
			if _, err := os.Stat(ref.FilePath); err != nil {
				return fmt.Errorf("voiceover source identity: asset %q path is unavailable: %w", event.AssetID, err)
			}
			actualSHA, _, err := digest.SHA256File(ref.FilePath)
			if err != nil {
				return fmt.Errorf("voiceover source identity: hash asset %q: %w", event.AssetID, err)
			}
			if actualSHA != ref.ArtifactSHA256 {
				return fmt.Errorf("voiceover source identity: asset %q SHA-256 changed after synthesis", event.AssetID)
			}
		}
	}
	return nil
}

// ValidateChunkedVoiceovers enforces the one-to-one scene/language mapping
// required by CHUNKED_VOICEOVER. It is intentionally independent of the
// renderer so an invalid payload cannot reach the remote Velox compute.
func ValidateChunkedVoiceovers(result contract.GenerateResult) error {
	return ValidateChunkedVoiceoversForLanguages(result, nil)
}

// ValidateChunkedVoiceoversForLanguages enforces a one-to-one scene/language
// mapping for the requested TTS languages. A nil language list preserves the
// legacy contract and requires audio for every populated scene text track.
// An explicit list lets a multilingual script retain translated text and NLP
// without requiring an audio asset for every translation.
func ValidateChunkedVoiceoversForLanguages(result contract.GenerateResult, languages []contract.Language) error {
	if len(result.Scenes) == 0 {
		return fmt.Errorf("chunked voiceover requires scenes")
	}
	requested := make(map[contract.Language]struct{}, len(languages))
	for _, language := range languages {
		if strings.TrimSpace(string(language)) != "" {
			requested[language] = struct{}{}
		}
	}
	seenScenes := make(map[string]struct{}, len(result.Scenes))
	seenAssets := make(map[string]string)
	for i, scene := range result.Scenes {
		if scene.Index != i || strings.TrimSpace(scene.ID) == "" {
			return fmt.Errorf("scene %d has invalid index or id", i)
		}
		if _, ok := seenScenes[scene.ID]; ok {
			return fmt.Errorf("duplicate scene id %q", scene.ID)
		}
		seenScenes[scene.ID] = struct{}{}
		// Protected fixed-media scenes are exempt from the one-to-one mapping
		// AND act as a reverse firewall: their display text is never
		// synthesized, so a generated voiceover binding on them is a contract
		// violation, not a lenient skip.
		if scene.ExecutionMode.IsFixedMedia() {
			if len(scene.Voiceover) != 0 {
				return fmt.Errorf("scene %s is fixed_media and must not carry generated voiceover", scene.ID)
			}
			continue
		}
		for lang, text := range scene.Text {
			if languages != nil {
				if _, ok := requested[lang]; !ok {
					continue
				}
			}
			if strings.TrimSpace(text) == "" {
				continue
			}
			ref, ok := scene.Voiceover[lang]
			if !ok || strings.TrimSpace(ref.ID) == "" || strings.TrimSpace(ref.FilePath) == "" {
				return fmt.Errorf("scene %s language %s has no voiceover asset", scene.ID, lang)
			}
			if previous, ok := seenAssets[ref.ID]; ok {
				return fmt.Errorf("voiceover asset %q is mapped more than once (%s and %s)", ref.ID, previous, scene.ID)
			}
			seenAssets[ref.ID] = scene.ID
		}
		for lang, ref := range scene.Voiceover {
			if strings.TrimSpace(ref.ID) == "" || strings.TrimSpace(ref.FilePath) == "" {
				return fmt.Errorf("scene %s language %s has an invalid voiceover asset", scene.ID, lang)
			}
			if text, ok := scene.Text[lang]; !ok || strings.TrimSpace(text) == "" {
				return fmt.Errorf("scene %s has an extra voiceover mapping for %s", scene.ID, lang)
			}
		}
	}
	return nil
}

// AudioCompileTimings captures the per-stage wall-clock of the combined-audio
// compilation: timeline build, clip/voiceover audio asset preparation, and
// final audio plan compile. It feeds the durable AudioPipelineMetrics fields.
// AudioCompileTimings is the canonical compile-timing contract.
type AudioCompileTimings = audiocontract.CompileTimings

// CompileCanonicalAudioPlan is the timing-insensitive spelling of
// CompileCanonicalAudioPlanWithTimings, retained for existing callers.
func CompileCanonicalAudioPlan(result contract.GenerateResult, language contract.Language, profile audio.CanonicalAudioProfile) (audio.CanonicalTimeline, audio.CompiledAudioPlan, audio.ResolvedAudioAssets, error) {
	timeline, plan, assets, _, err := CompileCanonicalAudioPlanWithTimings(result, language, profile)
	return timeline, plan, assets, err
}

// CompileCanonicalAudioPlanWithTimings is the sole timing compiler for the
// durable generation workflow. It returns the same artifacts as
// CompileCanonicalAudioPlan plus per-stage timings for the runner.
func CompileCanonicalAudioPlanWithTimings(result contract.GenerateResult, language contract.Language, profile audio.CanonicalAudioProfile) (audio.CanonicalTimeline, audio.CompiledAudioPlan, audio.ResolvedAudioAssets, AudioCompileTimings, error) {
	return compileCanonicalAudioPlanWithTimings(result, language, profile, true)
}

// CompileCanonicalAudioPlanAudioOnly builds the VO-governed canonical scene
// timeline for runs without a video render. The original clip audio is NOT
// dropped: it is clamped to the VO-governed scene window and mixed underneath
// the narration (VOICEOVER_DUCKED_CLIP), so the audio-only master carries the
// same audible clip + ducking contract as the video-bound master. Only the
// video/source windows are excluded, so a long evidence clip never stretches
// a VO-governed scene.
func CompileCanonicalAudioPlanAudioOnly(result contract.GenerateResult, language contract.Language, profile audio.CanonicalAudioProfile) (audio.CanonicalTimeline, audio.CompiledAudioPlan, audio.ResolvedAudioAssets, AudioCompileTimings, error) {
	return CompileCanonicalAudioPlanAudioOnlyWithMixPolicy(result, language, profile, audio.MixVoiceoverWithDuckedClip)
}

// CompileCanonicalAudioPlanAudioOnlyWithMixPolicy builds the VO-governed
// canonical audio timeline using the request's explicit mix policy. In
// VOICEOVER_ONLY ordinary clip audio is removed before asset resolution;
// protected and stock original audio remain and must have local bytes.
func CompileCanonicalAudioPlanAudioOnlyWithMixPolicy(result contract.GenerateResult, language contract.Language, profile audio.CanonicalAudioProfile, policy audio.AudioMixPolicy) (audio.CanonicalTimeline, audio.CompiledAudioPlan, audio.ResolvedAudioAssets, AudioCompileTimings, error) {
	return compileCanonicalAudioPlanWithTimingsAndPolicy(result, language, profile, false, policy)
}

func compileCanonicalAudioPlanWithTimings(result contract.GenerateResult, language contract.Language, profile audio.CanonicalAudioProfile, includeClipAudio bool) (audio.CanonicalTimeline, audio.CompiledAudioPlan, audio.ResolvedAudioAssets, AudioCompileTimings, error) {
	return compileCanonicalAudioPlanWithTimingsAndPolicy(result, language, profile, includeClipAudio, audio.MixVoiceoverWithDuckedClip)
}

func compileCanonicalAudioPlanWithTimingsAndPolicy(result contract.GenerateResult, language contract.Language, profile audio.CanonicalAudioProfile, includeClipAudio bool, policy audio.AudioMixPolicy) (audio.CanonicalTimeline, audio.CompiledAudioPlan, audio.ResolvedAudioAssets, AudioCompileTimings, error) {
	// Gate 2 (#123): reject an original-clip window beyond the certified decoded
	// samples BEFORE the plan is compiled or any render is submitted. The
	// receipt is bound to the frozen window plan and its certificate digest.
	if _, err := ValidateFixedAudioCertificates(result, true); err != nil {
		return audio.CanonicalTimeline{}, audio.CompiledAudioPlan{}, nil, AudioCompileTimings{}, err
	}
	timeline, assets, timings, err := BuildCanonicalTimelineAndPrimaryAssetsWithMixPolicy(result, language, includeClipAudio, policy)
	if err != nil {
		return audio.CanonicalTimeline{}, audio.CompiledAudioPlan{}, nil, timings, err
	}
	planStarted := time.Now()
	plan, err := audio.CompileWithMixPolicy(timeline, profile, policy)
	timings.AudioPlanCompileMS = time.Since(planStarted).Milliseconds()
	if err != nil {
		return audio.CanonicalTimeline{}, audio.CompiledAudioPlan{}, nil, timings, err
	}
	return timeline, plan, assets, timings, nil
}

// BuildCanonicalTimelineAndPrimaryAssets builds the VO-governed canonical
// timeline and resolves the primary (voiceover + original clip) assets. It
// is shared by the legacy CompileWithMixPolicy path and the audio-intent
// path: the intent pipeline (BGM/SFX layers + automation) is layered onto
// exactly this timeline, never a second, divergent one.
func BuildCanonicalTimelineAndPrimaryAssets(result contract.GenerateResult, language contract.Language, includeClipAudio bool) (audio.CanonicalTimeline, audio.ResolvedAudioAssets, AudioCompileTimings, error) {
	return BuildCanonicalTimelineAndPrimaryAssetsWithMixPolicy(result, language, includeClipAudio, audio.MixVoiceoverWithDuckedClip)
}

// BuildCanonicalTimelineAndPrimaryAssetsWithMixPolicy removes clip intents
// that the selected policy will discard before resolving their assets. This
// keeps asset requirements in lockstep with the compiled mix: VOICEOVER_ONLY
// still resolves protected/stock original tracks, but never asks for ordinary
// clip audio that cannot appear in the resulting plan.
func BuildCanonicalTimelineAndPrimaryAssetsWithMixPolicy(result contract.GenerateResult, language contract.Language, includeClipAudio bool, policy audio.AudioMixPolicy) (audio.CanonicalTimeline, audio.ResolvedAudioAssets, AudioCompileTimings, error) {
	var timings AudioCompileTimings
	if len(result.Scenes) == 0 {
		return audio.CanonicalTimeline{}, nil, timings, fmt.Errorf("canonical timeline requires scenes")
	}
	if policy.Normalize() == audio.MixVoiceoverOnly {
		result.Scenes = append([]contract.Scene(nil), result.Scenes...)
		for i := range result.Scenes {
			scene := &result.Scenes[i]
			kept := make([]audio.AudioIntent, 0, len(scene.AudioIntents))
			for _, intent := range scene.AudioIntents {
				if intent.Mode == audio.AudioClip && !intent.ProtectedOriginalAudio && !intent.StockOriginalAudio {
					continue
				}
				kept = append(kept, intent)
			}
			scene.AudioIntents = kept
			if scene.Audio.Mode == audio.AudioClip && !scene.Audio.ProtectedOriginalAudio && !scene.Audio.StockOriginalAudio {
				scene.Audio = audio.AudioIntent{Mode: audio.AudioSilence}
				if len(kept) > 0 {
					scene.Audio = kept[0]
				}
			}
		}
	}
	resolved, err := ResolvedScenesFor(result, language, includeClipAudio)
	if err != nil {
		return audio.CanonicalTimeline{}, nil, timings, err
	}
	if !includeClipAudio {
		// Audio-only keeps clip bindings as evidence metadata but removes
		// their video/source windows from the audio timeline, so a long
		// evidence clip never stretches a VO-governed scene. The original
		// clip audio is retained and clamped to the VO-governed scene window:
		// the audio-only master mixes it underneath the narration with the
		// same ducked-clip policy as the video-bound master.
		for i := range resolved {
			resolved[i].Video = audio.VideoSegment{}
			resolved[i].VideoSegments = nil
			for j := range resolved[i].AudioIntents {
				intent := &resolved[i].AudioIntents[j]
				if intent.Mode != audio.AudioClip {
					continue
				}
				// Scene duration is VO-governed in audio-only: never place
				// more clip audio than the scene window and never read more
				// source than we place.
				if intent.TimelineDurationUS == 0 || intent.TimelineDurationUS > resolved[i].DurationUS {
					intent.TimelineDurationUS = resolved[i].DurationUS
				}
				if intent.SourceDurationUS > intent.TimelineDurationUS {
					intent.SourceDurationUS = intent.TimelineDurationUS
				}
			}
		}
	}
	timelineStarted := time.Now()
	timeline, err := CompileResolvedSceneTimeline(resolved)
	timings.TimelineCompileMS = time.Since(timelineStarted).Milliseconds()
	if err != nil {
		return audio.CanonicalTimeline{}, nil, timings, err
	}
	assets := make(audio.ResolvedAudioAssets, 0, len(result.Scenes)*2)
	seen := make(map[string]struct{})
	addAsset := func(id, path string) error {
		if strings.TrimSpace(id) == "" || strings.TrimSpace(path) == "" {
			return fmt.Errorf("audio asset requires id and path")
		}
		if _, ok := seen[id]; ok {
			return nil
		}
		seen[id] = struct{}{}
		assets = append(assets, audio.ResolvedAudioAsset{AssetID: id, Path: path})
		return nil
	}
	prepareStarted := time.Now()
	for i, scene := range result.Scenes {
		intents := timeline.Segments[i].EffectiveAudioIntents()
		if policy.Normalize() == audio.MixVoiceoverOnly {
			kept := intents[:0]
			for _, intent := range intents {
				if intent.Mode == audio.AudioClip && !intent.ProtectedOriginalAudio && !intent.StockOriginalAudio {
					continue
				}
				kept = append(kept, intent)
			}
			intents = kept
		}
		// A pure-text scene can receive its voiceover after the initial scene
		// projection has been built. In that case ResolveScenes correctly
		// defaults the segment to SILENCE, but the generated TTS reference is
		// still the authoritative audio for the scene. Promote it here so the
		// compiler carries the asset into the audio plan instead of producing an
		// empty audio_assets list.
		if scene.Clip == nil && !scene.ExecutionMode.IsFixedMedia() {
			hasVoiceoverIntent := false
			for _, intent := range intents {
				if intent.Mode == audio.AudioVoiceover {
					hasVoiceoverIntent = true
					break
				}
			}
			if !hasVoiceoverIntent {
				if ref, ok := scene.Voiceover[language]; ok && strings.TrimSpace(ref.ID) != "" {
					intents = []audio.AudioIntent{{Mode: audio.AudioVoiceover, VoiceoverAssetID: ref.ID,
						VoiceoverSynthesisFingerprint: ref.SynthesisFingerprint, VoiceoverArtifactSHA256: ref.ArtifactSHA256}}
				}
			}
		}
		// COMBINED_TIMELINE scenes carry both original clip audio and the
		// generated voiceover. Merge them only after the voiceover asset has
		// been resolved; the canonical segment remains the single timing SSOT.
		if !scene.ExecutionMode.IsFixedMedia() && scene.Clip != nil && scene.Audio.Mode == audio.AudioClip {
			hasVoiceoverIntent := false
			for _, intent := range intents {
				if intent.Mode == audio.AudioVoiceover {
					hasVoiceoverIntent = true
					break
				}
			}
			if !hasVoiceoverIntent {
				if ref, ok := scene.Voiceover[language]; ok && ref.ID != "" {
					intents = append(intents, audio.AudioIntent{Mode: audio.AudioVoiceover, VoiceoverAssetID: ref.ID,
						VoiceoverSynthesisFingerprint: ref.SynthesisFingerprint, VoiceoverArtifactSHA256: ref.ArtifactSHA256})
				}
			}
		}
		for j := range intents {
			intent := &intents[j]
			if intent.Mode == audio.AudioVoiceover {
				ref, ok := scene.Voiceover[language]
				if !ok || strings.TrimSpace(ref.ID) == "" || strings.TrimSpace(ref.FilePath) == "" {
					return audio.CanonicalTimeline{}, nil, timings, fmt.Errorf("scene %s voiceover asset is missing", scene.ID)
				}
				intent.VoiceoverAssetID = ref.ID
				intent.VoiceoverSynthesisFingerprint = ref.SynthesisFingerprint
				intent.VoiceoverArtifactSHA256 = ref.ArtifactSHA256
				// The scene duration is the canonical placement window, but
				// the source range must use the actual certified TTS duration.
				// Asking the executor for the whole scene window can exceed a
				// perfectly valid, shorter voiceover file (especially for the
				// deliberately brief intro).
				sourceDurationUS := int64(math.Round(ref.Duration * 1_000_000))
				if sourceDurationUS <= 0 || sourceDurationUS > timeline.Segments[i].DurationUS {
					sourceDurationUS = timeline.Segments[i].DurationUS
				}
				intent.SourceInUS = 0
				intent.SourceDurationUS = sourceDurationUS
				// The voiceover placement on the timeline must be explicit:
				// it starts at the scene origin and occupies the full scene
				// window, while source_duration_us keeps the actual certified
				// TTS file length (which may be shorter than the window).
				intent.TimelineOffsetUS = 0
				intent.TimelineDurationUS = timeline.Segments[i].DurationUS
				if err := addAsset(ref.ID, ref.FilePath); err != nil {
					return audio.CanonicalTimeline{}, nil, timings, err
				}
			}
			if intent.Mode == audio.AudioClip {
				clipPath := ""
				// When ResolveScenes has already sealed the result, the
				// authoritative clip paths live in the resolved projection. The
				// original Scene may only contain the semantic binding, so do not
				// lose the materialized local path here.
				if i < len(resolved) {
					clipPath = resolved[i].ClipAudioPaths[intent.ClipAssetID]
				}
				clips := scene.Clips
				if len(clips) == 0 && scene.Clip != nil {
					clips = []*contract.ClipReference{scene.Clip}
				}
				for _, clip := range clips {
					if clip != nil && clip.ID == intent.ClipAssetID {
						if strings.TrimSpace(clip.AudioPath) != "" {
							clipPath = clip.AudioPath
						}
						if strings.TrimSpace(clipPath) == "" {
							clipPath = clip.Path
						}
						break
					}
				}
				if strings.TrimSpace(intent.ClipAssetID) == "" || strings.TrimSpace(clipPath) == "" {
					return audio.CanonicalTimeline{}, nil, timings, fmt.Errorf("scene %s clip audio asset is missing", scene.ID)
				}
				if err := addAsset(intent.ClipAssetID, clipPath); err != nil {
					return audio.CanonicalTimeline{}, nil, timings, err
				}
			}
		}
		timeline.Segments[i].AudioIntents = intents
		if len(intents) > 0 {
			timeline.Segments[i].Audio = intents[0]
		}
	}
	timings.ClipAudioPrepareMS = time.Since(prepareStarted).Milliseconds()
	if err := timeline.Validate(); err != nil {
		return audio.CanonicalTimeline{}, nil, timings, err
	}
	return timeline, assets, timings, nil
}

// CompileCanonicalTimeline is the visual-side timing compiler. It calls the
// same scene timeline builder used by audio so source and destination timing
// cannot diverge.
func CompileCanonicalTimeline(result contract.GenerateResult) (audio.CanonicalTimeline, error) {
	if len(result.Scenes) == 0 {
		return audio.CanonicalTimeline{}, fmt.Errorf("canonical timeline requires scenes")
	}
	resolved, err := ResolvedScenesFor(result, "it", false)
	if err != nil {
		return audio.CanonicalTimeline{}, err
	}
	return CompileResolvedSceneTimeline(resolved)
}

func ResolvedScenesFor(result contract.GenerateResult, language contract.Language, clipBound bool) ([]contract.ResolvedScene, error) {
	if len(result.ResolvedScenes) > 0 {
		return append([]contract.ResolvedScene(nil), result.ResolvedScenes...), nil
	}
	return scenetimeline.ResolveScenes(result.Scenes, language, result.AudioMode, clipBound)
}

// OverlayResolvedScenesFor resolves a translated overlay on that language's
// own voiceover durations. The durable ResolvedScenes projection belongs to
// the source master and cannot be reused for longer or shorter translations.
func OverlayResolvedScenesFor(result contract.GenerateResult, language contract.Language) ([]contract.ResolvedScene, error) {
	if result.SourceLanguage == "" || language == result.SourceLanguage {
		return ResolvedScenesFor(result, language, false)
	}
	scenes := append([]contract.Scene(nil), result.Scenes...)
	clipBound := false
	for i := range scenes {
		scene := &scenes[i]
		if len(scene.Clips) > 0 || scene.Clip != nil {
			clipBound = true
		}
		if _, hasVoiceover := scene.Voiceover[language]; hasVoiceover && !scene.ExecutionMode.IsFixedMedia() {
			// Voiceover duration is the translated scene's certified extent.
			// Clearing the source-projected duration lets the canonical resolver
			// use that audio while retaining max(video,audio) for clip scenes.
			scene.DurationMS = 0
			scene.DurationUS = 0
		}
	}
	return scenetimeline.ResolveScenes(scenes, language, result.AudioMode, clipBound)
}

func CompileResolvedSceneTimeline(scenes []contract.ResolvedScene) (audio.CanonicalTimeline, error) {
	timeline := audio.CanonicalTimeline{Version: audio.TimelineVersion}
	var startUS int64
	for i, scene := range scenes {
		if scene.Index != i || strings.TrimSpace(scene.ID) == "" {
			return audio.CanonicalTimeline{}, fmt.Errorf("scene %d has no canonical index/duration", i)
		}
		durationUS := scene.DurationUS
		if durationUS <= 0 {
			return audio.CanonicalTimeline{}, fmt.Errorf("scene %s has no canonical duration", scene.ID)
		}
		intents := scene.AudioIntents
		videos := scenetimeline.FreezeTailedVideoSegments(scene, durationUS)
		segment := audio.TimelineSegment{
			ID:              scene.ID,
			Index:           i,
			TimelineStartUS: startUS,
			DurationUS:      durationUS,
			FixedMedia:      scene.FixedMedia,
			Video:           scene.Video,
			VideoSegments:   videos,
			AudioIntents:    intents,
		}
		if len(intents) > 0 {
			segment.Audio = intents[0]
		}
		timeline.Segments = append(timeline.Segments, segment)

		if startUS > math.MaxInt64-durationUS {
			return audio.CanonicalTimeline{}, fmt.Errorf("scene %s timeline duration overflows", scene.ID)
		}
		startUS += durationUS
	}
	timeline.DurationUS = startUS
	if err := timeline.Validate(); err != nil {
		return audio.CanonicalTimeline{}, err
	}
	return timeline, nil
}
