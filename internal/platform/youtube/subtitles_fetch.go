// Package youtube — subtitles_fetch.go is the download/cache-lookup
// leaf of the 5-file subtitle split. It owns ONLY the yt-dlp
// subprocess invocation + cached-VTT read; no parsing, no language
// normalization, no priority-chain logic.
//
// godlike/06 SSOT (one canonical owner per fact):
//   - The yt-dlp argv prefix lives in
//     internal/platform/ytdlp/cmd_builder.go::BaseArgs. This
//     leaf DELEGATES to a.cmdBuilder.BaseArgs so the canonical
//     --cookies / --js-runtime / --remote-components / --extractor-args
//     prefix is preserved verbatim (regression guard for the
//     n-challenge + age-restricted case that PR-SUBTITLES-BASEARGS-
//     MIGRATION closes).
//   - The priority chain (payload → DB → manual subs → auto subs
//     → Whisper) live elsewhere — the application-layer
//     orchestrator (text_track_resolver.go::AcquireSegmentText,
//     commit c0bae1612). This leaf does NOT decide fallback; the
//     facade's FetchSegmentSubtitles interprets the "no VTT
//     landed" outcome and signals the orchestrator via the
//     canonical (nil, nil) sentinel (subtitles_fallback.go).
//
// godlike/06 SSOT wiring (corrected Aug 2026): this adapter IS wired
// in the production composition root. build_bundles_domain_media.go
// constructs the concrete *ytinfra.SubtitleFetcherAdapter and wires it
// into (1) TextTrackResolver.Subtitles (acquisition priorities 3+4),
// (2) youtube.ServiceAdapterDeps.SubtitleFetcher, and (3)
// DomainBundle.SubtitleFetcher, which composition.go threads into the
// backfill AcquireService. The separate
// platformyoutube.YTDLPSubtitleAdapter
// (internal/platform/youtube/ytdlp_subtitles.go) is a distinct adapter
// scoped to the channel-monitor scheduler path (lifecycle_scheduler.go)
// — not the clip acquisition chain.
package youtube

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// FetchFullVTT downloads the auto-generated transcript for videoURL
// via yt-dlp --write-auto-subs, returns the cached entries as
// []TimedEntry. If no transcript is available the function returns
// (nil, nil) without error so the facade can surface the canonical
// (nil, nil) fallback sentinel (the application-layer orchestrator
// then falls through to Whisper).
//
// PR-SUBTITLES-BASEARGS-MIGRATION (2026-07-06): delegate the
// canonical yt-dlp argv prefix to a.cmdBuilder.BaseArgs. Pre-PR
// this slice manually appended --no-warnings and bypassed the
// helper entirely, dropping --cookies (required for n-challenge +
// age-restricted videos), --js-runtime + --remote-components
// ejs:github (required for node-based signature resolution), and
// --extractor-args youtube:player_client=web,android (the f3f1ee90
// web-first policy). Mirror metadata.go: BaseArgs returns the
// prefix WITHOUT the URL, so the URL is appended at the end
// alongside the -o output template (yt-dlp accepts global options
// before OR after the positional URL).
func (a *SubtitleFetcherAdapter) FetchFullVTT(ctx context.Context, videoURL string) ([]TimedEntry, error) {
	res, err := a.fetchVTTPath(ctx, videoURL, a.langs, "")
	if err != nil || res.Path == "" {
		return nil, err
	}
	return ParseVTTEntries(res.Path, 0, 0)
}

// fetchedSubtitle is the resolved cache file plus its provenance. AutoCaption
// is true only when the bounded second (auto-subs) attempt produced the file.
type fetchedSubtitle struct {
	Path        string
	Language    string
	AutoCaption bool
	Provenance  subtitleProvenanceRecord
}

func (a *SubtitleFetcherAdapter) fetchedWithProvenance(videoID, path, lang string, auto bool) fetchedSubtitle {
	prov := resolveSubtitleProvenance(a.cacheDir, videoID, path, lang, auto)
	return fetchedSubtitle{Path: path, Language: lang, AutoCaption: auto, Provenance: prov}
}

// fetchVTTPath is the single download policy for both public entry points:
//
//  1. configured/manual languages, with the canonical BaseArgs prefix;
//  2. if nothing landed, ONE bounded auto-caption attempt (--sub-langs all,
//     max 10 files) so a clip whose language is outside media.multilingual
//     still gets a transcript instead of a 404 (ticket 16, P2-8).
//
// Resolution after a run always prefers a configured language, then the first
// alphabetical <id>.<lang>.vtt, labelled with its real filename language.
func (a *SubtitleFetcherAdapter) fetchVTTPath(ctx context.Context, videoURL, langs, explicitLang string) (fetchedSubtitle, error) {
	if a.cacheDir == "" {
		return fetchedSubtitle{}, fmt.Errorf("subtitles: cacheDir is required")
	}
	if videoURL == "" {
		return fetchedSubtitle{}, fmt.Errorf("subtitles: videoURL is required")
	}
	id := extractIDFromURL(videoURL)
	effectiveLangs := filterCompatibleLangs(langs, explicitLang)

	// The gate is the CONFIGURED-language lookup, not the plain lookup: a
	// leftover VTT in a language outside media.multilingual (an older run
	// with a different CSV, a hand-placed file) must not convince the
	// adapter that the requested language is already on disk — otherwise
	// the configured language is never downloaded and the clip ships
	// whatever happened to be cached, labelled as if it were the
	// configured one. With an explicit language request only compatible
	// candidates (and never an unlabelled legacy bare file) are eligible.
	if cachedPath, ok := a.resolveCompatibleCachedVTT(id, effectiveLangs, explicitLang); ok {
		lang := vttLanguageToken(id, cachedPath)
		return a.fetchedWithProvenance(id, cachedPath, lang, false), nil
	}
	if err := os.MkdirAll(a.cacheDir, 0o755); err != nil {
		return fetchedSubtitle{}, fmt.Errorf("subtitles: mkdir cache: %w", err)
	}
	args := a.cmdBuilder.BaseArgs(videoURL, a.useCookies)
	args = append(args,
		"--write-auto-subs",
		"--write-subs",
		"--write-info-json",
		"--skip-download",
		"--sub-langs", effectiveLangs,
		"--sub-format", "vtt",
		"--convert-subs", "vtt",
	)
	args = append(args, videoURL)
	args = append(args, "-o", filepath.Join(a.cacheDir, "%(id)s.%(ext)s"))
	_, stderr, runErr := a.runner.Run(ctx, a.ytdlpPath, args)
	if cachedPath, ok := a.resolveCompatibleCachedVTT(id, effectiveLangs, explicitLang); ok {
		lang := vttLanguageToken(id, cachedPath)
		return a.fetchedWithProvenance(id, cachedPath, lang, false), nil
	}
	if cachedPath, lang, ok := a.resolveCachedVTT(id, explicitLang); ok {
		return a.fetchedWithProvenance(id, cachedPath, lang, false), nil
	}
	// A non-zero yt-dlp run with no VTT is NOT the same as "no captions":
	// bot-check, expired cookies and n-challenge failures used to be dropped
	// here and surfaced as a 404 "no captions" (ticket 19). Preserve the
	// acquisition error; keep the genuine no-subtitles exit silent.
	if fail := subtitleRunFailure(runErr, stderr); fail != nil {
		return fetchedSubtitle{}, fail
	}

	// Second attempt: AUTO captions only, bounded. One run, at most 10
	// files, same cache dir. No --write-subs: a manual track was already
	// searched above. Nothing is written outside cacheDir. An explicit
	// language request restricts the fallback to compatible languages.
	autoSubLangs := "all"
	if strings.TrimSpace(explicitLang) != "" {
		autoSubLangs = explicitLang
	}
	autoArgs := a.cmdBuilder.BaseArgs(videoURL, a.useCookies)
	autoArgs = append(autoArgs,
		"--write-auto-subs",
		"--write-info-json",
		"--skip-download",
		"--sub-langs", autoSubLangs,
		"--sub-format", "vtt",
		"--convert-subs", "vtt",
		"--max-downloads", "10",
	)
	autoArgs = append(autoArgs, videoURL)
	autoArgs = append(autoArgs, "-o", filepath.Join(a.cacheDir, "%(id)s.%(ext)s"))
	_, autoStderr, autoErr := a.runner.Run(ctx, a.ytdlpPath, autoArgs)
	if path, lang, ok := a.resolveCachedVTT(id, explicitLang); ok {
		return a.fetchedWithProvenance(id, path, lang, true), nil
	}
	if fail := subtitleRunFailure(autoErr, autoStderr); fail != nil {
		return fetchedSubtitle{}, fail
	}
	return fetchedSubtitle{}, nil
}

// subtitleRunFailure converts a yt-dlp subtitle run into the canonical
// outcome: nil when the tool genuinely found no subtitles, a typed error
// otherwise. The stderr tail is preserved (truncated) so the transcript
// handler can classify auth_required vs acquisition_failed (ticket 19).
func subtitleRunFailure(runErr error, stderr string) error {
	low := strings.ToLower(stderr)
	if strings.Contains(low, "has no subtitles") ||
		strings.Contains(low, "no subtitles") ||
		strings.Contains(low, "no automatic captions") {
		return nil
	}
	if runErr == nil {
		return nil
	}
	tail := strings.TrimSpace(stderr)
	if len(tail) > 500 {
		tail = tail[:500]
	}
	if tail == "" {
		return fmt.Errorf("subtitles: yt-dlp failed: %w", runErr)
	}
	return fmt.Errorf("subtitles: yt-dlp failed: %w: %s", runErr, tail)
}

// splitLangs splits the configured BCP-47 CSV into trimmed, non-empty
// entries (order preserved — it mirrors the --sub-langs preference order).
func splitLangs(langs string) []string {
	if strings.TrimSpace(langs) == "" {
		return nil
	}
	parts := strings.Split(langs, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// resolveCachedVTT locates the VTT file yt-dlp ACTUALLY wrote for videoID
// and returns the language token embedded in its filename ("" for the bare
// legacy <id>.vtt).
//
// yt-dlp always inserts the track language into a subtitle filename, so the
// canonical `-o %(id)s.%(ext)s` invocation produces `<id>.<lang>.vtt`
// (observed: `506AyzC7d-k.it.vtt`, `506AyzC7d-k.it-orig.vtt`,
// `506AyzC7d-k.fr.vtt`) and NEVER the bare `<id>.vtt`. Probing only for
// `<id>.vtt` reported a successful --skip-download fetch as "no captions" and
// silently fell through to Whisper — i.e. the transcript capability never
// found the subtitles it had just downloaded.
//
// Preference order: the bare `<id>.vtt` (legacy / hand-placed), then one file
// per configured language including its `-orig` variant, then any
// `<id>.*.vtt` (deterministic alphabetical choice) so a track whose language
// is outside the configured CSV is still surfaced rather than dropped — and
// NOW its OWN filename language is reported with it, never the configured
// one (the facade labels the bundle from this token: see subtitleLanguageFor).
//
// The returned token is raw ("it", "pt-BR", "zh-Hans", "it-orig"); mapping
// it to BCP-47 is the facade's job, not this leaf's.
func (a *SubtitleFetcherAdapter) resolveCachedVTT(videoID string, explicitLang ...string) (string, string, bool) {
	if videoID == "" || a.cacheDir == "" {
		return "", "", false
	}
	explicit := ""
	if len(explicitLang) > 0 {
		explicit = strings.TrimSpace(explicitLang[0])
	}
	if explicit != "" {
		langs := filterCompatibleLangs(a.langs, explicit)
		if p, ok := a.resolveCompatibleCachedVTT(videoID, langs, explicit); ok {
			return p, vttLanguageToken(videoID, p), true
		}
		matches, _ := filepath.Glob(filepath.Join(a.cacheDir, videoID+".*.vtt"))
		sort.Strings(matches)
		for _, p := range matches {
			token := vttLanguageToken(videoID, p)
			if token != "" && subtitleLanguageCompatible(explicit, token) {
				return p, token, true
			}
		}
		return "", "", false
	}
	if p, ok := a.resolveCachedConfiguredVTT(videoID); ok {
		return p, vttLanguageToken(videoID, p), true
	}
	matches, _ := filepath.Glob(filepath.Join(a.cacheDir, videoID+".*.vtt"))
	if len(matches) > 0 {
		sort.Strings(matches)
		return matches[0], vttLanguageToken(videoID, matches[0]), true
	}
	return "", "", false
}

// resolveCompatibleCachedVTT limits cache lookup to languages compatible with
// an explicit request. A bare legacy <id>.vtt has no language token and is not
// accepted when the caller requires a specific language.
func (a *SubtitleFetcherAdapter) resolveCompatibleCachedVTT(videoID, langs, explicitLang string) (string, bool) {
	if strings.TrimSpace(explicitLang) == "" {
		return a.resolveConfiguredVTTIn(videoID, langs)
	}
	if videoID == "" || a.cacheDir == "" {
		return "", false
	}
	for _, lang := range splitLangs(langs) {
		if !subtitleLanguageCompatible(explicitLang, lang) {
			continue
		}
		for _, cand := range []string{
			filepath.Join(a.cacheDir, videoID+"."+lang+".vtt"),
			filepath.Join(a.cacheDir, videoID+"."+lang+"-orig.vtt"),
		} {
			if fileExists(cand) {
				return cand, true
			}
		}
	}
	for _, lang := range splitLangs(langs) {
		if !subtitleLanguageCompatible(explicitLang, lang) {
			continue
		}
		matches, _ := filepath.Glob(filepath.Join(a.cacheDir, videoID+"."+lang+"-*.vtt"))
		sort.Strings(matches)
		if len(matches) > 0 {
			return matches[0], true
		}
	}
	return "", false
}

// resolveCachedConfiguredVTT is the CONFIGURED-language lookup: the bare
// legacy <id>.vtt or a language-suffixed file matching the media.multilingual
// CSV (in order, including the -orig variant). It gates the yt-dlp run in
// FetchFullVTT: an out-of-config leftover must never look like "the
// requested language is already cached".
func (a *SubtitleFetcherAdapter) resolveCachedConfiguredVTT(videoID string) (string, bool) {
	return a.resolveConfiguredVTTIn(videoID, a.langs)
}

func (a *SubtitleFetcherAdapter) resolveConfiguredVTTIn(videoID, langs string) (string, bool) {
	if videoID == "" || a.cacheDir == "" {
		return "", false
	}
	if bare := filepath.Join(a.cacheDir, videoID+".vtt"); fileExists(bare) {
		return bare, true
	}
	for _, lang := range splitLangs(langs) {
		for _, cand := range []string{
			filepath.Join(a.cacheDir, videoID+"."+lang+".vtt"),
			filepath.Join(a.cacheDir, videoID+"."+lang+"-orig.vtt"),
		} {
			if fileExists(cand) {
				return cand, true
			}
		}
	}
	return "", false
}

var subtitleLanguageTokenRE = regexp.MustCompile(`^[a-zA-Z]{2,3}(-[a-zA-Z0-9]+)+$|^[a-zA-Z]{2,3}$`)

// AvailableSubtitleLanguages lists the tracks yt-dlp reports for videoURL
// (--list-subs is metadata only, no download). It is a best-effort DIAGNOSTIC
// for the transcript 404: a failure returns an empty list, never an error that
// would mask the real "no transcript" verdict.
func (a *SubtitleFetcherAdapter) AvailableSubtitleLanguages(ctx context.Context, videoURL string) []string {
	if a.cacheDir == "" || videoURL == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	args := a.cmdBuilder.BaseArgs(videoURL, a.useCookies)
	args = append(args, "--list-subs", videoURL)
	stdout, _, err := a.runner.Run(ctx, a.ytdlpPath, args)
	if err != nil {
		return nil
	}
	seen := make(map[string]struct{})
	out := make([]string, 0, 8)
	for _, line := range strings.Split(stdout, "\n") {
		fields := strings.Fields(strings.TrimSpace(line))
		if len(fields) == 0 {
			continue
		}
		code := fields[0]
		if !subtitleLanguageTokenRE.MatchString(code) {
			continue
		}
		low := strings.ToLower(code)
		if _, ok := seen[low]; ok {
			continue
		}
		seen[low] = struct{}{}
		out = append(out, low)
	}
	sort.Strings(out)
	return out
}

// fetchLangPreference prefixes the requested language to the configured
// preference. It lets the transcript endpoint honour ?language= without
// changing the shared SubtitleFetcher port (optional interface on the
// handler).
func fetchLangPreference(requested, configured string) string {
	requested = strings.TrimSpace(requested)
	if requested == "" {
		return configured
	}
	for _, lang := range splitLangs(configured) {
		if strings.EqualFold(lang, requested) {
			// Explicit ?language= wins: put it first even when it is already
			// part of the configured CSV. resolveConfiguredVTTIn also probes
			// the `-orig` variant, so `en` finds `en-orig` without a second
			// request (ticket 19).
			return requested + "," + configured
		}
	}
	if strings.TrimSpace(configured) == "" {
		return requested
	}
	return requested + "," + configured
}

// vttLanguageToken extracts the language token yt-dlp inserted into
// `<id>.<lang>.vtt` (dropping the optional `-orig` suffix). Returns "" for
// the bare <id>.vtt, whose name carries no language at all.
func vttLanguageToken(videoID, path string) string {
	base := strings.TrimSuffix(filepath.Base(path), ".vtt")
	if base == videoID {
		return ""
	}
	return strings.TrimSuffix(strings.TrimPrefix(base, videoID+"."), "-orig")
}

// fileExists reports whether path is an existing regular file.
func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// SliceSubtitles reads the cached VTT for videoID, applies the
// rolling dedup pass via ParseVTTFile, filters to [startSec, endSec],
// writes the cleaned text to outputPath. (No priority-chain logic;
// this is a leaf operation.)
func (a *SubtitleFetcherAdapter) SliceSubtitles(_ context.Context, videoID string, startSec, endSec int, outputPath string) error {
	if a.cacheDir == "" {
		return fmt.Errorf("subtitles: cacheDir is required")
	}
	if outputPath == "" {
		return fmt.Errorf("subtitles: outputPath is required")
	}
	vttPath, _, found := a.resolveCachedVTT(videoID)
	if !found {
		if writeErr := os.WriteFile(outputPath, []byte{}, 0o644); writeErr != nil {
			return fmt.Errorf("subtitles: write empty transcript at %s: %w", outputPath, writeErr)
		}
		if endSec > startSec {
			return fmt.Errorf("subtitles: no cached VTT for %s in %s", videoID, a.cacheDir)
		}
		return nil
	}
	text, err := ParseVTTFile(vttPath, float64(startSec), float64(endSec))
	if err != nil {
		return fmt.Errorf("subtitles: parse %s: %w", vttPath, err)
	}
	return os.WriteFile(outputPath, []byte(text), 0o644)
}
