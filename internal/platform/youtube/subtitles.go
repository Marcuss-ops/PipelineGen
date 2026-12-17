// Package youtube — subtitles.go is the FACADE of the 5-file subtitle
// split (commit forthcoming). It owns:
//   - the SubtitleFetcherAdapter struct (concrete impl of the
//     SubtitleFetcher port);
//   - the SubtitleCacheConfig struct + NewSubtitleFetcherAdapter
//     constructor;
//   - the canonical compile-time assertion that the adapter
//     satisfies the SubtitleFetcher port;
//   - the high-level FetchSegmentSubtitles orchestrator that
//     composes the 4 leaf files (subtitles_fetch.go for the
//     yt-dlp download/cache lookup, subtitles_parse.go for the
//     VTT parser + dedup, subtitles_normalize.go for language
//   - text collapse, subtitles_fallback.go for the no-content
//     sentinels that the application-layer orchestrator
//     interprets as "fallback to Whisper").
//
// godlike/06 SSOT (one canonical owner per fact):
//   - The 5-level acquisition chain (payload → DB → manual subs
//     → auto subs → Whisper) lives in
//     internal/capabilities/youtube/usecase/text_track_resolver.go
//     (commit c0bae1612). This infra-level adapter is the priority-3
//     / priority-4 surface ONLY; the (nil, nil) return from
//     FetchSegmentSubtitles is the canonical signal that the
//     orchestrator falls through to Whisper.
//   - The canonical yt-dlp argv prefix lives in
//     internal/platform/ytdlp/cmd_builder.go::BaseArgs.
//     This facade delegates to a.cmdBuilder.BaseArgs (DRIFT
//     PREVENTION pin: PR-SUBTITLES-BASEARGS-MIGRATION).
//
// 5-file split (July 2026):
//
//	subtitles.go           -- facade (this file) — owner of the
//	                           SubtitleFetcherAdapter surface
//	subtitles_fetch.go     -- download / cache lookup via yt-dlp
//	subtitles_parse.go     -- VTT/SRT parser + cue timestamp
//	                           extraction + rolling-cue dedup
//	subtitles_normalize.go -- BCP-47 language normalization +
//	                           text-collapse heuristics + VTT
//	                           time regex
//	subtitles_fallback.go  -- (nil, nil) sentinels + content-empty
//	                           / vtt-missing decision helpers
package youtube

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset/detail"
	ytcfg "github.com/Marcuss-ops/PipelineGen/internal/platform/config"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/ytdlp"
)

// SubtitleFetcherAdapter is the concrete impl of the SubtitleFetcher
// port declared in the package. It owns:
//
//   - process-runner field for the yt-dlp --write-auto-subs download
//     (PR-SUBTITLES-BASEARGS-MIGRATION, 2026-07-06 — see fetch.go);
//   - a per-cacheDir store so SliceSubtitles / FetchSegmentSubtitles
//     can locate the previously downloaded .vtt for a videoID;
//   - a *ytdlp.CommandBuilder + useCookies flag for the canonical
//     BaseArgs prefix delegation (the SSOT for the yt-dlp argv
//     prefix);
//   - the langs CSV (UTF-8 BCP-47 alphabet, comma-separated,
//     forwarded from cfg.Media.Multilingual.MaterializeLanguages
//     at wire-time).
//
// PR-PY-CLIPS-CORRETTE-TRADOTTE Fase 1.b (July 2026): the constructor
// no longer silently defaults DefaultLangs to "en,en-US" — an empty
// DefaultLangs is the canonical "no preference" signal. The
// godlike/07 no-fake-availability invariant is preserved: the chain
// never substitutes "en" for an empty input; empty collapses to the
// BCP-47 "und" marker (the normalize.go leaf returns "und" when
// no CSV entry BCP-47-normalizes to a real language).
type SubtitleFetcherAdapter struct {
	ytdlpPath  string
	cacheDir   string
	langs      string
	runner     ProcessRunnerPort
	cmdBuilder *ytdlp.CommandBuilder
	useCookies bool
}

// SubtitleCacheConfig configures the adapter. YTDLPPath + DefaultLangs
// + CacheDir are all set at composition time in
// internal/app/build_bundles_domain_media.go.
type SubtitleCacheConfig struct {
	YTDLPPath    string
	DefaultLangs string
	CacheDir     string
}

// Compile-time assertion: *SubtitleFetcherAdapter satisfies the
// SubtitleFetcher port declared in the package. The facade MUST own
// this assertion (drift surface: a future refactor that breaks the
// port contract is caught at build time, here).
var _ SubtitleFetcher = (*SubtitleFetcherAdapter)(nil)

// NewSubtitleFetcherAdapter wires the adapter. cacheDir must be set.
// cmdBuilder is the canonical owner of the yt-dlp argv prefix
// (godlike/06 SSOT, see internal/platform/ytdlp/cmd_builder.go);
// nil falls back to ytdlp.NewCommandBuilder(&ytcfg.Config{}) so the
// adapter degrades gracefully rather than nil-dereferencing. useCookies
// =true is required for age-restricted and n-challenge-protected
// YouTube videos.
func NewSubtitleFetcherAdapter(cfg SubtitleCacheConfig, runner ProcessRunnerPort, cmdBuilder *ytdlp.CommandBuilder, useCookies bool) *SubtitleFetcherAdapter {
	if runner == nil {
		runner = NewProcessRunnerAdapter()
	}
	if cmdBuilder == nil {
		cmdBuilder = ytdlp.NewCommandBuilder(&ytcfg.Config{})
	}
	return &SubtitleFetcherAdapter{
		ytdlpPath:  cfg.YTDLPPath,
		cacheDir:   cfg.CacheDir,
		langs:      cfg.DefaultLangs,
		runner:     runner,
		cmdBuilder: cmdBuilder,
		useCookies: useCookies,
	}
}

// FetchSegmentSubtitles returns the canonical typed subtitle track for
// [startSec, endSec] as an *detail.ResolvedTextBundle. The implementation
// composes:
//   - subtitles_fetch.go::FetchFullVTT — yt-dlp --write-auto-subs
//     download + cache lookup,
//   - subtitles_parse.go::ParseVTTFile + ParseVTTEntries — rolling-cue
//     dedup + per-cue window filter,
//   - subtitles_fetch.go::resolveCachedVTT (locates the
//     language-suffixed `<id>.<lang>.vtt` yt-dlp actually writes and
//     reports its filename language token),
//   - subtitles_normalize.go::subtitleLanguageFor — BCP-47 of the
//     RESOLVED file's language (configured CSV only as the fallback
//     for a bare <id>.vtt),
//     subtitles_fallback.go::isContentEmpty +
//     triggerWhisperFallback — sentinel (nil, nil) pattern that the
//     application-layer orchestrator interprets as "fall through to
//     Whisper".
//
// godlike/06 SSOT: this is the SOLE canonical typed surface for
// subtitle-track acquisition. TextTrackResolver.AcquireSegmentText
// (c0bae1612) calls this method; no handler may reimplement the
// VTT-parsing step inline.
//
// Returns (nil, nil) when no subtitles are available for the clip
// (the canonical "not found" signal — caller falls through to
// Whisper). Returns a typed error on network failure, parse failure,
// or missing cache configuration.
func (a *SubtitleFetcherAdapter) FetchSegmentSubtitles(ctx context.Context, videoID string, startSec, endSec int) (*detail.ResolvedTextBundle, error) {
	return a.segmentSubtitles(ctx, videoID, a.langs, "", startSec, endSec)
}

// FetchSegmentSubtitlesWithLanguage is the optional transcript-endpoint
// surface: it puts the caller's ?language= first, then the configured
// preference. It adds no new method to the shared SubtitleFetcher port, so
// existing fakes and callers are untouched.
func (a *SubtitleFetcherAdapter) FetchSegmentSubtitlesWithLanguage(ctx context.Context, videoID, language string, startSec, endSec int) (*detail.ResolvedTextBundle, error) {
	language = strings.TrimSpace(language)
	return a.segmentSubtitles(ctx, videoID, fetchLangPreference(language, a.langs), language, startSec, endSec)
}

func (a *SubtitleFetcherAdapter) segmentSubtitles(ctx context.Context, videoID, langs, explicitLang string, startSec, endSec int) (*detail.ResolvedTextBundle, error) {
	if a.cacheDir == "" {
		return nil, fmt.Errorf("subtitles.FetchSegmentSubtitles: cacheDir is required")
	}
	if videoID == "" {
		return nil, fmt.Errorf("subtitles.FetchSegmentSubtitles: videoID is required")
	}

	// Build the canonical watch URL so the download leaf triggers the
	// yt-dlp --write-auto-subs download when no cached VTT exists
	// yet. url.QueryEscape guards against videoIDs containing stray
	// characters — yt-dlp accepts both but the canonical form is
	// query-escaped.
	vttURL := "https://www.youtube.com/watch?v=" + url.QueryEscape(videoID)
	res, fetchErr := a.fetchVTTPath(ctx, vttURL, langs, explicitLang)
	if fetchErr != nil {
		return nil, fmt.Errorf("subtitles.FetchSegmentSubtitles: fetch: %w", fetchErr)
	}

	vttPath, fileLang, found := res.Path, res.Language, res.Path != ""
	if !found {
		// No VTT landed (e.g. yt-dlp succeeded but wrote nothing).
		// The fallback sentinel (nil, nil) lets the application-layer
		// orchestrator (text_track_resolver.go::AcquireSegmentText)
		// fall through to Whisper. A typed error here would mask the
		// "no subtitles available" semantic.
		return triggerWhisperFallback()
	}

	plain, parseErr := ParseVTTFile(vttPath, float64(startSec), float64(endSec))
	if parseErr != nil {
		return nil, fmt.Errorf("subtitles.FetchSegmentSubtitles: parse plaintext: %w", parseErr)
	}

	// Structured per-cue view for asset_text_track_segments (Fase 2).
	// ParseVTTEntries is the canonical cue extractor.
	entries, cueErr := ParseVTTEntries(vttPath, float64(startSec), float64(endSec))
	if cueErr != nil {
		return nil, fmt.Errorf("subtitles.FetchSegmentSubtitles: parse cues: %w", cueErr)
	}
	// ParseVTTEntries already applied the canonical window filter via
	// loadCues (0/0 = whole video, per loadCues's contract), so this is a
	// pure projection. A second filter pass here would drop EVERY cue in
	// the whole-video case, because `e.Start >= 0` is always true.
	cues := make([]detail.TimedCue, 0, len(entries))
	for _, e := range entries {
		cues = append(cues, detail.TimedCue{
			StartMs: int64(e.Start * 1000),
			EndMs:   int64(e.End * 1000),
			Text:    e.Text,
		})
	}

	// The bundle's language is the language of the FILE THAT WAS READ,
	// not the configured preference: yt-dlp only writes the tracks the
	// video actually has, so a clip whose Italian preference fell back to
	// English auto-captions used to be labelled "it" — poisoning
	// asset_text_tracks, the translation fan-out and the burned captions
	// with a wrong source language (the "wrong subs although the language
	// is configured correctly" symptom). godlike/07: an unparseable
	// filename token collapses to "und", never to a configured guess.
	lang := subtitleLanguageFor(fileLang, langs)
	if strings.TrimSpace(explicitLang) != "" && !subtitleLanguageCompatible(explicitLang, lang) {
		return triggerWhisperFallback()
	}

	if isContentEmpty(len(cues), plain) {
		// No usable content for the requested window — the fallback
		// sentinel lets the orchestrator fall through to Whisper.
		return triggerWhisperFallback()
	}

	prov := res.Provenance
	if prov.Kind == "" {
		prov = classifySubtitleProvenance(a.cacheDir, videoID, fileLang, res.AutoCaption)
	}
	sourceLang := prov.SourceLanguage
	if sourceLang == "" {
		sourceLang = lang
	}
	sourceType := detail.TextSourceYouTubeSubtitle
	provider := "yt-dlp"
	if res.AutoCaption || strings.HasPrefix(prov.Kind, "auto_") ||
		prov.Kind == SubtitleProvenanceAutoUnknown {
		// The bounded auto-caption fallback ran because no configured or
		// manual track existed. Label it explicitly: the caller must not
		// mistake auto text for manual or Whisper output (ticket 16, P2-8).
		sourceType = detail.TextSourceYouTubeAutoCaption
		provider = "yt-dlp:auto-fallback"
	}

	return &detail.ResolvedTextBundle{
		LanguageCode:       lang,
		SourceLanguageCode: sourceLang,
		PlainText:          plain,
		Cues:               cues,
		SourceType:         sourceType,
		IsOriginal:         prov.IsOriginal,
		Provenance:         prov.Kind,
		Provider:           provider,
		ModelName:          "yt-auto",
		ModelVersion:       "",
		Confidence:         nil,
	}, nil
}
