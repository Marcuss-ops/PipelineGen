// Package toolchain verifies the ffmpeg/ffprobe pair the pipeline actually
// runs. A stale probe silently changes assembly decisions (the 2022 build
// reports field_order=unknown for progressive files), so startup fails closed
// instead of discovering the drift on the next ingest.
package toolchain

import (
	"context"
	_ "embed"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// progressiveFixture is a 1-frame H.264 MP4. It is embedded so the check does
// not depend on a repository-relative testdata path or on the operator's
// working directory. The bytes are tiny (1.7 KB) and carry no content.
//
//go:embed testdata/progressive.mp4
var progressiveFixture []byte

const (
	// minMajor is the oldest ffmpeg major version whose probe reports the
	// field order the assembly gate needs. The build date is not enough: a
	// 5.x build can still be the stale Ubuntu package, so the field-order
	// probe on the embedded fixture is the real verdict.
	minMajor = 5

	commandTimeout = 20 * time.Second
	progressive    = "progressive"
)

// Info is the verified toolchain identity published on /health.
type Info struct {
	Checked        bool   `json:"checked"`
	FFmpegPath     string `json:"ffmpeg_path"`
	FFprobePath    string `json:"ffprobe_path"`
	FFmpegVersion  string `json:"ffmpeg_version"`
	FFprobeVersion string `json:"ffprobe_version"`
	FieldOrder     string `json:"field_order"`
	CheckedAt      string `json:"checked_at"`
}

// Runner executes one command and returns its combined output. It exists so
// the verification policy is testable without the host's ffmpeg.
type Runner func(ctx context.Context, name string, args ...string) ([]byte, error)

var (
	currentMu sync.RWMutex
	current   Info

	runCommand Runner = defaultRunner
)

func defaultRunner(ctx context.Context, name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, commandTimeout)
	defer cancel()
	return exec.CommandContext(ctx, name, args...).CombinedOutput()
}

// Verify checks the pair, records Info as the process toolchain and returns
// it. Any failure is an error: callers at startup must not degrade silently.
func Verify(ctx context.Context, ffmpegPath, ffprobePath string) (Info, error) {
	return verifyWith(ctx, ffmpegPath, ffprobePath, runCommand, progressiveFixture)
}

func verifyWith(ctx context.Context, ffmpegPath, ffprobePath string, run Runner, fixture []byte) (Info, error) {
	ffmpegPath = strings.TrimSpace(ffmpegPath)
	if ffmpegPath == "" {
		ffmpegPath = "ffmpeg"
	}
	ffprobePath = strings.TrimSpace(ffprobePath)
	if ffprobePath == "" {
		ffprobePath = deriveFFprobePath(ffmpegPath)
	}
	if run == nil {
		return Info{}, fmt.Errorf("toolchain: runner is nil")
	}

	ffmpegVersion, err := probeVersion(ctx, run, ffmpegPath)
	if err != nil {
		return Info{}, fmt.Errorf("toolchain: ffmpeg %q: %w", ffmpegPath, err)
	}
	ffprobeVersion, err := probeVersion(ctx, run, ffprobePath)
	if err != nil {
		return Info{}, fmt.Errorf("toolchain: ffprobe %q: %w", ffprobePath, err)
	}
	if err := requireMinimumVersion("ffmpeg", ffmpegVersion); err != nil {
		return Info{}, err
	}
	if err := requireMinimumVersion("ffprobe", ffprobeVersion); err != nil {
		return Info{}, err
	}

	dir, err := os.MkdirTemp("", "velox-toolchain-")
	if err != nil {
		return Info{}, fmt.Errorf("toolchain: create probe fixture: %w", err)
	}
	defer func() { _ = os.RemoveAll(dir) }()
	fixturePath := filepath.Join(dir, "progressive.mp4")
	if err := os.WriteFile(fixturePath, fixture, 0o600); err != nil {
		return Info{}, fmt.Errorf("toolchain: write probe fixture: %w", err)
	}

	raw, err := run(ctx, ffprobePath,
		"-v", "error",
		"-select_streams", "v:0",
		"-show_entries", "stream=field_order",
		"-of", "default=nw=1:nk=1",
		fixturePath,
	)
	if err != nil {
		return Info{}, fmt.Errorf("toolchain: ffprobe fixture probe failed: %w (output: %s)", err, strings.TrimSpace(string(raw)))
	}
	fieldOrder := strings.ToLower(strings.TrimSpace(string(raw)))
	if fieldOrder != progressive {
		return Info{}, fmt.Errorf(
			"toolchain: ffprobe %q reports field_order=%q on a progressive fixture; expected %q — the probe is stale and would corrupt assembly metadata (use /usr/local/bin/ffmpeg and /usr/local/bin/ffprobe)",
			ffprobePath, fieldOrder, progressive,
		)
	}

	info := Info{
		Checked:        true,
		FFmpegPath:     ffmpegPath,
		FFprobePath:    ffprobePath,
		FFmpegVersion:  ffmpegVersion,
		FFprobeVersion: ffprobeVersion,
		FieldOrder:     fieldOrder,
		CheckedAt:      time.Now().UTC().Format(time.RFC3339),
	}
	currentMu.Lock()
	current = info
	currentMu.Unlock()
	return info, nil
}

func probeVersion(ctx context.Context, run Runner, binary string) (string, error) {
	raw, err := run(ctx, binary, "-version")
	if err != nil {
		return "", fmt.Errorf("version probe failed: %w (output: %s)", err, strings.TrimSpace(string(raw)))
	}
	firstLine := strings.TrimSpace(strings.SplitN(string(raw), "\n", 2)[0])
	version := parseVersion(firstLine)
	if version == "" {
		return "", fmt.Errorf("version probe returned no version in %q", firstLine)
	}
	return version, nil
}

var versionPattern = regexp.MustCompile(`(?:version\s+)?n?(\d+)\.(\d+)(?:\.(\d+))?`)

func parseVersion(raw string) string {
	match := versionPattern.FindStringSubmatch(raw)
	if match == nil {
		return ""
	}
	version := match[1] + "." + match[2]
	if match[3] != "" {
		version += "." + match[3]
	}
	return version
}

func requireMinimumVersion(binary, version string) error {
	parts := strings.SplitN(version, ".", 3)
	if len(parts) < 2 {
		return fmt.Errorf("toolchain: %s version %q is not parseable", binary, version)
	}
	major, err := strconv.Atoi(parts[0])
	if err != nil || major < minMajor {
		return fmt.Errorf("toolchain: %s version %s is too old (minimum %d.0); install the canonical /usr/local/bin build", binary, version, minMajor)
	}
	return nil
}

// deriveFFprobePath mirrors assemblyready.FFprobePath: the probe must be the
// sibling of the configured ffmpeg, not whatever happens to be on PATH.
func deriveFFprobePath(ffmpegPath string) string {
	dir := filepath.Dir(strings.TrimSpace(ffmpegPath))
	if dir != "" && dir != "." {
		return filepath.Join(dir, "ffprobe")
	}
	return "ffprobe"
}

// Current returns the last verified toolchain, or a zero Info when startup
// verification has not run. The Checked field distinguishes "not run" from
// "verified empty".
func Current() Info {
	currentMu.RLock()
	defer currentMu.RUnlock()
	return current
}

// SetCurrentForTest installs a deterministic snapshot for health tests. It is
// exported only because transport tests live in another package.
func SetCurrentForTest(info Info) {
	currentMu.Lock()
	current = info
	currentMu.Unlock()
}
