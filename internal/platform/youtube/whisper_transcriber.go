// Package youtube — whisper_transcriber.go: concrete WhisperTranscriber
// adapter that spawns the Python bridge script
// (scripts/bridges/whisper_transcriber.py) via subprocess and
// returns the typed detail.TranscriptResult.
//
// PR-PY-CLIPS-CORRETTE-TRADOTTE Fase 5 (July 2026).
//
// The bridge delegates to the repository's real faster-whisper
// helper (scripts/tools/transcribe_detect_lang.py), which runs
// Whisper on CUDA when a usable GPU is available (the helper
// re-execs with a CUDA 12 runtime exposed when ctranslate2 needs
// it) and falls back to CPU int8 otherwise. The adapter:
//  1. Spawns the Python script with the local path as argv[1].
//  2. Reads stdout (JSON) and parses it into
//     detail.TranscriptResult.
//  3. Stderr is captured for the error path (the chain falls
//     through to the next priority or surfaces a typed
//     error).
//
// godlike/06 SSOT: this is the SOLE canonical concrete
// adapter for the WhisperTranscriber interface
// (internal/platform/youtube/ports.go) and the
// application-layer WhisperTranscriberPort
// (internal/capabilities/youtube/ports/ports.go). The
// application-layer port is a STRUCTURAL subset of the
// infrastructure-layer interface (single method,
// TranscribeAudioWithDetection); the same concrete instance
// satisfies both.
//
// godlike/07 fail-closed: every error path returns a typed
// error. The bridge always returns a real transcript or a
// typed error — never a placeholder — so the AcquireService
// surfaces ErrNoSourceAcquired and the chain falls through
// cleanly. No placeholder data ever pollutes asset_text_tracks.
package youtube

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"strings"
	"time"

	asset "github.com/Marcuss-ops/PipelineGen/internal/kernel/asset"

	"go.uber.org/zap"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset/detail"
)

// ErrWhisperBridgeUnavailable is returned at construction
// time when the Python interpreter or bridge script is not
// reachable on the host. godlike/07 fail-closed: surfaces
// at startup, not at first-clip time.
var ErrWhisperBridgeUnavailable = errors.New("whisper bridge unavailable")

// errWhisperDaemonUnavailable marks a transport-level miss of the resident ASR
// daemon (no socket, refused connection, truncated reply). It is NEVER
// surfaced to the caller: the adapter falls back to the subprocess bridge, so
// the daemon stays a pure accelerator.
var errWhisperDaemonUnavailable = errors.New("whisper daemon unavailable")

// EnvWhisperDaemonSocket names the resident ASR daemon socket
// (scripts/services/whisper_daemon.py). Empty falls back to the documented
// default path; "off" disables the daemon transport entirely.
const EnvWhisperDaemonSocket = "VELOX_WHISPER_DAEMON_SOCKET"

// DefaultWhisperDaemonSocket is where the systemd unit binds the daemon.
const DefaultWhisperDaemonSocket = "/run/velox-whisper/whisper.sock"

// whisperDaemonDialTimeout bounds the connect attempt. The daemon is local and
// already listening; anything slower than this is a dead socket, and waiting
// for it would cost more than the subprocess fallback it is trying to avoid.
const whisperDaemonDialTimeout = 500 * time.Millisecond

// WhisperTranscriberAdapter is the concrete implementation of
// the WhisperTranscriber interface. Prefers the resident ASR daemon
// and falls back to spawning the Python bridge script per call.
type WhisperTranscriberAdapter struct {
	pythonBin      string
	scriptPath     string
	daemonSocket   string
	defaultTimeout time.Duration
	log            *zap.Logger
}

// WhisperTranscriberConfig configures the adapter.
type WhisperTranscriberConfig struct {
	PythonBin      string        // default: "python3"
	ScriptPath     string        // default: "scripts/bridges/whisper_transcriber.py"
	DaemonSocket   string        // default: $VELOX_WHISPER_DAEMON_SOCKET, else DefaultWhisperDaemonSocket; "off" disables
	DefaultTimeout time.Duration // default: 5 * time.Minute
}

// NewWhisperTranscriberAdapter constructs the canonical adapter.
//
// godlike/07 fail-closed: returns ErrWhisperBridgeUnavailable
// (wrapped) if the Python interpreter is not on PATH or the
// bridge script is not readable. Operators see the typed error
// at startup, not at first-clip time.
func NewWhisperTranscriberAdapter(cfg WhisperTranscriberConfig, log *zap.Logger) (*WhisperTranscriberAdapter, error) {
	if log == nil {
		return nil, fmt.Errorf("youtube.NewWhisperTranscriberAdapter: log is nil")
	}
	if cfg.PythonBin == "" {
		cfg.PythonBin = "python3"
	}
	if cfg.ScriptPath == "" {
		cfg.ScriptPath = "scripts/bridges/whisper_transcriber.py"
	}
	if cfg.DefaultTimeout == 0 {
		cfg.DefaultTimeout = 5 * time.Minute
	}
	// Fail-closed: verify the Python interpreter is on PATH
	// and the bridge script is readable. Without these checks,
	// the first per-clip invocation would fail with a
	// confusing "executable file not found" or "no such file"
	// error deep in the subprocess call stack.
	if _, lookErr := exec.LookPath(cfg.PythonBin); lookErr != nil {
		return nil, fmt.Errorf("%w: %s not on PATH: %v", ErrWhisperBridgeUnavailable, cfg.PythonBin, lookErr)
	}
	if _, statErr := os.Stat(cfg.ScriptPath); statErr != nil {
		return nil, fmt.Errorf("%w: bridge script %s not accessible: %v", ErrWhisperBridgeUnavailable, cfg.ScriptPath, statErr)
	}
	return &WhisperTranscriberAdapter{
		pythonBin:      cfg.PythonBin,
		scriptPath:     cfg.ScriptPath,
		daemonSocket:   resolveWhisperDaemonSocket(cfg.DaemonSocket),
		defaultTimeout: cfg.DefaultTimeout,
		log:            log,
	}, nil
}

// resolveWhisperDaemonSocket picks the socket the adapter should try before
// spawning a Python process. Explicit config wins, then the environment, then
// the unit's default path; "off"/"0"/"false"/"disabled" opts out.
func resolveWhisperDaemonSocket(configured string) string {
	raw := strings.TrimSpace(configured)
	if raw == "" {
		raw = strings.TrimSpace(os.Getenv(EnvWhisperDaemonSocket))
	}
	if raw == "" {
		raw = DefaultWhisperDaemonSocket
	}
	switch strings.ToLower(raw) {
	case "off", "0", "false", "no", "disabled":
		return ""
	}
	return raw
}

// TranscribeAudio is the legacy plain-string method. RETAINED
// for back-compat with callers that don't need the typed
// result. Returns the Text field of the typed result; an error
// is returned on any failure.
func (a *WhisperTranscriberAdapter) TranscribeAudio(ctx context.Context, localPath string) (string, error) {
	res, err := a.TranscribeAudioWithDetection(ctx, localPath)
	if err != nil {
		return "", err
	}
	return res.Text, nil
}

// TranscribeAudioWithDetection is the typed-result sibling
// (Fase 1.b). Spawns the Python script, parses the JSON
// output, and returns the canonical detail.TranscriptResult.
//
// Returns:
//
//	(TranscriptResult{Text: ""}, nil) on empty transcript
//	  (non-error; caller falls through to the next priority).
//	(TranscriptResult{}, err) on subprocess failure, parse
//	  error, or script-level error.
//
// godlike/07 fail-closed: errors propagate verbatim. The
// caller (AcquireService priority 5) checks `det.Text != ""`
// before accepting the result.
func (a *WhisperTranscriberAdapter) TranscribeAudioWithDetection(ctx context.Context, localPath string) (detail.TranscriptResult, error) {
	return a.transcribe(ctx, localPath, "")
}

// TranscribeAudioWithLanguage forces the decode language instead of
// relying on Whisper's auto-detection. It is the acquisition path's
// repair tool for short dialect clips that auto-detect as a foreign
// language: the caller states the language it knows the audio is in,
// and the bridge passes `--language <tag>` to the helper.
//
// The returned DetectedLanguage is the language actually used to
// decode (the forced tag), because that is the language of the text.
// Confidence is nil for a forced decode: the helper's probability is
// the unforced detection's, so publishing it as this track's language
// confidence would re-introduce the very guess the caller overrode.
func (a *WhisperTranscriberAdapter) TranscribeAudioWithLanguage(ctx context.Context, localPath, language string) (detail.TranscriptResult, error) {
	language = strings.TrimSpace(language)
	if language == "" {
		return a.TranscribeAudioWithDetection(ctx, localPath)
	}
	normalized, err := asset.Normalize(language)
	if err != nil {
		return detail.TranscriptResult{}, fmt.Errorf("whisper.TranscribeAudioWithLanguage: invalid language %q: %w", language, err)
	}
	return a.transcribe(ctx, localPath, normalized)
}

func (a *WhisperTranscriberAdapter) transcribe(ctx context.Context, localPath, forcedLanguage string) (detail.TranscriptResult, error) {
	if localPath == "" {
		return detail.TranscriptResult{}, fmt.Errorf("whisper.TranscribeAudioWithDetection: localPath is empty")
	}

	raw, err := a.transcribeRaw(ctx, localPath, forcedLanguage)
	if err != nil {
		return detail.TranscriptResult{}, err
	}
	res, err := parseWhisperPayload(raw)
	if err != nil {
		return detail.TranscriptResult{}, err
	}
	if res.Error != "" {
		return detail.TranscriptResult{}, fmt.Errorf("whisper: script error: %s", res.Error)
	}

	// The language OF THE TEXT is `language` (the forced decode tag when
	// one was requested, otherwise the detection). `detected_language` is
	// the unforced guess and must never override the language the helper
	// actually decoded with.
	decodeLanguage := strings.TrimSpace(res.Language)
	if decodeLanguage == "" {
		decodeLanguage = res.DetectedLanguage
	}
	lang, nErr := asset.Normalize(decodeLanguage)
	if nErr != nil {
		lang = "und"
	}

	var confPtr *float64
	if res.Confidence > 0 {
		c := res.Confidence
		confPtr = &c
	}
	if forcedLanguage != "" || res.LanguageForced {
		// A forced language is a caller assertion, not a detection. The
		// helper still reports the unforced guess separately; keep it in
		// the log but do not publish its probability as this track's
		// language confidence.
		if detected := strings.TrimSpace(res.DetectedLanguage); detected != "" && !strings.EqualFold(detected, lang) {
			a.log.Warn("whisper: forced language differs from unforced detection",
				zap.String("local_path", localPath),
				zap.String("forced_language", lang),
				zap.String("detected_language", detected),
				zap.Float64("detected_probability", res.LanguageProb))
		}
		confPtr = nil
	}

	cues := make([]detail.TimedCue, len(res.Cues))
	for i, c := range res.Cues {
		cues[i] = detail.TimedCue{
			StartMs: c.StartMs,
			EndMs:   c.EndMs,
			Text:    c.Text,
		}
	}

	// ASR cleanup (whisper_cues.go): strip non-speech tags/symbols, drop cue
	// duplicates and speechless cues, and rebuild the transcript from what
	// survives. A transcript whose every cue was noise has no usable text, so
	// the honest answer is an empty Text and the acquisition chain falls through
	// to the next priority — never a subtitle that says "[Music]" translated
	// into ten languages.
	text := RestoreSentenceCase(res.Text, lang)
	if len(res.Cues) > 0 {
		cleaned := CleanWhisperCues(cues)
		if len(cleaned) == 0 {
			a.log.Warn("whisper: every segment was non-speech; returning an empty transcript",
				zap.String("local_path", localPath),
				zap.Int("segments", len(res.Cues)),
			)
			return detail.TranscriptResult{
				DetectedLanguage: lang,
				Confidence:       confPtr,
				DurationMs:       res.DurationMs,
			}, nil
		}
		cues = cleaned
		if joined := JoinCueTexts(cleaned); joined != "" {
			text = RestoreSentenceCase(joined, lang)
		}
	}

	// A very low language probability means the detected source language is
	// unreliable, which corrupts every downstream translation. Surface it
	// loudly; the transcript itself is still returned, because dropping real
	// speech over a language guess would be a worse failure.
	if confPtr != nil && *confPtr > 0 && *confPtr < whisperLowLanguageConfidence {
		a.log.Warn("whisper: low language-confidence transcript",
			zap.String("local_path", localPath),
			zap.String("language", lang),
			zap.Float64("language_probability", *confPtr),
		)
	}

	return detail.TranscriptResult{
		Text:             text,
		DetectedLanguage: lang,
		Confidence:       confPtr,
		DurationMs:       res.DurationMs,
		Cues:             cues,
	}, nil
}

// transcribeRaw returns the bridge-shaped JSON for one media file, preferring
// the resident ASR daemon and falling back to the per-call Python subprocess.
//
// The daemon is a pure accelerator: only TRANSPORT failures (no socket,
// refused connection, torn reply) fall back. A daemon that answers with a
// typed error is telling us the transcription itself failed, and re-running
// the same model in a cold subprocess would just fail again — slower.
func (a *WhisperTranscriberAdapter) transcribeRaw(ctx context.Context, localPath, forcedLanguage string) ([]byte, error) {
	if a.daemonSocket != "" {
		raw, daemonErr := a.transcribeViaDaemon(ctx, localPath, forcedLanguage)
		if daemonErr == nil {
			return raw, nil
		}
		if !errors.Is(daemonErr, errWhisperDaemonUnavailable) {
			return nil, daemonErr
		}
		a.log.Debug("whisper daemon miss; using the subprocess bridge",
			zap.String("socket", a.daemonSocket),
			zap.Error(daemonErr))
	}

	// Subprocess with a bounded timeout (godlike/07
	// fail-closed: the chain never hangs on a stuck Whisper
	// subprocess).
	execCtx, cancel := context.WithTimeout(ctx, a.defaultTimeout)
	defer cancel()

	args := []string{a.scriptPath, localPath}
	if forcedLanguage != "" {
		args = append(args, "--language", forcedLanguage)
	}
	cmd := exec.CommandContext(execCtx, a.pythonBin, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		a.log.Warn("whisper: subprocess failed",
			zap.String("local_path", localPath),
			zap.String("stderr", stderr.String()),
			zap.Error(err))
		return nil, fmt.Errorf("whisper subprocess: %w (stderr: %s)", err, stderr.String())
	}
	return stdout.Bytes(), nil
}

// transcribeViaDaemon asks the resident ASR daemon
// (scripts/services/whisper_daemon.py) for one transcript. The reply is the
// same JSON shape the subprocess bridge prints, so both transports share one
// parser and one ASR-cleanup path.
func (a *WhisperTranscriberAdapter) transcribeViaDaemon(ctx context.Context, localPath, forcedLanguage string) ([]byte, error) {
	deadline := time.Now().Add(a.defaultTimeout)
	if ctxDeadline, ok := ctx.Deadline(); ok && ctxDeadline.Before(deadline) {
		deadline = ctxDeadline
	}

	dialer := net.Dialer{Timeout: whisperDaemonDialTimeout}
	conn, err := dialer.DialContext(ctx, "unix", a.daemonSocket)
	if err != nil {
		return nil, fmt.Errorf("%w: dial %s: %v", errWhisperDaemonUnavailable, a.daemonSocket, err)
	}
	defer func() { _ = conn.Close() }()
	if err := conn.SetDeadline(deadline); err != nil {
		return nil, fmt.Errorf("%w: set deadline: %v", errWhisperDaemonUnavailable, err)
	}

	request, err := json.Marshal(map[string]string{
		"op":       "transcribe",
		"path":     localPath,
		"language": forcedLanguage,
	})
	if err != nil {
		return nil, fmt.Errorf("whisper daemon: encode request: %w", err)
	}
	if _, err := conn.Write(append(request, '\n')); err != nil {
		return nil, fmt.Errorf("%w: write request: %v", errWhisperDaemonUnavailable, err)
	}

	reply, readErr := bufio.NewReaderSize(conn, 1<<20).ReadBytes('\n')
	if len(reply) == 0 {
		if readErr != nil {
			return nil, fmt.Errorf("%w: read reply: %v", errWhisperDaemonUnavailable, readErr)
		}
		return nil, fmt.Errorf("%w: empty reply", errWhisperDaemonUnavailable)
	}
	return reply, nil
}

// whisperPayload is the transport-neutral bridge payload: the subprocess
// bridge prints it and the resident daemon sends it. One parser serves both.
type whisperPayload struct {
	Text             string  `json:"text"`
	Language         string  `json:"language"`
	DetectedLanguage string  `json:"detected_language"`
	LanguageForced   bool    `json:"language_forced"`
	Confidence       float64 `json:"confidence"`
	LanguageProb     float64 `json:"language_probability"`
	DurationMs       int64   `json:"duration_ms"`
	Cues             []struct {
		StartMs int64  `json:"start_ms"`
		EndMs   int64  `json:"end_ms"`
		Text    string `json:"text"`
	} `json:"cues"`
	Error string `json:"error"`
}

func parseWhisperPayload(raw []byte) (whisperPayload, error) {
	var res whisperPayload
	if err := json.Unmarshal(bytes.TrimSpace(raw), &res); err != nil {
		return whisperPayload{}, fmt.Errorf("whisper: parse JSON output: %w (raw: %s)", err, string(raw))
	}
	return res, nil
}

// Compile-time assertion: WhisperTranscriberAdapter satisfies
// both the infrastructure-layer WhisperTranscriber interface
// and the application-layer WhisperTranscriberPort (via
// structural typing — the port is a subset of the interface).
var _ WhisperTranscriber = (*WhisperTranscriberAdapter)(nil)
