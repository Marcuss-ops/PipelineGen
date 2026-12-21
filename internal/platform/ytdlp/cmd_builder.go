// Package ytdlp centralizes yt-dlp command construction and output verification.
// Both internal/platform/downloader (media retrieval) and
// internal/platform/youtube (metadata/search) depend on yt-dlp for
// different operations. This package provides the shared baseline so neither
// domain package duplicates path resolution, cookie handling, JS runtime
// setup, warning suppression, or extractor-arg selection.
//
// Blocco 5 (July 2026): extracted from downloader.go + ytdlp.go.
package ytdlp

import (
	"os"
	"strconv"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/platform/config"
)

// DefaultYouTubeFormatSelectors is the canonical yt-dlp `-f` selector — the
// single source of truth (godlike/06 SSOT) for every YouTube download path.
// Combined-first selection ensures downloaded clips contain an audio stream
// for transcription and subtitle generation. The progressive MP4 fallbacks
// cover videos that expose no separate audio format. Do NOT re-declare this
// literal elsewhere; both
// FormatArg and the processor downloader reference this constant so yt-dlp's
// "last -f wins" rule stays in lockstep. Verified against dtpF3BrSOto
// (2026-07-06) — previous bv*+ba-first order failed with "Requested format
// is not available".
const DefaultYouTubeFormatSelectors = "bv*[height<=1080][ext=mp4]+ba[ext=m4a]/b[height<=1080][ext=mp4]/best[height<=1080][ext=mp4]/best[ext=mp4]/best"

// DefaultYouTubeSectionFormatSelectors is the selector for time-windowed
// (--download-sections) downloads. It deliberately caps at the SAME height as
// DefaultYouTubeFormatSelectors (1080p) even though it fetches only a window:
// the published stock contract is 1920x1080, so a lower cap is not "enough
// resolution", it is an upscale baked into every published clip. The section
// path used to cap at 720p, which the cutter then scaled up to 1920x1080 —
// soft output that no downstream step can recover. The bandwidth argument for
// the cap is negligible here: a 40-second window is ~8 MiB at 1080p versus
// ~4 MiB at 720p, against the multiple GiB the same path used to fetch before
// it became sectioned. Keep both selectors height-aligned; the guard test
// (TestSectionFormatArg_NeverSelectsBelowTheOutputHeight) fails if this cap
// drifts below the canonical one.
//
// Codec preference (October 2026 GPU cutover): the leading alternatives pin
// H.264 (avc1) first, then VP9 (vp09) — both decode with GPU/NVDEC or cheap
// CPU paths — before the unconstrained fallback. The previous selector had no
// codec preference and matched AV1 (itag 399) on most sources, forcing a
// libdav1d software decode + re-encode (~500% CPU per job) inside every
// --force-keyframes-at-cuts section fetch. The trailing alternatives are
// unchanged so a source without avc1/vp09 still downloads instead of failing.
const DefaultYouTubeSectionFormatSelectors = "bv*[height<=1080][vcodec^=avc1][ext=mp4]+ba[ext=m4a]/bv*[height<=1080][vcodec^=vp09][ext=mp4]+ba[ext=m4a]/bv*[height<=1080][ext=mp4]+ba[ext=m4a]/b[height<=1080][ext=mp4]/best[height<=1080][ext=mp4]/best[ext=mp4]/best"

// canonicalYouTubePlayerClient is the player client used by BaseArgs for
// the first (primary) download attempt. Alternate clients from
// config.External.YoutubePlayerClientFallback are only tried after a
// retryable YouTube client error. This constant is the SOLE owner of the
// player_client= policy value; all consumers (BaseArgs, BaseArgsForClient,
// the downloader fallback loop) reference it instead of re-declaring the
// literal.
const canonicalYouTubePlayerClient = "android_creator"

// autoYouTubePlayerClient is the opt-out sentinel: emit no player_client
// extractor arg and let yt-dlp pick its default client set. Some videos expose
// no downloadable formats to every forced client (observed 2026-12-10 on
// 4C6p1AY95yg: android_creator/ios/web_creator/tv all returned "Requested
// format is not available", while the automatic selection returned 299+140).
const autoYouTubePlayerClient = "default"

func isAutoYouTubePlayerClient(client string) bool {
	switch strings.ToLower(strings.TrimSpace(client)) {
	case "", autoYouTubePlayerClient, "auto":
		return true
	default:
		return false
	}
}

// defaultYouTubePlayerClientFallback is the fallback order used when the
// config list is empty (deterministic default for manually-assembled
// configs that skip the loader). The primary client still runs first.
var defaultYouTubePlayerClientFallback = []string{"web_creator", "tv"}

// CommandBuilder centralizes yt-dlp CLI argument construction. The builder
// owns the resolved binary path plus the cookie and JS-runtime locations;
// callers append their operation-specific flags to BaseArgs or FormatArgs.
type CommandBuilder struct {
	Path                  string
	cookiesPath           string
	jsRuntimePath         string
	ytPlayerClientPrimary string
	ytPlayerClientList    []string
}

// NewCommandBuilder reads yt-dlp configuration from cfg.External.
// Path is resolved via cfg.External.ResolvedYtdlpPath(); cookies and JS
// runtime paths honour the same zero-value → default fallback that the
// pre-Bloco-5 callers applied independently. The YouTube player-client
// fallback list defaults to web_creator,tv when unset.
func NewCommandBuilder(cfg *config.Config) *CommandBuilder {
	if cfg == nil {
		cfg = &config.Config{}
	}
	cookiesPath := cfg.External.ResolveYouTubeCookiesPath()
	// Keep the process environment authoritative even when a partially
	// assembled config reaches this adapter (notably during worker boot).
	// This is the same canonical variable used by ResolveYouTubeCookiesPath.
	if strings.TrimSpace(cookiesPath) == "" {
		cookiesPath = strings.TrimSpace(os.Getenv("VELOX_YOUTUBE_COOKIES_FILE"))
	}
	jsRuntimePath := cfg.External.YouTubeJSRuntimePath
	if jsRuntimePath == "" {
		jsRuntimePath = "node"
	}
	primaryClient := strings.TrimSpace(cfg.External.YoutubePlayerClientPrimary)
	if primaryClient == "" {
		primaryClient = canonicalYouTubePlayerClient
	}
	return &CommandBuilder{
		Path:                  cfg.External.ResolvedYtdlpPath(),
		cookiesPath:           cookiesPath,
		jsRuntimePath:         jsRuntimePath,
		ytPlayerClientPrimary: primaryClient,
		ytPlayerClientList:    normalizeClientList(cfg.External.YoutubePlayerClientFallback),
	}
}

// normalizeClientList trims whitespace and drops empty or duplicate entries.
func normalizeClientList(in []string) []string {
	out := make([]string, 0, len(in))
	seen := make(map[string]bool, len(in))
	for _, c := range in {
		c = strings.TrimSpace(c)
		if c == "" || seen[c] {
			continue
		}
		seen[c] = true
		out = append(out, c)
	}
	return out
}

// PrimaryYouTubePlayerClient returns the configured first-try player client.
// "default" means "let yt-dlp choose" (no extractor override).
func (b *CommandBuilder) PrimaryYouTubePlayerClient() string {
	if b != nil && strings.TrimSpace(b.ytPlayerClientPrimary) != "" {
		return b.ytPlayerClientPrimary
	}
	return canonicalYouTubePlayerClient
}

// FallbackYouTubePlayerClients returns a copy of the alternate player
// clients tried after a retryable YouTube client error, in configured order. Never
// includes the primary client. Returns the built-in default list when the
// builder was constructed without a configured list.
func (b *CommandBuilder) FallbackYouTubePlayerClients() []string {
	list := b.ytPlayerClientList
	if len(list) == 0 {
		list = defaultYouTubePlayerClientFallback
	}
	out := make([]string, 0, len(list))
	out = append(out, list...)
	return out
}

// YouTubeCookiesConfigured reports whether the canonical resolver returned
// a path. It never stats or reads the cookie file.
func (b *CommandBuilder) YouTubeCookiesConfigured() bool {
	return b != nil && strings.TrimSpace(b.cookiesPath) != ""
}

// BaseArgs returns the common prefix args every yt-dlp call should include.
//
// The returned slice covers:
//   - --cookies <path>   (when useCookies is true and URL is YouTube)
//   - --js-runtime <path> + --remote-components ejs:github
//   - --no-warnings       (suppresses Python deprecation warnings on stderr)
//   - --extractor-args youtube:player_client=...  (canonical YouTube client)
//
// Callers MUST append their operation-specific flags (--dump-json,
// --flat-playlist, --download-sections, -f, -o, etc.) to the returned
// slice. The returned slice is freshly allocated and safe to mutate.
func (b *CommandBuilder) BaseArgs(url string, useCookies bool) []string {
	return b.BaseArgsForClient(url, useCookies, canonicalYouTubePlayerClient)
}

// BaseArgsForClient is like BaseArgs but selects the given YouTube player
// client for the --extractor-args pair. Used by the downloader fallback
// loop (internal/platform/downloader) to re-run a bot-checked
// download with an alternate client. A blank playerClient resolves to the
// canonical client. For non-YouTube URLs the extractor-args pair is never
// emitted, exactly like BaseArgs.
func (b *CommandBuilder) BaseArgsForClient(url string, useCookies bool, playerClient string) []string {
	var args []string
	isYouTube := strings.Contains(url, "youtube.com") || strings.Contains(url, "youtu.be")

	if isYouTube {
		if useCookies && b.cookiesPath != "" {
			args = append(args, "--cookies", b.cookiesPath)
		}
		if b.jsRuntimePath != "" {
			args = append(args, "--js-runtime", b.jsRuntimePath)
			args = append(args, "--remote-components", "ejs:github")
		}
	}

	// Suppress Python deprecation warnings that contaminate stderr
	args = append(args, "--no-warnings")

	if isYouTube {
		if playerClient == "" {
			playerClient = canonicalYouTubePlayerClient
		}
		// The downloader selects one client for each attempt. The primary
		// attempt and configured fallbacks are all routed through this single
		// extractor-args pair — except the auto sentinel, which must emit no
		// override at all so yt-dlp can choose a client that exposes formats.
		if !isAutoYouTubePlayerClient(playerClient) {
			args = append(args, "--extractor-args", "youtube:player_client="+playerClient)
		}
	}

	return args
}

// EnvConcurrentFragments is the optional operator override for the yt-dlp
// native fragment concurrency (PIPELINEGEN_YTDLP_CONCURRENT_FRAGMENTS).
const EnvConcurrentFragments = "PIPELINEGEN_YTDLP_CONCURRENT_FRAGMENTS"

// defaultConcurrentFragments parallelizes the native fragment downloader
// (--concurrent-fragments, alias -N): the canonical selectors pick DASH
// (bv*+ba) segmented formats, and yt-dlp's native downloader fetches those
// fragments serially without -N. The stock path measured ~7.7h/week of
// YouTube download wall; fragment concurrency is the documented 2-4x lever
// for segmented sources. When aria2c takes over the full-source download
// (downloader.addExternalDownloaderArgs) the flag is inert — it only governs
// the NATIVE downloader — so it is safe to always append.
const defaultConcurrentFragments = 4

// ConcurrentFragmentsArg returns the --concurrent-fragments pair. Width 4 by
// default; the env override is clamped to 1..16 so a typo can neither disable
// the concurrency (0/negative) nor open an abusive hammer.
func (b *CommandBuilder) ConcurrentFragmentsArg() []string {
	return concurrentFragmentsArg(EnvConcurrentFragments, defaultConcurrentFragments)
}

// EnvSectionConcurrentFragments is the operator override for fragment
// concurrency on time-windowed (--download-sections) fetches
// (PIPELINEGEN_YTDLP_SECTION_CONCURRENT_FRAGMENTS).
//
// Section fetches are bounded ranges, not channel scrapes: they carry no
// ban risk from parallelism, and the October 2026 measurement showed a
// single 600s section crawling at ~9.3 MB/min with width 4 + sleep pacing.
// Width 8 by default; clamped to 1..16 like the full-source variant.
const EnvSectionConcurrentFragments = "PIPELINEGEN_YTDLP_SECTION_CONCURRENT_FRAGMENTS"

const defaultSectionConcurrentFragments = 8

// SectionConcurrentFragmentsArg returns the --concurrent-fragments pair for
// sectioned downloads. Falls back to ConcurrentFragmentsArg's env knob when
// the section-specific one is unset, so a single operator override still
// governs every path.
func (b *CommandBuilder) SectionConcurrentFragmentsArg() []string {
	if strings.TrimSpace(os.Getenv(EnvSectionConcurrentFragments)) != "" {
		return concurrentFragmentsArg(EnvSectionConcurrentFragments, defaultSectionConcurrentFragments)
	}
	if strings.TrimSpace(os.Getenv(EnvConcurrentFragments)) != "" {
		return concurrentFragmentsArg(EnvConcurrentFragments, defaultConcurrentFragments)
	}
	return []string{"--concurrent-fragments", strconv.Itoa(defaultSectionConcurrentFragments)}
}

func concurrentFragmentsArg(envKey string, fallback int) []string {
	width := fallback
	if raw := strings.TrimSpace(os.Getenv(envKey)); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil {
			width = parsed
		}
	}
	if width < 1 {
		width = 1
	}
	if width > 16 {
		width = 16
	}
	return []string{"--concurrent-fragments", strconv.Itoa(width)}
}

// EnvHWAccel is the operator knob for GPU-accelerated decode inside the
// yt-dlp-driven ffmpeg step (PIPELINEGEN_YTDLP_HWACCEL). Values are passed
// through as the ffmpeg -hwaccel argument ("cuda" on the RTX A4000 host,
// "auto" is the portable default); "off" disables the flag so CPU-only
// hosts keep byte-identical argv.
//
// Placement note (verified against yt-dlp 2026.8.19
// downloader/external.py:511): the ffmpeg_i: prefix routes the flag to the
// INPUT side (before -i), the only position where -hwaccel is valid. The
// native DASH/HLS downloader ignores downloader-args entirely, so on the
// common path this flag is inert — it only helps when the external ffmpeg
// downloader owns the fetch. Zero regression surface by construction.
const EnvHWAccel = "PIPELINEGEN_YTDLP_HWACCEL"

// EnvSectionHTTPChunkBytes is the operator knob for the ffmpeg HTTP request
// chunk size used by time-windowed downloads (PIPELINEGEN_YTDLP_SECTION_HTTP_CHUNK_BYTES).
const EnvSectionHTTPChunkBytes = "PIPELINEGEN_YTDLP_SECTION_HTTP_CHUNK_BYTES"

// defaultSectionHTTPChunkBytes is the bounded Range size ffmpeg asks for.
//
// Why 4 MiB (measured against googlevideo 2026-12-21): Googlevideo throttles
// an HTTP response larger than a few MiB — and every open-ended Range
// ("bytes=0-", which is what ffmpeg sends on its own) — to roughly the
// stream's playback bitrate (~155 KiB/s for a 1080p DASH file). A bounded
// Range at or below ~5 MiB is served at full speed (5-9 MiB/s measured).
// ffmpeg's -request_size splits the input into bounded Range requests, which
// turned a 40s section fetch from 25s/23s into 0.5-0.7s with byte-identical
// output. 4 MiB stays under the threshold with margin.
const defaultSectionHTTPChunkBytes = 4 << 20

// sectionHTTPChunkBytes resolves the bounded HTTP Range size for ffmpeg
// section downloads. Unset/invalid keeps the 4 MiB default; an explicit
// "off"/"0"/"disabled" returns 0 and omits the Range flags entirely (rollback
// switch for an ffmpeg build that predates -request_size, e.g. 7.0.2-static).
func sectionHTTPChunkBytes() int {
	raw := strings.TrimSpace(os.Getenv(EnvSectionHTTPChunkBytes))
	if raw == "" {
		return defaultSectionHTTPChunkBytes
	}
	switch strings.ToLower(raw) {
	case "off", "0", "disabled":
		return 0
	}
	if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 {
		return parsed
	}
	return defaultSectionHTTPChunkBytes
}

// SectionInputDownloaderArgs returns the --downloader-args pair for the INPUT
// side of a yt-dlp-driven ffmpeg section fetch:
//
//   - --hwaccel <method> when enabled (GPU input decode; inert on the native
//     downloader, decisive when ffmpeg owns the fetch)
//   - -request_size <bytes> with -multiple_requests 1 so ffmpeg splits the
//     fetch into bounded Range requests instead of an open-ended stream the
//     CDN throttles to realtime (see defaultSectionHTTPChunkBytes)
//
// Always returns a pair: the Range flags apply even when hwaccel is disabled,
// because the throttle is a property of the CDN, not of the decoder.
func (b *CommandBuilder) SectionInputDownloaderArgs() []string {
	parts := make([]string, 0, 6)
	method := strings.TrimSpace(os.Getenv(EnvHWAccel))
	if method == "" {
		method = "auto"
	}
	if !strings.EqualFold(method, "off") {
		parts = append(parts, "-hwaccel", method)
	}
	if chunk := sectionHTTPChunkBytes(); chunk > 0 {
		parts = append(parts, "-request_size", strconv.Itoa(chunk), "-multiple_requests", "1")
	}
	if len(parts) == 0 {
		return nil
	}
	return []string{"--downloader-args", "ffmpeg_i:" + strings.Join(parts, " ")}
}

// FormatArg returns the -f format string for YouTube downloads when addFormat
// is true. Callers that need format selection (downloader) append this;
// metadata-only callers (--dump-json) skip it.
func (b *CommandBuilder) FormatArg(addFormat bool) []string {
	if !addFormat {
		return nil
	}
	// Reference the canonical constant — see DefaultYouTubeFormatSelectors
	// godoc for the full rationale. Duplicating the literal here would
	// drift from the processor's selector the next time one side is edited.
	return []string{
		"-f", DefaultYouTubeFormatSelectors,
	}
}

// SectionFormatArg returns the bounded selector used by time-windowed stock
// downloads. It intentionally has a separate method so full downloads keep
// the canonical 1080p contract.
func (b *CommandBuilder) SectionFormatArg(addFormat bool) []string {
	if !addFormat {
		return nil
	}
	return []string{"-f", DefaultYouTubeSectionFormatSelectors}
}
