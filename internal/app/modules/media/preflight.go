package media

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"strings"

	scriptgen "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts"
	scriptports "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/ports"
	asset "github.com/Marcuss-ops/PipelineGen/internal/kernel/asset"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset/detail"
	mediadomain "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// AssetDetailsLookup is the narrow asset-details read surface shared by the
// media preflight and the audio/overlay resolvers. *detail.Service (SQLite
// degrade mode) and *pgmedia.AssetDetailsReader (media SSOT) both satisfy it,
// so the readers cannot drift onto a different engine than the one they own.
type AssetDetailsLookup interface {
	Get(ctx context.Context, id string) (*asset.Details, error)
}

// NewPreflight also validates explicitly enabled VidRush providers against
// the frozen composition registry.
func NewPreflight(deps PreflightDeps) scriptgen.MediaPreflight {
	return &preflightAdapter{
		providerAvailability: deps.ProviderAvailability,
		clipProber:           &assetServiceClipProber{assets: deps.Assets},
		subtitleProber:       &assetSubtitleProber{tracks: deps.SubtitleTracks, translatorUnavailable: deps.TranslatorUnavailable},
		audioAssetSource:     deps.AudioAssetSource,
		clipAudioAssetSource: deps.ClipAudioAssetSource,
		imageProviderHealth:  deps.ImageProviderHealth,
		audioDurationProber:  deps.AudioDurationProber,
	}
}

type preflightAdapter struct {
	clipProber           scriptgen.ClipPreflighter
	subtitleProber       scriptgen.ClipSubtitleProber
	audioAssetSource     scriptgen.AudioAssetSource
	clipAudioAssetSource scriptgen.ClipAudioAssetSource
	imageProviderHealth  scriptgen.ImageProviderHealthProbe
	providerAvailability scriptgen.VidRushProviderAvailabilityProbe
	audioDurationProber  scriptgen.AudioDurationProber
}

// VideoProber is the canonical media-probe surface (rustexec.VideoProcessor).
type VideoProber interface {
	Probe(ctx context.Context, path string) (*mediadomain.MediaInfo, error)
}

// NewAudioDurationProber adapts the canonical Rust media probe to the
// media-preflight duration port. raw ffprobe/ffmpeg spawns are forbidden
// outside internal/platform/media (percheck_duration_probe_ssot).
func NewAudioDurationProber(proc VideoProber) scriptgen.AudioDurationProber {
	if proc == nil {
		return nil
	}
	return audioDurationProber{proc: proc}
}

type audioDurationProber struct {
	proc VideoProber
}

func (p audioDurationProber) ProbeAudioDurationUS(ctx context.Context, path string) (int64, error) {
	info, err := p.proc.Probe(ctx, path)
	if err != nil {
		return 0, err
	}
	if info == nil {
		return 0, fmt.Errorf("media probe returned no info for %s", path)
	}
	durationUS := info.Duration.Microseconds()
	if durationUS <= 0 {
		return 0, fmt.Errorf("media probe returned non-positive duration for %s", path)
	}
	return durationUS, nil
}

// ImageProviderHealthSurface is the narrow image-capability surface the
// preflight needs: it reports whether at least one retrieval provider is
// healthy. *images.Service satisfies it.
type ImageProviderHealthSurface interface {
	ProbeImageProviderHealth(ctx context.Context) error
}

// NewImageProviderHealthProbe adapts an image-provider health surface to the
// script-generation media-preflight port. A nil surface returns nil so the
// preflight stays a no-op for compositions without the images capability.
func NewImageProviderHealthProbe(surface ImageProviderHealthSurface) scriptgen.ImageProviderHealthProbe {
	if surface == nil {
		return nil
	}
	return imageProviderHealthProbe{surface: surface}
}

type imageProviderHealthProbe struct {
	surface ImageProviderHealthSurface
}

type vidRushProviderAvailabilityProbe struct {
	providerLookup interface {
		Provider(name string) (scriptports.VidRushAssetProvider, error)
	}
}

var _ scriptgen.VidRushProviderAvailabilityProbe = vidRushProviderAvailabilityProbe{}

func NewVidRushProviderAvailabilityProbe(providerLookup interface {
	Provider(name string) (scriptports.VidRushAssetProvider, error)
}) scriptgen.VidRushProviderAvailabilityProbe {
	if providerLookup == nil {
		return nil
	}
	return vidRushProviderAvailabilityProbe{providerLookup: providerLookup}
}

func (p vidRushProviderAvailabilityProbe) ProbeVidRushProvider(_ context.Context, provider string) error {
	if p.providerLookup == nil {
		return fmt.Errorf("VidRush provider registry not wired")
	}
	_, err := p.providerLookup.Provider(provider)
	return err
}

var _ scriptgen.ImageProviderHealthProbe = imageProviderHealthProbe{}

func (p imageProviderHealthProbe) ProbeImageProviderHealth(ctx context.Context) error {
	if p.surface == nil {
		return fmt.Errorf("image provider health probe not wired")
	}
	return p.surface.ProbeImageProviderHealth(ctx)
}

var _ scriptgen.MediaPreflight = (*preflightAdapter)(nil)

func (a *preflightAdapter) RunVidRushProviderAvailability(ctx context.Context, req scriptgen.GenerateRequest) scriptgen.PreflightResult {
	return scriptgen.RunVidRushProviderAvailabilityPreflight(ctx, req.MediaPlan, a.providerAvailability)
}

func (a *preflightAdapter) Run(ctx context.Context, req scriptgen.GenerateRequest) scriptgen.PreflightResult {
	clipIDs := make([]string, 0, len(req.Source.ClipIDs)+4)
	clipIDs = append(clipIDs, req.Source.ClipIDs...)
	for _, seg := range req.ScriptParams.Segments {
		clipIDs = append(clipIDs, seg.ClipIDs...)
	}
	if req.Intro != nil {
		clipIDs = append(clipIDs, req.Intro.NormalizedClipIDs()...)
	}
	if req.Outro != nil {
		clipIDs = append(clipIDs, req.Outro.NormalizedClipIDs()...)
	}

	fixedClips := make([]scriptgen.FixedClipPreflight, 0, 4+len(req.ScriptParams.Segments))
	fixedSections := make([]scriptgen.FixedSectionPreflight, 0, 2)
	for _, fixedSection := range []struct {
		name    string
		section *scriptpkg.FixedSection
	}{
		{name: "intro", section: req.Intro},
		{name: "outro", section: req.Outro},
	} {
		name, section := fixedSection.name, fixedSection.section
		if section == nil {
			continue
		}
		playback := section.NormalizedPlayback()
		sectionClipIDs := section.NormalizedClipIDs()
		fixedSections = append(fixedSections, scriptgen.FixedSectionPreflight{
			Name: name, ClipIDs: sectionClipIDs, Playback: playback,
		})
		for _, clipID := range sectionClipIDs {
			fixedClips = append(fixedClips, scriptgen.FixedClipPreflight{
				ClipID: clipID, SourceInMS: playback.SourceInMS, SourceOutMS: playback.SourceOutMS,
			})
		}
	}
	// An explicit segment duration is a source window in BOTH cases: a
	// no_voiceover segment plays the clip's own audio for that window, and
	// ApplySegmentClipBindings projects duration_ms onto every bound clip as its
	// cut window for a narrated scene. Measure the materialized media during
	// this preflight and reject an overlong window before generation or audio
	// compilation. Skipping narrated segments here is what let a 65,200ms
	// duration reach COMPILING_AUDIO against a 60,000ms source.
	for _, segment := range req.ScriptParams.Segments {
		if segment.DurationMS <= 0 || len(segment.ClipIDs) == 0 {
			continue
		}
		for _, clipID := range segment.ClipIDs {
			fixedClips = append(fixedClips, scriptgen.FixedClipPreflight{
				ClipID: clipID, SourceInMS: 0, SourceOutMS: segment.DurationMS,
			})
		}
	}

	var bgmIDs, sfxIDs []string
	for _, b := range req.BackgroundMusic {
		if b.AssetID != "" {
			bgmIDs = append(bgmIDs, b.AssetID)
		}
	}
	for _, s := range req.SoundEffects {
		if s.AssetID != "" {
			sfxIDs = append(sfxIDs, s.AssetID)
		}
	}
	for _, cue := range req.ClipStartSoundEffects {
		if cue.AssetID != "" {
			sfxIDs = append(sfxIDs, cue.AssetID)
		}
	}

	var watermarkID string
	if req.Render.Watermark != nil && req.Render.Watermark.Enabled {
		watermarkID = req.Render.Watermark.AssetID
	}

	var backgroundID string
	if req.Render.Background != nil && req.Render.Background.Mode == "asset" {
		backgroundID = req.Render.Background.AssetID
	}

	subtitleLanguages := make([]string, 0, len(req.Languages))
	for _, language := range req.Languages {
		subtitleLanguages = append(subtitleLanguages, string(language))
	}
	in := scriptgen.MediaPreflightInput{
		ClipIDs:            clipIDs,
		FixedClips:         fixedClips,
		FixedSections:      fixedSections,
		ClipProber:         a.clipProber,
		SubtitlesEnabled:   req.Render.Subtitles == nil || req.Render.Subtitles.Enabled,
		SubtitleLanguages:  subtitleLanguages,
		ClipSubtitleProber: a.subtitleProber,
		ClipAudioSource:    a.clipAudioAssetSource,
		MixPolicy:          req.MixPolicy,
		BGMIDs:             bgmIDs,
		SFXIDs:             sfxIDs,
		AudioAssetSource:   a.audioAssetSource,
		RenderEnabled:      req.Render.Enabled,
		WatermarkAssetID:   watermarkID,
		WatermarkResolver:  a.clipProber,
		BackgroundAssetID:  backgroundID,
		BackgroundResolver: a.clipProber,

		AudioDurationProber: a.audioDurationProber,
	}
	in.MediaPlan = req.MediaPlan
	in.VidRushProviderAvailability = a.providerAvailability
	// Duration is part of the request contract, not a note in the ticket. The
	// estimate uses speech text/rate and fixed-media windows; see
	// EstimateRequestDuration for why planned duration_ms is not trusted.
	durationEstimate := scriptgen.EstimateRequestDurationForLanguage(req.ScriptParams, req.Intro, req.Outro, req.TTSRate, string(req.SourceLanguage))
	in.DurationEstimate = &durationEstimate
	if a.imageProviderHealth != nil && requestNeedsImageProviders(req) {
		in.ImageProviderHealth = a.imageProviderHealth
	}
	return scriptgen.RunMediaPreflight(ctx, in)
}

// requestNeedsImageProviders reports whether the request's media plan depends
// on external image retrieval, so the health probe is only meaningful then.
func requestNeedsImageProviders(req scriptgen.GenerateRequest) bool {
	if req.MediaPlan.ProviderPolicy.InternetImages.AsBool() {
		return true
	}
	return req.MediaPlan.Extraction.EntityImageSurfaceEnabled()
}

type assetServiceClipProber struct {
	assets AssetDetailsLookup
}

// SubtitleTrackLookup is the narrow text-track read surface the preflight
// needs. *pgmedia.TextTrackRepositoryPG (the media SSOT) satisfies it.
type SubtitleTrackLookup interface {
	FindReady(ctx context.Context, assetID, language string, kind detail.TextTrackKind) (*detail.TextTrack, []detail.TimedCue, error)
	ListByAsset(ctx context.Context, assetID string) ([]detail.TextTrack, error)
}

type assetSubtitleProber struct {
	tracks                SubtitleTrackLookup
	translatorUnavailable bool
}

// NewClipSubtitleProber returns the canonical clip-subtitle predicate shared by
// the media preflight and POST /api/script/preflight. Both callers must ask the
// same question of the same repository: the HTTP route used to count
// text_tracks rows while the runner probed cue usability, so a READY-but-brief
// track was a "1" for one gate and a render failure for the other (ticket 16,
// P0-4). One implementation, two callers.
func NewClipSubtitleProber(tracks SubtitleTrackLookup, translatorUnavailable ...bool) scriptgen.ClipSubtitleProber {
	p := &assetSubtitleProber{tracks: tracks}
	if len(translatorUnavailable) > 0 {
		p.translatorUnavailable = translatorUnavailable[0]
	}
	return p
}

var _ scriptgen.ClipSubtitleProber = (*assetSubtitleProber)(nil)
var _ scriptgen.ClipWindowSubtitleProber = (*assetSubtitleProber)(nil)

func (p *assetSubtitleProber) ProbeClipSubtitle(ctx context.Context, clipID, language string) error {
	return p.probeClipSubtitle(ctx, clipID, language, 0, 0)
}

// ProbeClipSubtitleWindow applies the same subtitle contract as
// ProbeClipSubtitle plus the declared media window. A clip whose cues all lie
// outside the window that will be rendered cannot be captioned: the render
// side trims cues to the window and fails with "no cues remain inside clip
// duration", while an unwindowed preflight accepted the very same track. The
// check is deliberately limited to the fixed window the caller declares; a
// clip with no declared window keeps the unbounded verdict.
func (p *assetSubtitleProber) ProbeClipSubtitleWindow(ctx context.Context, clipID, language string, sourceInMS, sourceOutMS int64) error {
	return p.probeClipSubtitle(ctx, clipID, language, sourceInMS, sourceOutMS)
}

func (p *assetSubtitleProber) probeClipSubtitle(ctx context.Context, clipID, language string, sourceInMS, sourceOutMS int64) error {
	if p == nil || p.tracks == nil {
		return fmt.Errorf("subtitle track lookup not wired — cannot verify clip %q", clipID)
	}
	bounded := sourceOutMS > sourceInMS
	usable := func(track *detail.TextTrack, cues []detail.TimedCue) bool {
		if !detail.UsableSubtitleSource(track, cues) {
			return false
		}
		if !bounded {
			return true
		}
		return detail.UsableCuesWithinWindow(cues, sourceInMS, sourceOutMS)
	}
	track, cues, err := p.tracks.FindReady(ctx, clipID, language, detail.TextTrackTranscript)
	if err != nil {
		return fmt.Errorf("clip %q/%q: %w", clipID, language, err)
	}
	if usable(track, cues) && reliableProbeTrack(track) {
		return nil
	}
	tracks, err := p.tracks.ListByAsset(ctx, clipID)
	if err != nil {
		return fmt.Errorf("clip %q/%q: list text tracks: %w", clipID, language, err)
	}
	if len(tracks) == 0 {
		// No stored transcript yet: the canonical transcript resolver can still
		// acquire one in the declared source language. Failing here would block
		// every job whose clips have not been ingested yet.
		return nil
	}
	var unreliable, unusable, outOfWindow, noCues, notReady []string
	for _, candidate := range tracks {
		if candidate.TextKind != detail.TextTrackTranscript || !candidate.IsCurrent || !detail.AuthoritativeSubtitleSource(&candidate) {
			continue
		}
		if candidate.Status == detail.TextTrackFailed {
			// The acquisition ran and stored the text, but the row is not a
			// subtitle source. Naming it separates "never transcribed" from
			// "transcribed with nothing usable" (ticket 06).
			notReady = append(notReady, candidate.LanguageCode)
			continue
		}
		if candidate.Status != detail.TextTrackReady {
			continue
		}
		if !reliableProbeTrack(&candidate) {
			if candidate.Confidence != nil {
				unreliable = append(unreliable, fmt.Sprintf("%s(%.2f)", candidate.LanguageCode, *candidate.Confidence))
			} else {
				unreliable = append(unreliable, candidate.LanguageCode)
			}
			continue
		}
		_, sourceCues, findErr := p.tracks.FindReady(ctx, clipID, candidate.LanguageCode, detail.TextTrackTranscript)
		if findErr != nil {
			return fmt.Errorf("clip %q/%q: find source %q: %w", clipID, language, candidate.LanguageCode, findErr)
		}
		if usable(&candidate, sourceCues) {
			if p.translatorUnavailable && !strings.EqualFold(candidate.LanguageCode, language) {
				return fmt.Errorf("clip %q/%q: SUBTITLE_TRANSLATOR_UNAVAILABLE: source transcript %q requires local Argos translation before burned captions can be rendered", clipID, language, candidate.LanguageCode)
			}
			return nil
		}
		if len(sourceCues) == 0 {
			// A READY row with zero cues cannot feed burned captions at any
			// window. Before this branch the track matched neither `unusable`
			// nor `outOfWindow`, so the operator got the generic "no READY
			// timed subtitles" and no cause (rvXDnJoCgn4, 2026-12-13).
			noCues = append(noCues, candidate.LanguageCode)
			continue
		}
		if detail.UsableSubtitleSource(&candidate, sourceCues) {
			// The track and its text are valid: only the declared window has no
			// cue. The render trims cues to exactly that window, so this is the
			// same late failure with a deterministic cause available now.
			outOfWindow = append(outOfWindow, fmt.Sprintf("%s(cover %s)", candidate.LanguageCode, cueCoverage(sourceCues)))
		} else if len(sourceCues) > 0 {
			// READY, timed and authoritative, but the text is prompt/brief
			// material: the localized render rejects it. Reporting success here
			// is the false green that cost job_1796817193511570337_bdbe47cf
			// 25.3 minutes before failing at 83%.
			unusable = append(unusable, candidate.LanguageCode)
		}
	}
	if len(outOfWindow) > 0 {
		return fmt.Errorf("clip %q/%q: SOURCE_SUBTITLES_OUT_OF_WINDOW: no cue inside the rendered window %d–%d ms (track(s) %s); move the clip window onto the speech or regenerate the transcript for this cut before rendering", clipID, language, sourceInMS, sourceOutMS, strings.Join(outOfWindow, ", "))
	}
	if len(unusable) > 0 {
		return fmt.Errorf("clip %q/%q: SOURCE_SUBTITLES_UNUSABLE: track(s) %s are READY and timed but carry prompt/brief text, not speech; regenerate the transcript before rendering", clipID, language, strings.Join(unusable, ", "))
	}
	if len(noCues) > 0 {
		return fmt.Errorf("clip %q/%q: SOURCE_SUBTITLES_NO_CUES: track(s) %s are READY with zero cues; re-transcribe the source or move the clip window", clipID, language, strings.Join(noCues, ", "))
	}
	if len(notReady) > 0 {
		return fmt.Errorf("clip %q/%q: SOURCE_SUBTITLES_NOT_READY: track(s) %s are FAILED and cannot feed burned captions; re-transcribe the source", clipID, language, strings.Join(notReady, ", "))
	}
	if len(unreliable) > 0 {
		return fmt.Errorf("clip %q/%q: no READY timed %q subtitles; unreliable source track(s): %s", clipID, language, language, strings.Join(unreliable, ", "))
	}
	return fmt.Errorf("clip %q/%q: no READY timed %q subtitles and no usable source transcript", clipID, language, language)
}

func reliableProbeTrack(track *detail.TextTrack) bool {
	return detail.ReliableSubtitleSource(track)
}

// cueCoverage describes the time range a persisted cue set occupies, so an
// out-of-window rejection names where the speech actually is instead of only
// saying that the window is empty.
func cueCoverage(cues []detail.TimedCue) string {
	var first, last int64
	seen := false
	for _, cue := range cues {
		if strings.TrimSpace(cue.Text) == "" || cue.EndMs <= cue.StartMs {
			continue
		}
		if !seen {
			first = cue.StartMs
			seen = true
		}
		if cue.EndMs > last {
			last = cue.EndMs
		}
	}
	if !seen {
		return "no timed cues"
	}
	return fmt.Sprintf("%d–%d ms", first, last)
}

var _ scriptgen.ClipPreflighter = (*assetServiceClipProber)(nil)

// CreatorLocalSourcePreflightError reports that a local asset cannot be read
// by the Producer that will consume it. The asset's location/permissions must
// be repaired before retrying the same job, so this failure is terminal.
type CreatorLocalSourcePreflightError struct {
	ClipID  string
	AssetID string
	SHA256  string
	Path    string
	Cause   error
}

func (e *CreatorLocalSourcePreflightError) Error() string {
	if e == nil {
		return "creator-local source preflight failed"
	}
	return fmt.Sprintf("creator_local_source_unreadable: clip=%q asset=%q sha256=%q path=%q consumer=Producer service: %v",
		e.ClipID, e.AssetID, e.SHA256, e.Path, e.Cause)
}

func (e *CreatorLocalSourcePreflightError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Cause
}

func (*CreatorLocalSourcePreflightError) PreflightCode() string {
	return "creator_local_source_unreadable"
}

func (*CreatorLocalSourcePreflightError) IsRetryable() bool { return false }

func (p *assetServiceClipProber) ProbeClip(ctx context.Context, clipID string) error {
	if p == nil || p.assets == nil {
		return fmt.Errorf("clip prober not wired — cannot verify clip %q existence", clipID)
	}
	details, err := p.assets.Get(ctx, clipID)
	if err != nil {
		return fmt.Errorf("clip %q: %w", clipID, err)
	}
	if details == nil || details.Asset == nil {
		return fmt.Errorf("clip %q not found in registry", clipID)
	}
	if err := probeLocalLocation(details); err != nil {
		location := details.LocalLocation()
		path := ""
		if location != nil {
			path = location.URI
		}
		return &CreatorLocalSourcePreflightError{
			ClipID: clipID, AssetID: details.Asset.ID, SHA256: details.Asset.BinarySHA256(),
			Path: path, Cause: err,
		}
	}
	return nil
}

// probeLocalLocation verifies that a Creator-local location recorded in the
// registry still has bytes on this host. Registry presence is not availability:
// the measured 2026-11-17..20 window burned 1.08 h in 13 publishing jobs that
// discovered a missing local source only inside the remote final job, after the
// whole render had already been paid for.
//
// Only filesystem locations are checked. An asset whose bytes live in an
// object store is left to its own resolver: stat-ing a URI there would turn a
// valid remote-mode asset into a false preflight failure, which this ticket
// explicitly forbids.
func probeLocalLocation(details *asset.Details) error {
	location := details.LocalLocation()
	if location == nil {
		return nil
	}
	raw := strings.TrimSpace(location.URI)
	if raw == "" {
		return nil
	}
	path := raw
	if strings.HasPrefix(raw, "file://") {
		parsed, err := url.Parse(raw)
		if err != nil {
			return fmt.Errorf("creator-local location %q is not a valid file URI: %w", raw, err)
		}
		path = parsed.Path
	} else if strings.Contains(raw, "://") {
		// s3://, gs://, https://: not a filesystem path.
		return nil
	}
	// Reject directories and special files before opening: opening a FIFO for
	// reading could block preflight indefinitely. Then match the consumer's
	// actual operation and identity: stat alone succeeds for an existing file
	// even when the Producer cannot open its bytes. The render/materializer runs
	// under this same service UID, so open catches file permissions and
	// inaccessible parent directories before expensive generation/render.
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("creator-local source %q not readable by the Producer service: %w", path, err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("creator-local source %q is not a regular file", path)
	}
	file, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("creator-local source %q not readable by the Producer service: %w", path, err)
	}
	defer func() { _ = file.Close() }()
	info, err = file.Stat()
	if err != nil {
		return fmt.Errorf("creator-local source %q cannot be inspected after open: %w", path, err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("creator-local source %q is no longer a regular file after open", path)
	}
	return nil
}
