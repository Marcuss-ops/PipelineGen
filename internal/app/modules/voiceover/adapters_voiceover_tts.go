// Package app — voiceover TTSProvider + AudioPostProcessor adapters
// (PR-VO-ADAPTERS-SPLIT, July 2026).
//
// Capability cluster: AUDIO synthesis (text→speech via *audioasset.Processor)
// + AUDIO post-processing through the media execution port.
//
// Both adapters satisfy Pattern 0 narrow ports declared in
// internal/capabilities/voiceover/ports.go. Per AGENTS.md Pattern 0
// (port abstraction layer, June 2026) each adapter is a thin
// bridge; production wiring lives here, NOT inside the voiceover
// package, so voiceover stays free of *infrastructure and *audio
// imports.
//
// TTSProvider                   ← *audioasset.Processor
// AudioPostProcessor            ← mediaexec.AudioProcessor adapter
//
// Fail-closed: nil proc panics at construction (fail-fast per
// AGENTS.md WireUp pattern). The AudioPostProcessor constructor is
// non-panicking (nil-safe log field is acceptable).
package voiceover

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/mediaexec"
	voiceover "github.com/Marcuss-ops/PipelineGen/internal/capabilities/voiceover/service"
	audioasset "github.com/Marcuss-ops/PipelineGen/internal/platform/audio"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/checksum"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/observability"
	"go.uber.org/zap"
)

// ─────────────────────────────────────────────────────────────────────
// TTSProvider adapter.
//
// Bridges *audioasset.Processor → voiceover.TTSProvider. The use case
// only ever supplies well-formed inputs (no path-traversal payloads
// past cmd.Validate), so the lower-level AudioInput fields EscapeHook
// semantics — UseStdin defaults to false. AudioResult carries
// LocalPath + CleanedPath + Voice + ContentSHA256 which map 1-a-1 to
// TTSOutput.
// ─────────────────────────────────────────────────────────────────────

// ttsGenerator is the narrow port the adapter depends on. The concrete
// *audioasset.Processor.Generate satisfies it; the local interface mirrors
// processorShape in the audioasset package (unexported there) so the
// adapter remains testable with a fake generator.
type ttsGenerator interface {
	Generate(ctx context.Context, input *audioasset.AudioInput) (*audioasset.AudioResult, error)
}

type useCaseTTSAdapter struct {
	proc ttsGenerator
}

func newUseCaseTTSAdapter(proc ttsGenerator) *useCaseTTSAdapter {
	if proc == nil {
		panic("app.adapters_voiceover_use_case: newUseCaseTTSAdapter: proc is required (ttsGenerator)")
	}
	return &useCaseTTSAdapter{proc: proc}
}

func (a *useCaseTTSAdapter) Synthesize(ctx context.Context, in voiceover.TTSInput) (voiceover.TTSOutput, error) {
	input := &audioasset.AudioInput{
		Text: in.Text,
		// PR-VO-TYPED-PRIMITIVES (July 2026): in.Language is the
		// typed voiceover.Language envelope. The cross-package seam
		// converts to the raw string for audioasset.AudioInput
		// (the infrastructure layer stays un-typed per the audit
		// scope discipline).
		Language:      string(in.Language),
		Voice:         in.Voice,
		Rate:          in.Rate,
		Pitch:         in.Pitch,
		Filename:      in.Filename,
		OutputDir:     in.OutputDir,
		RemoveSilence: in.RemoveSilence,
		// UseStdin defaults to false: the use case path delivers
		// bounded, validated text inputs (POST /generate path →
		// command.Validate path-traversal rejection before field
		// access, mirrors TestGenerateBatch_RejectsPathTraversalPayload).
	}

	res, err := a.proc.Generate(ctx, input)
	if err != nil {
		// A content rejection (422 language gate / 400 request shape) is
		// decided by the text/voice pair: replaying the same input cannot
		// change the outcome. Attach the non-retryable verdict at the adapter
		// so the per-item retry loop does not re-synthesise it three times.
		if errors.Is(err, audioasset.ErrSynthesizeRejected) {
			return voiceover.TTSOutput{}, voiceover.NewPipelineError(voiceover.StageTTS, false, err)
		}
		return voiceover.TTSOutput{}, err
	}

	// Surface the RAW provider word boundaries captured in the same
	// synthesis stream as the audio. The canonical SpeechTimingArtifact
	// (hashes + monotonic validation + silence remap) is built by the use
	// case, never here — the adapter only normalizes the metadata.jsonl
	// lines into the provider-neutral shape.
	var boundaries []voiceover.RawSpeechBoundary
	skippedCorrupt := 0
	if res.MetadataPath != "" {
		metadataPaths := []string{res.MetadataPath}
		defer func() {
			for _, path := range metadataPaths {
				_ = os.Remove(path)
			}
		}()
		boundaries, skippedCorrupt, err = parseEdgeWordBoundaries(res.MetadataPath)
		if err != nil {
			return voiceover.TTSOutput{}, fmt.Errorf("voiceover TTS: parse word boundaries %q: %w", res.MetadataPath, err)
		}
		originalFits := speechBoundariesFitDuration(boundaries, res.Duration)
		// Edge can occasionally return a truncated audio stream with word
		// boundaries from the complete utterance. Treat that as a bad capture
		// and retry the whole synthesis once so audio and timing remain paired.
		// The same retry also repairs partial/corrupt metadata writes.
		if skippedCorrupt > 0 || !originalFits {
			retryValid := false
			retryRes, retryErr := a.proc.Generate(ctx, input)
			if retryErr == nil && retryRes != nil && retryRes.MetadataPath != "" {
				metadataPaths = append(metadataPaths, retryRes.MetadataPath)
				retryBoundaries, retrySkipped, parseErr := parseEdgeWordBoundaries(retryRes.MetadataPath)
				if parseErr == nil && retrySkipped == 0 && speechBoundariesFitDuration(retryBoundaries, retryRes.Duration) {
					res = retryRes
					boundaries = retryBoundaries
					retryValid = true
				}
			}
			if !originalFits && !retryValid {
				return voiceover.TTSOutput{}, fmt.Errorf("voiceover TTS: truncated capture has word boundaries ending at %s past audio duration %s; retry did not produce a valid paired capture", latestSpeechBoundaryEnd(boundaries), res.Duration)
			}
		}
	}

	out := voiceover.TTSOutput{
		LocalPath:         res.LocalPath,
		CleanedPath:       res.CleanedPath,
		Voice:             res.Voice,
		ContentSHA256:     res.ContentSHA256,
		Duration:          res.Duration,
		DetectedLanguage:  res.DetectedLanguage,
		SynthesisAttempts: res.SynthesisAttempts,
		// The canonical provider identity of the sidecar that produced this
		// output. The processor owns it (Edge default, or the local engine
		// selected by the pilot) so the cache fingerprint and the timing
		// artifact can never attribute Edge audio to a local engine.
		Provider: providerIdentity(a.proc),
	}
	if len(boundaries) > 0 {
		out.BoundaryMode = audio.BoundaryWord
		out.WordBoundaries = boundaries
	}
	return out, nil
}

func speechBoundariesFitDuration(boundaries []voiceover.RawSpeechBoundary, duration time.Duration) bool {
	if len(boundaries) == 0 {
		return true
	}
	if duration <= 0 {
		return false
	}
	return latestSpeechBoundaryEndUS(boundaries) <= duration.Microseconds()
}

func latestSpeechBoundaryEnd(boundaries []voiceover.RawSpeechBoundary) time.Duration {
	return time.Duration(latestSpeechBoundaryEndUS(boundaries)) * time.Microsecond
}

func latestSpeechBoundaryEndUS(boundaries []voiceover.RawSpeechBoundary) int64 {
	var latest int64
	for _, boundary := range boundaries {
		if boundary.EndUS > latest {
			latest = boundary.EndUS
		}
	}
	return latest
}

// edgeBoundaryLine is one metadata.jsonl line from the Edge TTS bridge
// (see scripts/bridges/edge_tts_bridge/boundaries.py::boundary_line).
// Values are already normalized from Edge 100ns ticks to integer
// microseconds at the single conversion site in the bridge.
type edgeBoundaryLine struct {
	Type    string `json:"type"`
	Text    string `json:"text"`
	StartUS int64  `json:"start_us"`
	EndUS   int64  `json:"end_us"`
}

// parseEdgeWordBoundaries reads the bridge's metadata.jsonl and returns
// the provider-neutral raw word boundaries in file order, plus the number
// of corrupt boundary lines skipped. Non-WordBoundary lines are skipped
// defensively. A corrupt line (a truncated/partial write — typically NUL
// bytes from an interrupted bridge stream, which surface as invalid JSON)
// is skipped rather than failing the whole synthesis: losing one boundary
// is strictly better than failing a run, and the downstream canonical
// SpeechTimingArtifact validation still catches gross corruption. The
// caller uses skippedCorrupt to decide whether to retry the synthesis for
// a clean capture.
func parseEdgeWordBoundaries(metadataPath string) ([]voiceover.RawSpeechBoundary, int, error) {
	f, err := os.Open(metadataPath)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = f.Close() }()

	var boundaries []voiceover.RawSpeechBoundary
	skippedCorrupt := 0
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var entry edgeBoundaryLine
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			skippedCorrupt++
			continue
		}
		if entry.Type != "WordBoundary" {
			continue
		}
		boundaries = append(boundaries, voiceover.RawSpeechBoundary{
			Text:    entry.Text,
			StartUS: entry.StartUS,
			EndUS:   entry.EndUS,
		})
	}
	if err := scanner.Err(); err != nil {
		return nil, skippedCorrupt, err
	}
	return boundaries, skippedCorrupt, nil
}

// ttsProviderID is the optional identity surface of a TTS generator. The
// production *audioasset.Processor implements it; hermetic fakes that don't
// keep the Edge default, preserving every existing test fixture.
type ttsProviderID interface {
	ProviderID() string
}

// ProviderIdentityFor exposes the same identity used by TTSOutput.Provider
// to the cache fingerprint. Without it, Edge entries would hash as
// "unspecified" and change identity again the moment a router is enabled.
func (a *useCaseTTSAdapter) ProviderIdentityFor(voiceover.Language) string {
	return providerIdentity(a.proc)
}

func providerIdentity(proc ttsGenerator) string {
	if identity, ok := proc.(ttsProviderID); ok {
		if id := strings.TrimSpace(identity.ProviderID()); id != "" {
			return id
		}
	}
	return audioasset.DefaultTTSProviderID
}

var _ voiceover.TTSProvider = (*useCaseTTSAdapter)(nil)

// ─────────────────────────────────────────────────────────────────────
// AudioPostProcessor adapter.
//
// Implements voiceover.AudioPostProcessor.Process by wrapping the
// mediaexec.AudioProcessor.RemoveSilence capability. The cleaned-path
// convention is deterministic: <OutputDir>/cleaned_<Filename> so
// filename uniqueness rules (P1.3) keep the call surface predictable.
// Nil-safe at the use case boundary (only invoked when
// cmd.RemoveSilence == true).
// ─────────────────────────────────────────────────────────────────────

type useCaseAudioAdapter struct {
	log   *zap.Logger
	media mediaexec.AudioProcessor
}

type silenceEditReporter interface {
	RemoveSilenceWithEdits(context.Context, string, string) ([]audio.AudioEdit, error)
}

func NewUseCaseAudioAdapter(log *zap.Logger, media mediaexec.AudioProcessor) *useCaseAudioAdapter {
	return &useCaseAudioAdapter{log: log, media: media}
}

func (a *useCaseAudioAdapter) Process(ctx context.Context, in voiceover.AudioPostInput) (voiceover.AudioPostOutput, error) {
	if in.LocalPath == "" {
		return voiceover.AudioPostOutput{}, fmt.Errorf("voiceover.audio_post: empty LocalPath (use case passed a missing local path)")
	}
	if in.OutputDir == "" || in.Filename == "" {
		return voiceover.AudioPostOutput{}, fmt.Errorf("voiceover.audio_post: empty OutputDir/Filename (use case contract violation)")
	}
	// clean file goes to <OutputDir>/cleaned_<stem>.m4a; matches the
	// canonical convention used by audioasset.Processor. remove_silence emits
	// AAC-LC, so the container extension must be .m4a, not the provider's .mp3.
	cleanedName := "cleaned_" + strings.TrimSuffix(in.Filename, filepath.Ext(in.Filename)) + ".m4a"
	cleaned := filepath.Join(in.OutputDir, cleanedName)
	if a.log != nil {
		a.log.Info("voiceover.audio_post: stripping silence",
			zap.String("input", in.LocalPath),
			zap.String("output_dir", in.OutputDir),
			zap.String("filename", in.Filename))
	}
	if a.media == nil {
		return voiceover.AudioPostOutput{}, fmt.Errorf("voiceover.audio_post: media executor unavailable")
	}
	var edits []audio.AudioEdit
	var err error
	editMapAvailable := false
	// The media rewrite and compatibility probe have separate timings (ticket
	// 06). With a source duration and the executor's edit map, the probe is
	// skipped: the map already gives the cleaned duration without another
	// media-executor call.
	silenceStarted := time.Now()
	if reporter, ok := a.media.(silenceEditReporter); ok {
		editMapAvailable = true
		edits, err = reporter.RemoveSilenceWithEdits(ctx, in.LocalPath, cleaned)
	} else {
		err = a.media.RemoveSilence(ctx, in.LocalPath, cleaned)
	}
	observability.VoiceoverAudioPostSeconds.WithLabelValues("silence_edit").Observe(time.Since(silenceStarted).Seconds())
	if err != nil {
		observability.VoiceoverAudioPostTotal.WithLabelValues("error").Inc()
		if a.log != nil {
			a.log.Warn("voiceover.audio_post: RemoveSilence failed (caller decides whether to fail-fast)",
				zap.String("input", in.LocalPath),
				zap.String("output", cleaned),
				zap.Error(err))
		}
		return voiceover.AudioPostOutput{}, err
	}
	var durationUS int64
	if editMapAvailable && in.OriginalDurationUS > 0 {
		// The executor rounds silence-edit boundaries to microseconds while
		// the probed source duration can land one microsecond earlier. Clamp
		// only that terminal rounding excess; an overrun in an earlier edit or
		// by more than one microsecond remains an invalid edit map.
		if len(edits) > 0 {
			last := &edits[len(edits)-1]
			if overrunUS := last.SourceEndUS - in.OriginalDurationUS; overrunUS > 0 {
				if overrunUS != 1 || last.SourceStartUS > in.OriginalDurationUS {
					return voiceover.AudioPostOutput{}, fmt.Errorf("voiceover.audio_post: trailing edit exceeds source duration by %d us", overrunUS)
				}
				last.SourceEndUS = in.OriginalDurationUS
				last.OutputEndUS = last.OutputStartUS
			}
		}
		// Validate the source-to-clean edit map used for speech timing, but use
		// the encoded file's probed duration as the source bound. Container and
		// encoder rounding can make the file tens of milliseconds shorter than
		// the duration derived from the edit map.
		if _, err = audio.CleanedDurationUS(in.OriginalDurationUS, edits); err != nil {
			observability.VoiceoverAudioPostTotal.WithLabelValues("error").Inc()
			return voiceover.AudioPostOutput{}, fmt.Errorf("voiceover.audio_post: derive cleaned duration from edit map: %w", err)
		}
	}
	// Probe the encoded output for every adapter, including the edit-map path.
	// The map validates/remaps speech timestamps; it is not authoritative for
	// the container's playable duration.
	probeStarted := time.Now()
	info, probeErr := a.media.Probe(ctx, cleaned)
	observability.VoiceoverAudioPostSeconds.WithLabelValues("probe").Observe(time.Since(probeStarted).Seconds())
	if probeErr != nil {
		observability.VoiceoverAudioPostTotal.WithLabelValues("error").Inc()
		return voiceover.AudioPostOutput{}, fmt.Errorf("voiceover.audio_post: probe cleaned audio: %w", probeErr)
	}
	if info == nil || info.Duration <= 0 {
		observability.VoiceoverAudioPostTotal.WithLabelValues("error").Inc()
		return voiceover.AudioPostOutput{}, fmt.Errorf("voiceover.audio_post: probe returned non-positive cleaned duration")
	}
	durationUS = info.Duration.Microseconds()
	observability.VoiceoverAudioPostTotal.WithLabelValues("ok").Inc()
	// The TTS provider hashed the raw stream before silence removal. The
	// upload and the persisted/indexed digest must describe the cleaned
	// bytes, so replace that hash with the post-clean digest here.
	contentHash, err := checksum.LegacyMD5File(cleaned)
	if err != nil {
		return voiceover.AudioPostOutput{}, fmt.Errorf("voiceover.audio_post: hash cleaned audio: %w", err)
	}
	return voiceover.AudioPostOutput{CleanedPath: cleaned, ContentSHA256: contentHash, DurationUS: durationUS, EditMap: edits}, nil
}

var _ voiceover.AudioPostProcessor = (*useCaseAudioAdapter)(nil)
