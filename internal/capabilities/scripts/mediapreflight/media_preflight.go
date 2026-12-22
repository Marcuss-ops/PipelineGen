// Package scriptgeneration — media_preflight.go implements the fail-fast
// Media Requirement Preflight. The runner executes it SYNCHRONOUSLY after
// normalization and BEFORE the first LLM call: fixed intro/outro assets,
// original clip audio streams, BGM/SFX assets, Drive folders, and watermark
// assets are all verified before Gemma, translation, or TTS spend work. It
// is deliberately NOT parallel with Gemma — a preflight failure aborts the
// run before generation starts, so no LLM/TTS work is wasted on a run that
// would fail at audio compile anyway (e.g. missing clip audio for
// VOICEOVER_DUCKED_CLIP).
//
// The preflight runs EVERY check concurrently and collects ALL failures,
// so the operator sees the complete picture in one run instead of
// failing → fixing → failing → fixing across N retries.
//
// godlike/07 NO-FAKE-AVAILABILITY: every check is fail-closed. An
// unavailable resolver (nil port) for a required check is itself a
// preflight failure.
package mediapreflight

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	capabilityaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/audio"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/duration"
	scriptrunner "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/runner"
	mediadomain "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

var ErrMediaPreflight = scriptrunner.ErrMediaPreflight

type MediaPreflightError = scriptrunner.MediaPreflightError
type PreflightResult = scriptrunner.PreflightResult
type PreflightFailure = scriptrunner.PreflightFailure
type VidRushProviderAvailabilityPreflight = scriptrunner.VidRushProviderAvailabilityPreflight

// ────────────────────────────────────────────────────────────────────────
// MediaPreflight — ports
// ────────────────────────────────────────────────────────────────────────

// ClipPreflighter verifies a clip ID is reachable (fast probe).
type ClipPreflighter interface {
	ProbeClip(ctx context.Context, clipID string) error
}

type clipPreflightCoder interface {
	PreflightCode() string
}

// ClipSubtitleProber verifies that a clip can produce timed subtitles in the
// requested language before any generation work is spent. A missing track or a
// low-confidence, misdetected source language (short dialect clips are often
// labelled es/hr/bn) is a pre-generation failure, not a render-time surprise.
type ClipSubtitleProber interface {
	ProbeClipSubtitle(ctx context.Context, clipID, language string) error
}

// ClipWindowSubtitleProber is the window-aware extension of ClipSubtitleProber.
// A clip can have a READY, timed, authoritative transcript with real speech
// text and still be unusable for the window that will be rendered: the cues may
// all lie outside it. The render side has always applied this rule when it
// trims cues to the clip duration, and the preflight did not, so a narration
// beat over the tail of a long clip passed preflight and failed the render. The
// window is in CLIP-LOCAL milliseconds, the same timeline the persisted cues
// use (RebaseCuesForClip) and the same one MaxDurationMS bounds.
type ClipWindowSubtitleProber interface {
	ProbeClipSubtitleWindow(ctx context.Context, clipID, language string, sourceInMS, sourceOutMS int64) error
}

// ImageProviderHealthProbe verifies that at least one image-retrieval provider
// is healthy BEFORE the run spends generation work. The per-provider
// Diagnostics() surface (/api/system/doctor) already reported this state, but
// nothing consulted it at job start: a degraded provider was discovered only
// by burning a complete durable run. A probe failure is a media-preflight
// failure, so no LLM/TTS work is wasted on a run that cannot retrieve images.
type ImageProviderHealthProbe interface {
	ProbeImageProviderHealth(ctx context.Context) error
}

// VidRushProviderAvailabilityProbe verifies that a provider explicitly enabled
// by the media plan was actually registered in the composed materialization
// registry. This is a registration check, not a network health check.
type VidRushProviderAvailabilityProbe interface {
	ProbeVidRushProvider(ctx context.Context, provider string) error
}

// AudioDurationProber measures a local audio file's duration through the
// canonical media-probe port (rustexec.VideoProcessor.Probe). The preflight
// must never spawn ffprobe/ffmpeg directly: percheck_duration_probe_ssot
// forbids raw subprocesses outside internal/platform/media.
type AudioDurationProber interface {
	ProbeAudioDurationUS(ctx context.Context, path string) (int64, error)
}

// TranslationCapabilityProbe certifies that the requested language pair can
// actually be materialised before the GPU fan-out (VS-13). It must fail when
// the wired materializer is an unavailableTranslationPort.
type TranslationCapabilityProbe interface {
	ProbeTranslation(ctx context.Context, sourceLang, targetLang string) error
}

// FontCapabilityProbe certifies a declared font is installed in the renderer's
// font registry. A missing font is deterministic, not a transient provider issue.
type FontCapabilityProbe interface {
	ProbeFont(ctx context.Context, fontID string) error
}

// BackendCapabilityProbe certifies the requested output profile can be emitted
// by the configured Chronon backend before any clip is rendered.
type BackendCapabilityProbe interface {
	ProbeRenderBackend(ctx context.Context, profileID, backend string) error
}

// RemoteAssetAdmissionProbe verifies that an asset is registered in the Media
// SSOT and publishable under the run's policy (VS-15).
type RemoteAssetAdmissionProbe interface {
	ProbeRemoteAsset(ctx context.Context, assetID, sha256 string) error
}

type LanguagePair struct {
	Source, Target, ClipID string
}

type RemoteAssetRef struct {
	AssetID, SHA256 string
}

// WindowBudget is the pre-TTS physical coverage of a plan (VS-14).
// CertificateMS values must come from a DurationProbe, never from estimates.
type WindowBudget struct {
	CertifiedCoverageMS int64
	NarrationEstimateMS int64
	FixedSectionsMS     int64
	MinDurationMS       int64
	MaxDurationMS       int64
}

// MediaPreflightInput carries everything needed to verify media
// requirements for one run.
type FixedClipPreflight struct {
	ClipID      string
	SourceInMS  int64
	SourceOutMS int64
}

// FixedSectionPreflight describes one literal intro/outro contract before
// downstream generation begins. It lets the preflight reject malformed fixed
// media before the LLM is invoked, rather than discovering it during scene
// injection after generation.
type FixedSectionPreflight struct {
	Name     string
	ClipIDs  []string
	Playback scriptpkg.FixedPlaybackPolicy
}

type MediaPreflightInput struct {
	ClipIDs       []string
	FixedClips    []FixedClipPreflight
	FixedSections []FixedSectionPreflight
	ClipProber    ClipPreflighter
	// SubtitlesEnabled/SubtitleLanguages arm the timed-subtitle gate. A run
	// that does not burn subtitles leaves both empty and pays no extra probe.
	SubtitlesEnabled   bool
	SubtitleLanguages  []string
	ClipSubtitleProber ClipSubtitleProber
	ClipAudioSource    contract.ClipAudioAssetSource
	MixPolicy          capabilityaudio.AudioMixPolicy
	BGMIDs             []string
	SFXIDs             []string
	AudioAssetSource   contract.AudioAssetSource
	// AudioDurationProber certifies the local duration of an original audio
	// file when the resolver returned DurationUS=0. nil fails closed for that
	// window check.
	AudioDurationProber AudioDurationProber
	RenderEnabled       bool
	WatermarkAssetID    string
	WatermarkResolver   ClipPreflighter
	// BackgroundAssetID is probed only when background.mode=asset — the
	// materialized background layer is a render requirement like the
	// watermark, so a missing asset fails the run before any LLM/TTS work.
	BackgroundAssetID  string
	BackgroundResolver ClipPreflighter
	// ImageProviderHealth is optional: nil means the run does not depend on
	// internet image retrieval (clip-only / fixed-media runs) and no probe is
	// issued. A non-nil probe MUST pass for the preflight to succeed.
	ImageProviderHealth ImageProviderHealthProbe
	// VidRushProviderAvailability is required whenever a provider toggle is
	// enabled in MediaPlan. A missing probe is itself a fail-closed preflight
	// failure; disabled providers are never probed.
	MediaPlan                   mediadomain.MediaPlanSpec
	VidRushProviderAvailability VidRushProviderAvailabilityProbe
	// DurationEstimate is the ingress estimate of the final runtime. When it
	// carries min/max bounds it is a hard request contract: a plan outside the
	// declared 30-to-45-minute final-video range is rejected here,
	// before any LLM/TTS work.
	DurationEstimate *duration.DurationEstimate
	// VS-13/14/15 gates. All are fail-closed when the plan depends on them
	// and the corresponding probe is missing.
	TranslationProbe TranslationCapabilityProbe
	TranslationPairs []LanguagePair
	FontProbe        FontCapabilityProbe
	FontIDs          []string
	BackendProbe     BackendCapabilityProbe
	ProfileID        string
	RenderBackend    string
	RemoteAssetProbe RemoteAssetAdmissionProbe
	RemoteAssets     []RemoteAssetRef
	WindowBudget     *WindowBudget
}

// RunMediaPreflight executes all independent asset checks concurrently and
// returns every failure. Fixed-section contract validation is performed before
// probes so malformed fixed media fails closed at the pre-generation gate.
func RunMediaPreflight(ctx context.Context, in MediaPreflightInput) PreflightResult {
	started := time.Now()
	collector := &preflightCollector{}

	// Validate the fixed-media contract synchronously before any asset probe.
	// A malformed intro/outro is a hard request failure and must not reach the
	// LLM, translator, or TTS phases.
	for _, failure := range validateFixedSectionContracts(in.FixedSections) {
		collector.fail(failure)
	}

	// Provider registration checks are synchronous and run before the asset
	// fan-out, so appending their failures cannot race with concurrent probes.
	for _, failure := range RunVidRushProviderAvailabilityPreflight(ctx, in.MediaPlan, in.VidRushProviderAvailability).Failures {
		collector.fail(failure)
	}
	if failure := validateDurationEstimate(in.DurationEstimate); failure != nil {
		collector.fail(*failure)
	}
	if failure := validateWindowBudget(in.WindowBudget); failure != nil {
		collector.fail(*failure)
	}
	probeCapabilities(ctx, in, collector)
	probeRemoteAssets(ctx, in, collector)

	probeClipExistence(ctx, in, collector)
	probeClipSubtitles(ctx, in, collector)
	probeOriginalAudio(ctx, in, collector)

	// Resolve each canonical audio asset once. An effect may intentionally be
	// placed on many scenes, but concurrent materialization of the same Drive
	// asset races on the shared content-addressed `.part` file.
	probeResolvedAudioAssets(ctx, in, collector, audio.CanonicalAudioIDs(in.BGMIDs), "bgm", "BGM")
	probeResolvedAudioAssets(ctx, in, collector, audio.CanonicalAudioIDs(in.SFXIDs), "sfx", "SFX")

	probeRenderAsset(ctx, in, collector, "watermark", "watermark", in.WatermarkAssetID, in.WatermarkResolver)
	probeRenderAsset(ctx, in, collector, "background", "background", in.BackgroundAssetID, in.BackgroundResolver)

	// Run the foreign probe on the same concurrent fan-out as every other
	// check so a slow provider probe cannot serialise the preflight. Only a
	// probe error becomes a failure; one healthy provider is enough.
	if in.ImageProviderHealth != nil {
		collector.goRun(func() {
			if err := in.ImageProviderHealth.ProbeImageProviderHealth(ctx); err != nil {
				collector.fail(PreflightFailure{
					Category: "image_providers",
					Detail:   fmt.Sprintf("no usable image retrieval provider: %v", err),
				})
			}
		})
	}

	return PreflightResult{
		Failures: collector.wait(),
		WallMS:   time.Since(started).Milliseconds(),
	}
}

// validateWindowBudget rejects a plan whose physical coverage cannot hold the
// estimated narration. It runs before text/TTS/GPU work; the post-TTS check
// remains a second line of defence with the same arithmetic.
func validateWindowBudget(b *WindowBudget) *PreflightFailure {
	if b == nil {
		return nil
	}
	available := b.CertifiedCoverageMS - b.FixedSectionsMS
	required := b.NarrationEstimateMS + b.FixedSectionsMS
	if available <= 0 || required > b.CertifiedCoverageMS {
		return &PreflightFailure{Category: "window_budget_shortfall",
			Detail: fmt.Sprintf("certified physical coverage %dms cannot hold %dms of narration + %dms of fixed sections",
				b.CertifiedCoverageMS, b.NarrationEstimateMS, b.FixedSectionsMS)}
	}
	if b.MinDurationMS > 0 && b.CertifiedCoverageMS < b.MinDurationMS {
		return &PreflightFailure{Category: "window_budget_shortfall",
			Detail: fmt.Sprintf("certified coverage %dms below minimum duration %dms", b.CertifiedCoverageMS, b.MinDurationMS)}
	}
	if b.MaxDurationMS > 0 && b.CertifiedCoverageMS > b.MaxDurationMS {
		return &PreflightFailure{Category: "window_budget_shortfall",
			Detail: fmt.Sprintf("certified coverage %dms above maximum duration %dms", b.CertifiedCoverageMS, b.MaxDurationMS)}
	}
	return nil
}

// probeCapabilities runs the deterministic capability gates. A missing probe
// is itself a failure: the plan says the run depends on the capability.
func probeCapabilities(ctx context.Context, in MediaPreflightInput, c *preflightCollector) {
	seen := make(map[string]struct{}, len(in.TranslationPairs))
	for _, pair := range in.TranslationPairs {
		if strings.TrimSpace(pair.Source) == "" || strings.EqualFold(pair.Source, pair.Target) {
			continue
		}
		key := pair.Source + "→" + pair.Target
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		pair := pair
		c.goRun(func() {
			if in.TranslationProbe == nil {
				c.fail(PreflightFailure{Category: "subtitle_translator_unavailable", AssetID: pair.ClipID,
					Detail: "plan needs " + key + " but no translation capability probe is wired"})
				return
			}
			if err := in.TranslationProbe.ProbeTranslation(ctx, pair.Source, pair.Target); err != nil {
				c.fail(PreflightFailure{Category: "subtitle_translator_unavailable", AssetID: pair.ClipID,
					Detail: fmt.Sprintf("%s: %v", key, err)})
			}
		})
	}
	for _, font := range uniqueStrings(in.FontIDs) {
		font := font
		c.goRun(func() {
			if in.FontProbe == nil {
				c.fail(PreflightFailure{Category: "font_unavailable", AssetID: font, Detail: "no font capability probe is wired"})
				return
			}
			if err := in.FontProbe.ProbeFont(ctx, font); err != nil {
				c.fail(PreflightFailure{Category: "font_unavailable", AssetID: font, Detail: err.Error()})
			}
		})
	}
	if strings.TrimSpace(in.ProfileID) != "" {
		c.goRun(func() {
			if in.BackendProbe == nil {
				c.fail(PreflightFailure{Category: "backend_unavailable", Detail: "no render backend capability probe is wired"})
				return
			}
			if err := in.BackendProbe.ProbeRenderBackend(ctx, in.ProfileID, in.RenderBackend); err != nil {
				c.fail(PreflightFailure{Category: "backend_unavailable", Detail: err.Error()})
			}
		})
	}
}

func probeRemoteAssets(ctx context.Context, in MediaPreflightInput, c *preflightCollector) {
	seen := make(map[string]struct{}, len(in.RemoteAssets))
	for _, asset := range in.RemoteAssets {
		if _, dup := seen[asset.AssetID]; dup {
			continue
		}
		seen[asset.AssetID] = struct{}{}
		asset := asset
		c.goRun(func() {
			if in.RemoteAssetProbe == nil {
				c.fail(PreflightFailure{Category: "asset_not_registered", AssetID: asset.AssetID, Detail: "no remote asset admission probe is wired"})
				return
			}
			if err := in.RemoteAssetProbe.ProbeRemoteAsset(ctx, asset.AssetID, asset.SHA256); err != nil {
				c.fail(PreflightFailure{Category: "asset_not_registered", AssetID: asset.AssetID, Detail: err.Error()})
			}
		})
	}
}

func uniqueStrings(in []string) []string {
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, v := range in {
		v = strings.TrimSpace(v)
		if v == "" {
			continue
		}
		if _, dup := seen[v]; dup {
			continue
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	return out
}

// preflightCollector serialises the concurrent probe fan-out. Every append goes
// through fail() under the mutex, and goRun() adds to the WaitGroup BEFORE
// spawning so wait() can never miss a probe.
type preflightCollector struct {
	mu       sync.Mutex
	wg       sync.WaitGroup
	failures []PreflightFailure
}

func (c *preflightCollector) fail(failure PreflightFailure) {
	c.mu.Lock()
	c.failures = append(c.failures, failure)
	c.mu.Unlock()
}

func (c *preflightCollector) goRun(probe func()) {
	c.wg.Add(1)
	go func() {
		defer c.wg.Done()
		probe()
	}()
}

func (c *preflightCollector) wait() []PreflightFailure {
	c.wg.Wait()
	return c.failures
}

// validateDurationEstimate rejects a plan whose estimated runtime misses the
// declared range. The estimate comes from text/rate, never from planned
// duration_ms treated as synthesized audio.
func validateDurationEstimate(estimate *duration.DurationEstimate) *PreflightFailure {
	if estimate == nil || (estimate.MinMS <= 0 && estimate.MaxMS <= 0) {
		return nil
	}
	if estimate.WithinRange() {
		return nil
	}
	const maxNamed = 3
	parts := make([]string, 0, maxNamed)
	for _, contributor := range estimate.TopContributors(maxNamed) {
		parts = append(parts, fmt.Sprintf("%s=%ds", contributor.ID, contributor.DurationMS/1000))
	}
	detail := fmt.Sprintf("estimated duration %ds outside declared range [%ds,%ds]",
		estimate.EstimatedMS/1000, estimate.MinMS/1000, estimate.MaxMS/1000)
	if len(parts) > 0 {
		detail += "; largest contributors: " + strings.Join(parts, ", ")
	}
	return &PreflightFailure{Category: "duration", Detail: detail}
}

// validateFixedSectionContracts rejects a malformed intro/outro before any
// asset probe: a fixed section with no clip or an invalid playback window would
// otherwise reach the LLM/translator/TTS phases and fail there.
func validateFixedSectionContracts(sections []FixedSectionPreflight) []PreflightFailure {
	var failures []PreflightFailure
	for _, section := range sections {
		name := strings.TrimSpace(section.Name)
		if name == "" {
			name = "fixed"
		}
		if len(section.ClipIDs) < 1 {
			failures = append(failures, PreflightFailure{
				Category: "fixed_media", AssetID: name,
				Detail: "fixed section must contain at least one clip_id",
			})
		}
		if !section.Playback.Valid() {
			failures = append(failures, PreflightFailure{
				Category: "fixed_media", AssetID: name,
				Detail: "playback must use audio_mode=original_clip or silence with a valid source window",
			})
		}
	}
	return failures
}

// probeClipExistence verifies every generated and fixed clip resolves in the
// catalog. A nil prober is a failure, not a skip: an unverified clip is exactly
// what the preflight exists to catch.
func probeClipExistence(ctx context.Context, in MediaPreflightInput, collector *preflightCollector) {
	allClipIDs := make([]string, 0, len(in.ClipIDs)+len(in.FixedClips))
	allClipIDs = append(allClipIDs, in.ClipIDs...)
	for _, fixed := range in.FixedClips {
		allClipIDs = append(allClipIDs, fixed.ClipID)
	}
	for _, id := range uniqueClipProbeIDs(allClipIDs) {
		id := id
		if in.ClipProber == nil {
			collector.fail(PreflightFailure{
				Category: "clip", AssetID: id,
				Detail: "clip prober not wired — cannot verify clip existence",
			})
			continue
		}
		collector.goRun(func() {
			if err := in.ClipProber.ProbeClip(ctx, id); err != nil {
				category := "clip"
				var coded clipPreflightCoder
				if errors.As(err, &coded) && strings.TrimSpace(coded.PreflightCode()) != "" {
					category = strings.TrimSpace(coded.PreflightCode())
				}
				collector.fail(PreflightFailure{
					Category: category, AssetID: id,
					Detail: fmt.Sprintf("clip not reachable: %v", err),
				})
			}
		})
	}
}

// probeClipSubtitles verifies every clip that will carry burned subtitles. It
// probes each (clip, language) pair once. A nil prober is a fail-closed
// configuration error: the run cannot prove the render will have readable
// subtitles, and discovering that at RENDERING_VIDEO wastes the whole script
// and TTS prefix.
func probeClipSubtitles(ctx context.Context, in MediaPreflightInput, collector *preflightCollector) {
	if !in.SubtitlesEnabled || len(in.SubtitleLanguages) == 0 {
		return
	}
	// The declared media window is part of the subtitle contract. An explicit
	// segment duration becomes a [0, duration_ms] window (ApplySegmentClipBindings
	// projects duration_ms onto every bound clip); a fixed section keeps its
	// source in/out. Keep every distinct effective window: a wide use of the same
	// clip must not hide another placement whose cues all fall outside its cut.
	windows := make(map[string][]FixedClipPreflight, len(in.FixedClips))
	seenWindows := make(map[string]map[FixedClipPreflight]struct{}, len(in.FixedClips))
	for _, fixed := range in.FixedClips {
		if fixed.SourceOutMS <= fixed.SourceInMS {
			continue
		}
		if seenWindows[fixed.ClipID] == nil {
			seenWindows[fixed.ClipID] = make(map[FixedClipPreflight]struct{})
		}
		if _, duplicate := seenWindows[fixed.ClipID][fixed]; duplicate {
			continue
		}
		seenWindows[fixed.ClipID][fixed] = struct{}{}
		windows[fixed.ClipID] = append(windows[fixed.ClipID], fixed)
	}
	windowProber, windowAware := in.ClipSubtitleProber.(ClipWindowSubtitleProber)
	for _, id := range uniqueClipProbeIDs(in.ClipIDs) {
		for _, rawLanguage := range in.SubtitleLanguages {
			language := strings.TrimSpace(rawLanguage)
			if language == "" {
				continue
			}
			clipID, lang := id, language
			if in.ClipSubtitleProber == nil {
				collector.fail(PreflightFailure{
					Category: "clip_subtitles", AssetID: clipID,
					Detail: fmt.Sprintf("subtitle prober not wired — cannot verify timed %q subtitles", lang),
				})
				continue
			}
			declared := windows[clipID]
			if len(declared) > 0 && !windowAware {
				collector.fail(PreflightFailure{
					Category: "clip_subtitles", AssetID: clipID,
					Detail: fmt.Sprintf("window-aware subtitle prober not wired — cannot verify %d effective render window(s) for %q", len(declared), lang),
				})
				continue
			}
			probeWindow := func(window FixedClipPreflight) {
				collector.goRun(func() {
					err := windowProber.ProbeClipSubtitleWindow(ctx, clipID, lang, window.SourceInMS, window.SourceOutMS)
					if err != nil {
						collector.fail(PreflightFailure{
							Category: "clip_subtitles", AssetID: clipID,
							Detail: fmt.Sprintf("no burnable %q subtitles in the %d–%d ms window: %v", lang, window.SourceInMS, window.SourceOutMS, err),
						})
					}
				})
			}
			if len(declared) > 0 {
				for _, window := range declared {
					probeWindow(window)
				}
				continue
			}
			collector.goRun(func() {
				err := in.ClipSubtitleProber.ProbeClipSubtitle(ctx, clipID, lang)
				if err != nil {
					detail := fmt.Sprintf("no burnable %q subtitles: %v", lang, err)
					collector.fail(PreflightFailure{
						Category: "clip_subtitles", AssetID: clipID,
						Detail: detail,
					})
				}
			})
		}
	}
}

// probeOriginalAudio verifies the authoritative original audio of fixed media
// (always required) and of generated clips under VOICEOVER_DUCKED_CLIP.
func probeOriginalAudio(ctx context.Context, in MediaPreflightInput, collector *preflightCollector) {
	fixedIDs := make(map[string]struct{}, len(in.FixedClips))
	for _, fixed := range in.FixedClips {
		fixedIDs[fixed.ClipID] = struct{}{}
		if in.ClipAudioSource == nil {
			collector.fail(PreflightFailure{
				Category: "fixed_clip_audio", AssetID: fixed.ClipID,
				Detail: "clip audio source not wired — cannot verify authoritative original audio",
			})
			continue
		}
		fixed := fixed
		collector.goRun(func() {
			resolved, err := in.ClipAudioSource.ResolveClipAudioAsset(ctx, fixed.ClipID)
			if err != nil {
				collector.fail(PreflightFailure{Category: "fixed_clip_audio", AssetID: fixed.ClipID, Detail: fmt.Sprintf("authoritative original audio unavailable: %v", err)})
				return
			}
			if err := validateFixedClipAudio(ctx, resolved, fixed, in.AudioDurationProber); err != nil {
				collector.fail(PreflightFailure{Category: "fixed_clip_audio", AssetID: fixed.ClipID, Detail: err.Error()})
			}
		})
	}
	if in.MixPolicy.Normalize() != capabilityaudio.MixVoiceoverWithDuckedClip {
		return
	}
	for _, id := range in.ClipIDs {
		if _, isFixed := fixedIDs[id]; isFixed {
			continue
		}
		id := id
		if in.ClipAudioSource == nil {
			collector.fail(PreflightFailure{
				Category: "clip_audio", AssetID: id,
				Detail: "clip audio source not wired — cannot verify original audio stream for VOICEOVER_DUCKED_CLIP",
			})
			continue
		}
		collector.goRun(func() {
			resolved, err := in.ClipAudioSource.ResolveClipAudioAsset(ctx, id)
			if err != nil {
				collector.fail(PreflightFailure{
					Category: "clip_audio", AssetID: id,
					Detail: fmt.Sprintf("original audio stream unavailable: %v", err),
				})
				return
			}
			if _, statErr := os.Stat(resolved.Path); statErr != nil {
				collector.fail(PreflightFailure{
					Category: "clip_audio", AssetID: id,
					Detail: fmt.Sprintf("resolved audio path not readable: %s: %v", resolved.Path, statErr),
				})
			}
		})
	}
}

// probeResolvedAudioAssets resolves each BGM/SFX asset once and proves the file
// is readable. category/noun keep the failure taxonomy and the operator-facing
// wording identical to the pre-split body.
func probeResolvedAudioAssets(ctx context.Context, in MediaPreflightInput, collector *preflightCollector, ids []string, category, noun string) {
	for _, id := range ids {
		id := id
		if in.AudioAssetSource == nil {
			collector.fail(PreflightFailure{
				Category: category, AssetID: id,
				Detail: fmt.Sprintf("audio asset source not wired — cannot verify %s", noun),
			})
			continue
		}
		collector.goRun(func() {
			resolved, err := in.AudioAssetSource.ResolveAudioAsset(ctx, id)
			if err != nil {
				collector.fail(PreflightFailure{
					Category: category, AssetID: id,
					Detail: fmt.Sprintf("%s asset unavailable: %v", noun, err),
				})
				return
			}
			if _, statErr := os.Stat(resolved.Path); statErr != nil {
				collector.fail(PreflightFailure{
					Category: category, AssetID: id,
					Detail: fmt.Sprintf("%s file not readable: %s: %v", noun, resolved.Path, statErr),
				})
			}
		})
	}
}

// probeRenderAsset verifies a render-time asset (watermark, background in
// mode=asset) that the materialized render cannot proceed without.
func probeRenderAsset(ctx context.Context, in MediaPreflightInput, collector *preflightCollector, category, noun, assetID string, resolver ClipPreflighter) {
	if !in.RenderEnabled || strings.TrimSpace(assetID) == "" {
		return
	}
	id := assetID
	if resolver == nil {
		collector.fail(PreflightFailure{
			Category: category, AssetID: id,
			Detail: fmt.Sprintf("%s resolver not wired", noun),
		})
		return
	}
	collector.goRun(func() {
		if err := resolver.ProbeClip(ctx, id); err != nil {
			collector.fail(PreflightFailure{
				Category: category, AssetID: id,
				Detail: fmt.Sprintf("%s asset unavailable: %v", noun, err),
			})
		}
	})
}

// RunVidRushProviderAvailabilityPreflight checks every explicitly enabled
// VidRush provider against the frozen composition registry. It is shared by
// the full preflight and the durable-resume fast check.
func RunVidRushProviderAvailabilityPreflight(ctx context.Context, plan mediadomain.MediaPlanSpec, probe VidRushProviderAvailabilityProbe) PreflightResult {
	started := time.Now()
	providerChecks := []struct {
		name    string
		enabled bool
	}{
		{name: scriptpkg.VidRushProviderYouTube, enabled: plan.ProviderPolicy.YouTube.AsBool()},
		{name: scriptpkg.VidRushProviderInternetImages, enabled: plan.ProviderPolicy.InternetImages.AsBool()},
		{name: scriptpkg.VidRushProviderImageGeneration, enabled: plan.ProviderPolicy.ImageGeneration.AsBool()},
	}
	var failures []PreflightFailure
	for _, check := range providerChecks {
		if !check.enabled {
			continue
		}
		if probe == nil {
			failures = append(failures, PreflightFailure{
				Category: "vidrush_provider",
				AssetID:  check.name,
				Detail:   "provider availability probe not wired — cannot verify enabled provider",
			})
			continue
		}
		if err := probe.ProbeVidRushProvider(ctx, check.name); err != nil {
			failures = append(failures, PreflightFailure{
				Category: "vidrush_provider",
				AssetID:  check.name,
				Detail:   fmt.Sprintf("enabled provider unavailable: %v", err),
			})
		}
	}
	return PreflightResult{Failures: failures, WallMS: time.Since(started).Milliseconds()}
}

// uniqueClipProbeIDs removes repeated existence probes without normalizing IDs
// or dropping empty values: blank IDs must still reach the fail-closed prober.
func uniqueClipProbeIDs(ids []string) []string {
	unique := make([]string, 0, len(ids))
	seen := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		unique = append(unique, id)
	}
	return unique
}

type audioProbeCacheEntry struct {
	size       int64
	mtimeNS    int64
	durationUS int64
}

var audioProbeCache sync.Map

// probeAudioDurationUS measures a local audio file's duration through the
// canonical probe port and caches it by (path, size, mtime). It returns 0
// when the probe cannot certify the duration; callers fail closed on 0.
func probeAudioDurationUS(ctx context.Context, prober AudioDurationProber, path string, info os.FileInfo) int64 {
	if cached, ok := audioProbeCache.Load(path); ok {
		if entry, ok := cached.(audioProbeCacheEntry); ok && info != nil &&
			entry.size == info.Size() && entry.mtimeNS == info.ModTime().UnixNano() {
			return entry.durationUS
		}
	}
	if prober == nil {
		return 0
	}
	probeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	durationUS, err := prober.ProbeAudioDurationUS(probeCtx, path)
	if err != nil || durationUS <= 0 {
		return 0
	}
	if info != nil {
		audioProbeCache.Store(path, audioProbeCacheEntry{size: info.Size(), mtimeNS: info.ModTime().UnixNano(), durationUS: durationUS})
	}
	return durationUS
}

func validateFixedClipAudio(ctx context.Context, resolved capabilityaudio.ResolvedAudioAsset, fixed FixedClipPreflight, prober AudioDurationProber) error {
	if strings.TrimSpace(resolved.Path) == "" {
		return fmt.Errorf("authoritative original audio resolved to an empty path")
	}
	info, statErr := os.Stat(resolved.Path)
	if statErr != nil {
		return fmt.Errorf("authoritative original audio path not readable: %s: %w", resolved.Path, statErr)
	}
	if fixed.SourceInMS < 0 || fixed.SourceOutMS < 0 || (fixed.SourceOutMS > 0 && fixed.SourceOutMS <= fixed.SourceInMS) {
		return fmt.Errorf("source window is invalid")
	}
	durationUS := resolved.DurationUS
	if durationUS <= 0 {
		// The resolver can return a row whose audio duration was never certified
		// (DurationUS=0). The old code returned nil when SourceOutMS>0, letting an
		// impossible window reach COMPILING_AUDIO minutes later
		// (job_..._230abec9: [0,15000]ms on a 1633ms audio). Probe the file once
		// (cached) and FAIL CLOSED if still unknown.
		durationUS = probeAudioDurationUS(ctx, prober, resolved.Path, info)
	}
	if durationUS <= 0 {
		return fmt.Errorf("source window [%d,%d]ms requires a certified original audio duration (resolver returned 0 and the local probe could not certify %s)", fixed.SourceInMS, fixed.SourceOutMS, resolved.Path)
	}
	if fixed.SourceInMS*1000 >= durationUS {
		return fmt.Errorf("source window starts at %dms beyond original audio duration %dms", fixed.SourceInMS, durationUS/1000)
	}
	if fixed.SourceOutMS > 0 && fixed.SourceOutMS*1000 > durationUS {
		return fmt.Errorf("source window [%d,%d]ms exceeds original audio duration %dms", fixed.SourceInMS, fixed.SourceOutMS, durationUS/1000)
	}
	return nil
}
