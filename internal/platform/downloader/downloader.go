// Package downloader provides YouTube/social media download capabilities via yt-dlp.
//
// File layout (split by responsibility, July 2026):
//
//	downloader.go          core: struct, ProcessRunner port, constructor, request types
//	downloader_ytdlp.go    yt-dlp execution: Download / DownloadRange / DownloadSections
//	downloader_staging.go  staging + local files: path resolution and file:// copies
//	downloader_helpers.go  metadata + channel listing helpers
package downloader

import (
	"context"
	"fmt"
	"log"
	"math/rand"
	"regexp"
	"strings"
	"time"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
	"github.com/Marcuss-ops/PipelineGen/pkg/concurrent"

	"github.com/Marcuss-ops/PipelineGen/internal/platform/config"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/process"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/ytdlp"
)

// YTDLPDownloader handles YouTube/social media downloads via yt-dlp.
type YTDLPDownloader struct {
	path        string
	cookiesPath string
	// tempPath is the configured StorageConfig.TempPath() root. Short-lived
	// cross-process caches (yt-dlp info JSON) must live under this operator-
	// controlled root, never under a raw os.TempDir() call.
	tempPath   string
	cmdBuilder *ytdlp.CommandBuilder
	verifier   *ytdlp.OutputVerifier
	// ytMinSleepSeconds / ytMaxSleepSeconds pace YouTube downloads
	// (August 2026 rate-limit recovery). Production defaults 2/5; zero keeps
	// the legacy disabled path for manually-assembled test configs.
	ytMinSleepSeconds int
	ytMaxSleepSeconds int
	// sectionConcurrency bounds simultaneous yt-dlp section processes for a
	// single source. Zero keeps the conservative sequential behaviour for
	// test fixtures; production construction sets the bounded default.
	sectionConcurrency int
	// downloadTimeout is the per-command bound applied when a caller leaves
	// DownloadRequest.Timeout unset. It historically lived as a hardcoded
	// 10-minute literal in three places, which silently capped the size of a
	// time-range download the pipeline could ever complete; it is now the
	// configured VELOX_YOUTUBE_SECTION_DOWNLOAD_TIMEOUT_SECONDS value with the
	// same 10 minutes as its zero/default fallback.
	downloadTimeout time.Duration
	// ytGate is the shared IP budget gate (all NewYTDLP instances share one
	// process-global semaphore via ensureYouTubeGate). yt429Cooldown is the
	// per-process 429 pause armed by runYouTube.
	ytGate        concurrent.Semaphore
	yt429Cooldown time.Duration
	// videoPolicy is the CPU-fallback encoder policy for local section cuts
	// (mirror_sections.go cutSectionLocal). Resolved once from cfg.Video so
	// an operator-tuned codec/preset/CRF actually applies; zero-value configs
	// (tests) get the canonical defaults via WithDefaults, identical to the
	// previous VideoConfig{}.EncoderPolicy() literal.
	videoPolicy config.VideoEncoderPolicy
	// runner is the Pattern 0 port for executing external processes
	// (godlike/07 minimum-blast-radius + testability). The production
	// default is `defaultRunner{}` which wraps process.Run; tests inject
	// a `captureRunner` mock to capture argv without spawning yt-dlp.
	// See downloader_test.go for the canonical captureRunner pattern.
	runner ProcessRunner
	// transportSleep is a test seam for bounded transport retry backoff. The
	// production value is nil, which uses the context-aware real sleep.
	transportSleep func(context.Context, time.Duration) error
}

func (d *YTDLPDownloader) run(ctx context.Context, args []string, opts process.Options) (*process.Result, error) {
	return d.runner.Run(ctx, d.path, args, opts)
}

// isYouTubeURL reports whether the URL targets YouTube (the only host where
// the player-client fallback, sleep pacing and the global gate apply).
// ytsearch pseudo-URLs (ytsearch / ytsearch10: / ytsearchall:) are treated as
// YouTube because they drive YouTube extraction.
func isYouTubeURL(url string) bool {
	return strings.Contains(url, "youtube.com") ||
		strings.Contains(url, "youtu.be") ||
		strings.HasPrefix(url, "ytsearch")
}

// youtubeClientRetryableRe matches errors where another YouTube player client
// can produce a different set of formats or bypass a client-specific gate.
// Keep this classifier scoped to YouTube in isYouTubeClientRetryableError;
// generic HTTP errors and invalid URLs must not trigger a fallback ladder.
var youtubeClientRetryableRe = regexp.MustCompile(`(?i)` +
	`sign\s+in\s+to\s+confirm|not\s+a\s+bot|` +
	`page\s+needs\s+to\s+be\s+reloaded|` +
	`requested\s+format\s+is\s+not\s+available|no\s+video\s+formats\s+found|` +
	`(?:challenge|player)\s+(?:extraction|response)|` +
	`(?:googlevideo|youtube).*(?:403|forbidden)|(?:403|forbidden).*(?:googlevideo|youtube)`)

// isYouTubeClientRetryableError reports whether a failed YouTube invocation
// should try the next player client. process.Run embeds combined yt-dlp
// output in the error, so classification is based on the wrapped message.
func isYouTubeClientRetryableError(url string, err error) bool {
	return err != nil && isYouTubeURL(url) && youtubeClientRetryableRe.MatchString(err.Error())
}

// ytdlpClients returns the ordered attempt list: the canonical primary
// client first, then each configured fallback (deduplicated). At minimum it
// always contains the primary client so a misconfigured builder degrades to
// the pre-fallback behaviour (single attempt).
func (d *YTDLPDownloader) ytdlpClients() []string {
	var clients []string
	seen := make(map[string]bool)
	add := func(c string) {
		c = strings.TrimSpace(c)
		if c == "" || seen[c] {
			return
		}
		seen[c] = true
		clients = append(clients, c)
	}
	if d.cmdBuilder != nil {
		add(d.cmdBuilder.PrimaryYouTubePlayerClient())
		for _, c := range d.cmdBuilder.FallbackYouTubePlayerClients() {
			add(c)
		}
	}
	if len(clients) == 0 {
		return []string{"android_creator"}
	}
	return clients
}

// youtubeSleepIntervalArgs returns the yt-dlp random-sleep flags for YouTube
// downloads when pacing is enabled (min > 0). Max is clamped to at least min.
func (d *YTDLPDownloader) youtubeSleepIntervalArgs(url string) []string {
	if !isYouTubeURL(url) || d.ytMinSleepSeconds <= 0 {
		return nil
	}
	max := d.ytMaxSleepSeconds
	if max < d.ytMinSleepSeconds {
		max = d.ytMinSleepSeconds
	}
	return []string{
		"--min-sleep-interval", fmt.Sprintf("%d", d.ytMinSleepSeconds),
		"--max-sleep-interval", fmt.Sprintf("%d", max),
	}
}

// youtubeSectionSleepIntervalArgs returns the pacing flags for time-windowed
// (--download-sections) fetches: always nil.
//
// The min/max sleep exists to keep full-source and channel-scrape traffic
// from hammering a hot IP back-to-back. A section fetch is ONE bounded range
// that already pays the per-invocation overhead (JS challenge, format
// negotiation); the October 2026 measurement showed the 2-5s sleeps adding
// only dead time on this path (~9.3 MB/min on a 600s section). Retry pacing
// between fallback attempts is unchanged (sleepBetweenAttempts still applies
// between player-client attempts), so dropping the per-invocation sleep does
// not remove the backoff that protects the IP budget gate.
func (d *YTDLPDownloader) youtubeSectionSleepIntervalArgs() []string {
	return nil
}

// sleepBetweenAttempts waits a random duration in the configured [min,max]
// window before a fallback retry, so retries after a client error don't hammer
// a hot IP back-to-back. No-op when pacing is disabled.
//
// The wait is ctx-aware: this runs inside the download pipeline, which must
// remain cancellable, and the window can span many seconds. A cancelled
// context returns ctx.Err() immediately instead of pinning the worker slot for
// the whole pacing window (mirrors the canonical ctx-aware sleep used by the
// job worker lease loops).
func (d *YTDLPDownloader) sleepBetweenAttempts(ctx context.Context) error {
	if d.ytMinSleepSeconds <= 0 {
		return nil
	}
	max := d.ytMaxSleepSeconds
	if max < d.ytMinSleepSeconds {
		max = d.ytMinSleepSeconds
	}
	span := max - d.ytMinSleepSeconds + 1
	delay := d.ytMinSleepSeconds + rand.Intn(span)

	timer := time.NewTimer(time.Duration(delay) * time.Second)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// runWithClientFallback executes a yt-dlp command through buildArgs, which
// is called once per player-client attempt. The canonical client runs first;
// after a retryable YouTube client error each configured fallback client is
// tried with a random pacing delay in between. Non-retryable errors abort
// immediately (a different player client cannot fix a 404 or malformed request).
// The last result+error is returned once the client list is exhausted.
func (d *YTDLPDownloader) runWithClientFallback(ctx context.Context, url string, opts process.Options, buildArgs func(playerClient string) []string) (*process.Result, error) {
	clients := d.ytdlpClients()
	var lastResult *process.Result
	var lastErr error
	for i, client := range clients {
		if i > 0 {
			if err := d.sleepBetweenAttempts(ctx); err != nil {
				return lastResult, err
			}
		}
		result, err := d.runYouTube(ctx, url, buildArgs(client), opts)
		if err == nil {
			return result, nil
		}
		lastResult, lastErr = result, err
		if !isYouTubeClientRetryableError(url, err) || i == len(clients)-1 {
			return result, err
		}
		log.Printf("downloader: retryable YouTube client error with player client %q, retrying with %q (attempt %d/%d)", client, clients[i+1], i+1, len(clients))
	}
	return lastResult, lastErr
}

// ProcessRunner is the Pattern 0 port for executing external processes.
// godlike/06 SSOT: this port lives in the downloader package (mirrors
// the metadata/subtitle adapter's ProcessRunnerPort pattern); the
// canonical default implementation (defaultRunner) wraps process.Run.
// Tests inject a mock (captureRunner) to capture argv without spawning
// an actual subprocess.
type ProcessRunner interface {
	Run(ctx context.Context, name string, args []string, opts process.Options) (*process.Result, error)
}

// defaultRunner is the production ProcessRunner that delegates to
// process.Run. It is the canonical SSOT for "what the downloader
// actually executes in production" — tests that inject a different
// ProcessRunner are validating the argv contract, NOT the exec contract.
type defaultRunner struct{}

func (defaultRunner) Run(ctx context.Context, name string, args []string, opts process.Options) (*process.Result, error) {
	return process.Run(ctx, name, args, opts)
}

// Compile-time pin (godlike/06 SSOT): defaultRunner MUST satisfy the
// ProcessRunner port. Drift in the Run signature surfaces as a build
// failure rather than a runtime panic.
var _ ProcessRunner = defaultRunner{}

// NewYTDLP creates a new yt-dlp downloader.
// Blocco 5 (July 2026): constructs the shared ytdlp.CommandBuilder once
// so YouTube-specific args (cookies, JS runtime, extractor-args) are
// centralized instead of duplicated.
func NewYTDLP(cfg *config.Config) *YTDLPDownloader {
	path := cfg.External.ResolvedYtdlpPath()
	cookiesPath := cfg.External.ResolveYouTubeCookiesPath()
	minSleep, maxSleep := cfg.External.ResolvedYouTubeSleepSeconds()
	gateWidth := cfg.External.YoutubeGlobalConcurrency
	if gateWidth <= 0 {
		gateWidth = ytGateWidthDefault
	}
	cooldownSec := cfg.External.Youtube429CooldownSeconds
	if cooldownSec <= 0 {
		cooldownSec = int(ytCooldownDefault.Seconds())
	}
	sectionConcurrency := cfg.External.YoutubeSectionConcurrency
	if sectionConcurrency <= 0 {
		sectionConcurrency = ytSectionConcurrencyDefault
	}
	downloadTimeout := time.Duration(cfg.Jobs.YoutubeSectionDownloadTimeoutSeconds) * time.Second
	if downloadTimeout <= 0 {
		downloadTimeout = defaultDownloadTimeout
	}
	return &YTDLPDownloader{
		path:               path,
		cookiesPath:        cookiesPath,
		tempPath:           cfg.Storage.TempPath(),
		cmdBuilder:         ytdlp.NewCommandBuilder(cfg),
		verifier:           &ytdlp.OutputVerifier{},
		videoPolicy:        cfg.Video.EncoderPolicy(),
		ytMinSleepSeconds:  minSleep,
		ytMaxSleepSeconds:  maxSleep,
		sectionConcurrency: sectionConcurrency,
		downloadTimeout:    downloadTimeout,
		ytGate:             ensureYouTubeGate(gateWidth),
		yt429Cooldown:      time.Duration(cooldownSec) * time.Second,
		runner:             defaultRunner{},
	}
}

// defaultDownloadTimeout is the historical per-command bound: a caller that
// sets neither DownloadRequest.Timeout nor the config knob keeps exactly the
// previous 10-minute behaviour.
const defaultDownloadTimeout = 10 * time.Minute

// effectiveDownloadTimeout resolves the bound for one command: the request's
// explicit Timeout wins, then the configured value, then the historical
// default. A manually-assembled downloader (tests) has no configured value.
func (d *YTDLPDownloader) effectiveDownloadTimeout(requested time.Duration) time.Duration {
	if requested > 0 {
		return requested
	}
	if d != nil && d.downloadTimeout > 0 {
		return d.downloadTimeout
	}
	return defaultDownloadTimeout
}

// Path returns the configured yt-dlp binary path.
func (d *YTDLPDownloader) Path() string {
	return d.path
}

// DownloadRequest configures a download operation.
type DownloadRequest struct {
	URL              string
	OutputPath       string
	Format           string // e.g. "bv*[ext=mp4]+ba[ext=m4a]/b[ext=mp4]/best"
	MergeFormat      string // e.g. "mp4"
	NoPlaylist       bool
	DownloadSections []string // e.g. ["*00:01:20-00:01:35"]
	// VideoBlockCount is the total number of staging blocks planned for this
	// video. 1 disables the full-source section mirror: one sectioned network
	// fetch is cheaper than downloading the whole source for a single window.
	// 0 means "not declared" and keeps the historical mirror behavior.
	VideoBlockCount int
	// RequestedCoverageSeconds is the whole-video UNION of staged windows,
	// supplied by the staging planner. When >0 the mirror coverage gate uses
	// it instead of the single section carried by this request.
	RequestedCoverageSeconds float64
	// ReturnSourceWindows permits a cached full source to be returned with
	// certified absolute windows instead of encoding one intermediate file per
	// requested section. Callers must consume SourceWindow and perform their
	// canonical output operation themselves. Network fallback retains the
	// historical section-file behavior.
	ReturnSourceWindows bool
	ForceKeyframes      bool
	StreamCopy          bool // If true, force stream copy (fast but less precise)
	Timeout             time.Duration
	// UseCookies enables passing the configured YouTube cookie file to
	// yt-dlp (--cookies) when one is set. Cookies are needed for
	// age-restricted, members-only, or otherwise auth-required videos. The
	// canonical android_creator client supports cookies (July 2026 cutover),
	// so enabling them no longer disables the client or forces web-only
	// extraction; the configured player-client ladder still applies. Leave
	// false for public videos so account cookies are not sent unnecessarily.
	UseCookies bool
	// ReuseSectionMetadata opts a time-windowed YouTube fetch into the
	// process-local metadata cache (short TTL, invalidated on failure), so the
	// many blocks of one extraction share a single yt-dlp extraction instead of
	// paying the ~9s JS-challenge/player-API cost per block. Off by default so
	// callers that count invocations or test raw yt-dlp argv are unaffected.
	ReuseSectionMetadata bool
}

// DownloadedSegment represents a successfully downloaded segment.
type DownloadedSegment struct {
	Path  string
	Name  string
	Index int
	// SourceWindow is set only when Path names a certified full source rather
	// than a pre-cut section. Consumers must validate and apply the range.
	SourceWindow *media.SourceWindow
}
