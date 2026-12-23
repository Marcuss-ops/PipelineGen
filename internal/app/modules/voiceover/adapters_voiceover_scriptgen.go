// Package app — adapters_voiceover_scriptgen.go implements
// scriptgeneration.VoiceoverGenerator by wrapping the canonical per-item
// voiceover pipeline (voiceover.VoiceoverItemExecutor).
//
// Verdetto P1: the VoiceoverGenerator produces audio assets from
// scene text (real TTS generation, not just copying existing
// voiceover_paths / audio_path fields). It runs AFTER translation
// and produces one voiceover per scene per language.
//
// Architecture:
//
//	scriptgeneration.VoiceoverGenerator
//	         ↑ implements
//	app.ScriptVoiceoverGenerator
//	         ↑ wraps
//	voiceover.VoiceoverItemExecutor (ProcessVoiceoverItemUseCase)
//	         ↑ delegates to
//	voiceover.ProcessSegmentUseCase (canonical 4-stage pipeline)
//
// Routing through the canonical per-item pipeline (instead of calling
// *audioasset.Processor directly) is what lets the adapter return the
// full SpeechTimingArtifact: the use case's TTS stage captures the Edge
// WordBoundary stream, and its publish stage builds the hash-bound
// canonical artifact (timing.json SSOT + optional SRT/VTT). The adapter
// maps that artifact onto AudioReference.Timing so the runner can derive
// the phrase→timestamp projection from the same bytes the audio came from.
package voiceover

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	asset "github.com/Marcuss-ops/PipelineGen/internal/kernel/asset"
	kernelaudio "github.com/Marcuss-ops/PipelineGen/internal/kernel/audio"
	"github.com/Marcuss-ops/PipelineGen/pkg/retry"

	capabilityaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	scriptgen "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts"
	voiceover "github.com/Marcuss-ops/PipelineGen/internal/capabilities/voiceover/service"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	audioasset "github.com/Marcuss-ops/PipelineGen/internal/platform/audio"

	"go.uber.org/zap"
)

// ScriptVoiceoverGenerator implements scriptgeneration.VoiceoverGenerator
// by wrapping the canonical per-item voiceover pipeline. Each call to
// Generate produces a real audio file + (when timing capture succeeds)
// the canonical SpeechTimingArtifact via the shared pipeline.
//
// Panics on nil executor (fail-fast per godlike/07 NO-FAKE-AVAILABILITY).
type ScriptVoiceoverGenerator struct {
	Exec      voiceover.VoiceoverItemExecutor
	Processor *audioasset.Processor
	OutDir    string
	Log       *zap.Logger
	voices    map[string]string
	// pitches is the per-language Edge pitch offset paired with voices
	// (e.g. it → "-12Hz"). Empty means the voice's natural pitch.
	pitches map[string]string
	// rates is the per-language default Edge speaking rate paired with
	// voices (e.g. it → "1.1x"). Empty means the canonical default; a
	// payload-level tts_rate still wins.
	rates map[string]string
}

type synthesisFingerprintResolver interface {
	ResolveSynthesisFingerprint(context.Context, *voiceover.GenerateVoiceoverItemCommand) (string, error)
}

// ExpectedSynthesisFingerprint resolves the cache identity using the same
// per-item pipeline and destination routing as Generate. It does not synthesize.
func (g *ScriptVoiceoverGenerator) ExpectedSynthesisFingerprint(ctx context.Context, input scriptgen.VoiceoverInput) (string, error) {
	cmd, err := g.fingerprintCommand(input)
	if err != nil {
		return "", err
	}
	resolver, ok := g.Exec.(synthesisFingerprintResolver)
	if !ok {
		if g.Processor != nil {
			return localSynthesisFingerprint(cmd), nil
		}
		return "", fmt.Errorf("voiceover scriptgen: executor cannot resolve canonical synthesis fingerprint")
	}
	return resolver.ResolveSynthesisFingerprint(ctx, cmd)
}

func localSynthesisFingerprint(cmd *voiceover.GenerateVoiceoverItemCommand) string {
	material := strings.Join([]string{
		"script-voiceover-local.v1",
		string(cmd.Language), cmd.Text, cmd.Voice, cmd.TTSRate, cmd.TTSPitch,
	}, "\x00")
	return digest.SHA256Bytes([]byte(material))
}

func (g *ScriptVoiceoverGenerator) fingerprintCommand(input scriptgen.VoiceoverInput) (*voiceover.GenerateVoiceoverItemCommand, error) {
	if input.Text == "" {
		return nil, fmt.Errorf("voiceover scriptgen: empty text for scene %s language %s", input.SceneID, input.Language)
	}
	if input.SceneID == "" {
		return nil, fmt.Errorf("voiceover scriptgen: empty scene ID")
	}
	rateInput := strings.TrimSpace(input.TTSRate)
	if rateInput == "" {
		rateInput = g.rateForLanguage(input.Language)
	}
	rate, err := normalizeTTSRate(rateInput)
	if err != nil {
		return nil, fmt.Errorf("voiceover scriptgen: invalid TTS rate %q: %w", input.TTSRate, err)
	}
	pitch, err := kernelaudio.NormalizeTTSPitch(g.pitchForLanguage(input.Language))
	if err != nil {
		return nil, fmt.Errorf("voiceover scriptgen: invalid TTS pitch: %w", err)
	}
	voice := g.voiceForLanguage(input.Language)
	if g.voices != nil && strings.TrimSpace(voice) == "" {
		return nil, fmt.Errorf("voiceover scriptgen: no configured Edge TTS voice for language %q", input.Language)
	}
	timing := input.Timing
	if timing == nil {
		def := capabilityaudio.DefaultTimingRequest()
		timing = &def
	}
	cmd := &voiceover.GenerateVoiceoverItemCommand{
		ParentJobID: "scriptgen", RequestID: "scriptgen_fingerprint_" + string(input.Language),
		Text: input.Text, Language: voiceover.Language(input.Language), Filename: "fingerprint.mp3",
		TextHash: voiceover.ComputeTextHash(input.Text), Voice: voice, TTSRate: rate, TTSPitch: pitch,
		// Scene voiceover timings are captured against the exact synthesized
		// bytes. Do not run the silence-removal edit pass here: codec padding can
		// put its terminal edit just past the probed duration, and trimming would
		// require remapping the already-required word boundaries. Keep this in
		// sync with voiceover_scene_fanout's no-trim contract.
		Timing: timing, RemoveSilence: false,
		SilencePolicy: capabilityaudio.DefaultSilenceRemovalPolicy(), ForceSynthesis: input.ForceSynthesis,
		Project: input.Project, Strategy: asset.StrategyVerify,
	}
	if folderID := strings.TrimSpace(input.VoiceoverFolderID); folderID != "" {
		cmd.Destination = &voiceover.DestinationRequest{Kind: string(voiceover.KindExplicit), FolderID: folderID, Project: input.Project}
	}
	return cmd, nil
}

const (
	// A TTS failure that the pipeline classified as retryable (connection
	// reset, provider timeout, transient Drive/upload error) is retried in
	// place before the scene is failed. Three attempts keep the per-scene
	// budget bounded while surviving the one-off Edge TTS disconnects that
	// used to abort an entire job on scene-02.
	//
	// The backoff starts at 2 s and grows to a 10 s cap (pkg/retry adds 25%
	// jitter). The former 250 ms start spent all three attempts inside an Edge
	// TTS outage that lasts seconds: on 2026-12-03 that produced 35 chunk
	// failures whose whole retry budget fit in 1.75 s.
	voiceoverTTSMaxAttempts    = 3
	voiceoverTTSInitialBackoff = 2 * time.Second
	voiceoverTTSMaxBackoff     = 10 * time.Second
)

// isRetryableVoiceoverTTS honors the per-item pipeline's own retryability
// verdict first, then the canonical typed classifier. Unknown errors are
// fail-closed (no retry) so a validation failure is never repeated.
func isRetryableVoiceoverTTS(err error) bool {
	if err == nil || errors.Is(err, context.Canceled) {
		return false
	}
	// An open breaker is retryable BY WAIT: the error carries the remaining
	// cooldown (pkg/retry.RetryAfterError), so the loop sleeps through the open
	// window instead of spending all three attempts inside it.
	if errors.Is(err, ErrTTSCircuitBreakerOpen) {
		return true
	}
	var pipelineErr *voiceover.PipelineError
	if errors.As(err, &pipelineErr) {
		return pipelineErr.Retryable
	}
	if decision, ok := retry.Decision(err); ok && decision.Retryable {
		return true
	}
	return retry.IsTransient(err)
}

// NewScriptVoiceoverGenerator constructs the ScriptVoiceoverGenerator.
// exec and outDir are required; nil/empty panics at construction time.
// log is nil-safe (replaced with zap.NewNop()).
func NewScriptVoiceoverGenerator(exec voiceover.VoiceoverItemExecutor, outDir string, log *zap.Logger) *ScriptVoiceoverGenerator {
	if exec == nil {
		panic("app: ScriptVoiceoverGenerator requires a non-nil VoiceoverItemExecutor")
	}
	if outDir == "" {
		panic("app: ScriptVoiceoverGenerator requires a non-empty output directory")
	}
	if log == nil {
		log = zap.NewNop()
	}
	return &ScriptVoiceoverGenerator{
		Exec:   exec,
		OutDir: outDir,
		Log:    log,
	}
}

// NewLocalScriptVoiceoverGenerator constructs a script-only TTS adapter for
// deployments without the PostgreSQL media plane. The resulting audio stays
// local as a render intermediate; the completed video uses the normal Drive
// publication path.
func NewLocalScriptVoiceoverGenerator(processor *audioasset.Processor, outDir string, log *zap.Logger) *ScriptVoiceoverGenerator {
	if processor == nil {
		panic("app: local ScriptVoiceoverGenerator requires a non-nil audio Processor")
	}
	if strings.TrimSpace(outDir) == "" {
		panic("app: local ScriptVoiceoverGenerator requires a non-empty output directory")
	}
	if log == nil {
		log = zap.NewNop()
	}
	return &ScriptVoiceoverGenerator{Processor: processor, OutDir: outDir, Log: log}
}

// ConfigureVoices wires the canonical per-language Edge TTS voice registry.
func (g *ScriptVoiceoverGenerator) ConfigureVoices(voices map[string]string) {
	if g == nil {
		return
	}
	g.voices = make(map[string]string, len(voices))
	for language, voice := range voices {
		if strings.TrimSpace(language) != "" && strings.TrimSpace(voice) != "" {
			g.voices[strings.ToLower(strings.TrimSpace(language))] = strings.TrimSpace(voice)
		}
	}
}

// ConfigurePitches wires the canonical per-language Edge pitch offsets that
// accompany ConfigureVoices. Values stay unattributed here: Generate resolves
// and validates them per scene, so a malformed offset fails that scene loudly
// instead of silently reverting to natural pitch.
func (g *ScriptVoiceoverGenerator) ConfigurePitches(pitches map[string]string) {
	if g == nil {
		return
	}
	g.pitches = make(map[string]string, len(pitches))
	for language, pitch := range pitches {
		if strings.TrimSpace(language) != "" && strings.TrimSpace(pitch) != "" {
			g.pitches[strings.ToLower(strings.TrimSpace(language))] = strings.TrimSpace(pitch)
		}
	}
}

// ConfigureRates wires the per-language default Edge speaking rates that
// accompany ConfigureVoices. A payload-level tts_rate still wins over the
// configured default; the configured value fills in only when the caller
// leaves the rate empty.
func (g *ScriptVoiceoverGenerator) ConfigureRates(rates map[string]string) {
	if g == nil {
		return
	}
	g.rates = make(map[string]string, len(rates))
	for language, rate := range rates {
		if strings.TrimSpace(language) != "" && strings.TrimSpace(rate) != "" {
			g.rates[strings.ToLower(strings.TrimSpace(language))] = strings.TrimSpace(rate)
		}
	}
}

func (g *ScriptVoiceoverGenerator) rateForLanguage(language scriptgen.Language) string {
	if g == nil || len(g.rates) == 0 {
		return ""
	}
	return g.rates[strings.ToLower(strings.TrimSpace(string(language)))]
}

func (g *ScriptVoiceoverGenerator) voiceForLanguage(language scriptgen.Language) string {
	if g == nil || len(g.voices) == 0 {
		return ""
	}
	return g.voices[strings.ToLower(strings.TrimSpace(string(language)))]
}

func (g *ScriptVoiceoverGenerator) pitchForLanguage(language scriptgen.Language) string {
	if g == nil || len(g.pitches) == 0 {
		return ""
	}
	return g.pitches[strings.ToLower(strings.TrimSpace(string(language)))]
}

// Generate implements scriptgeneration.VoiceoverGenerator.
// It routes the scene text through the canonical per-item voiceover
// pipeline and returns an AudioReference pointing at the produced audio,
// carrying the canonical SpeechTimingArtifact when timing was captured.
//
// The filename is deterministic per durable run and scene, so work from a
// canceled attempt cannot overwrite audio or Edge boundaries from its retry.
// Edge boundaries are remapped through the canonical audio edit map after
// cleanup, so Italian scene audio can be trimmed without stale timings.
func (g *ScriptVoiceoverGenerator) Generate(
	ctx context.Context,
	input scriptgen.VoiceoverInput,
) (scriptgen.AudioReference, error) {
	cmd, err := g.fingerprintCommand(input)
	if err != nil {
		return scriptgen.AudioReference{}, err
	}
	voice, ttsPitch := cmd.Voice, cmd.TTSPitch

	// Build a safe, attempt-unique filename:
	// scene_{runID}_{sanitizedProject}_{sanitizedSceneID}_{language}.mp3.
	// Scene IDs are per-job sequential ("scene-0", "scene-1", …) and
	// concurrent script.generate jobs share one voiceover output directory,
	// so scene+language alone collides across jobs (observed: two jobs both
	// writing scene_scene-0_it.mp3 → interleaved writes corrupt the audio and
	// its metadata.jsonl). The semantic project namespace makes it unique per
	// job. RunID additionally isolates durable retries: cancellation can return
	// control before a provider subprocess has finished its file cleanup. Empty
	// RunID keeps direct callers' existing names.
	safeSceneID := sanitizeFilename(input.SceneID)
	// Scene IDs commonly contain the full project slug and exceed the
	// 50-character sanitizer limit. Truncating them directly collapsed
	// scene-1..scene-5 to the same output filename, so concurrent Edge TTS
	// requests overwrote one another's .part files. Keep a readable prefix
	// and append a stable digest of the complete ID to preserve uniqueness.
	if len(safeSceneID) > 32 {
		safeSceneID = safeSceneID[:32] + "_" + digest.SHA256Bytes([]byte(input.SceneID))[:12]
	}
	stem := safeSceneID
	if project := strings.TrimSpace(input.Project); project != "" {
		stem = sanitizeFilename(project) + "_" + safeSceneID
	}
	if runID := strings.TrimSpace(input.RunID); runID != "" {
		safeRunID := sanitizeFilename(runID)
		if len(safeRunID) > 18 {
			safeRunID = safeRunID[:18] + "_" + digest.SHA256Bytes([]byte(runID))[:8]
		}
		stem = safeRunID + "_" + stem
	}
	filename := fmt.Sprintf("scene_%s_%s.mp3", stem, string(input.Language))
	cmd.Filename = filename
	cmd.RequestID = fmt.Sprintf("scriptgen_%s_%s", stem, string(input.Language))

	g.Log.Info("voiceover scriptgen: generating TTS",
		zap.String("scene_id", input.SceneID),
		zap.String("language", string(input.Language)),
		zap.String("voice", voice),
		zap.String("pitch", ttsPitch),
		zap.String("filename", filename),
		zap.String("text_preview", truncateText(input.Text, 80)),
	)
	if g.Exec == nil && g.Processor != nil {
		local, localErr := g.Processor.Generate(ctx, &audioasset.AudioInput{
			Text: cmd.Text, Language: string(cmd.Language), Voice: voice,
			Rate: cmd.TTSRate, Pitch: ttsPitch, Filename: filename,
			OutputDir: g.OutDir, UseStdin: true,
		})
		if localErr != nil {
			return scriptgen.AudioReference{}, fmt.Errorf("voiceover scriptgen: local TTS for scene %s language %s failed: %w", input.SceneID, input.Language, localErr)
		}
		if local == nil || strings.TrimSpace(local.LocalPath) == "" {
			return scriptgen.AudioReference{}, fmt.Errorf("voiceover scriptgen: local TTS returned no audio path for scene %s language %s", input.SceneID, input.Language)
		}
		if local.MetadataPath != "" {
			_ = os.Remove(local.MetadataPath)
		}
		artifactSHA := strings.TrimSpace(local.ContentSHA256)
		if artifactSHA == "" {
			artifactSHA, _, localErr = digest.SHA256File(local.LocalPath)
			if localErr != nil {
				return scriptgen.AudioReference{}, fmt.Errorf("voiceover scriptgen: hash local TTS artifact for scene %s: %w", input.SceneID, localErr)
			}
		}
		if local.Duration <= 0 {
			return scriptgen.AudioReference{}, fmt.Errorf("voiceover scriptgen: local TTS returned non-positive duration for scene %s language %s", input.SceneID, input.Language)
		}
		fingerprint := localSynthesisFingerprint(cmd)
		return scriptgen.AudioReference{
			ID: "script-voiceover-" + fingerprint[:24], FilePath: local.LocalPath,
			Duration: local.Duration.Seconds(), SynthesisFingerprint: fingerprint,
			SynthesisRunID: input.RunID, ArtifactSHA256: artifactSHA,
			Provider: "edge-tts", Voice: voice, Pitch: ttsPitch, Rate: cmd.TTSRate,
		}, nil
	}

	result, err := retry.DoWithValue(ctx, func() (*voiceover.VoiceoverItemResult, error) {
		return g.Exec.Execute(ctx, cmd)
	}, retry.Options{
		MaxAttempts:    voiceoverTTSMaxAttempts,
		InitialBackoff: voiceoverTTSInitialBackoff,
		MaxBackoff:     voiceoverTTSMaxBackoff,
		IsRetryable:    isRetryableVoiceoverTTS,
		OnRetry: func(attempt int, retryErr error) {
			g.Log.Warn("voiceover scriptgen: retrying TTS after transient failure",
				zap.Int("retry", attempt+1),
				zap.String("scene_id", input.SceneID),
				zap.String("language", string(input.Language)),
				zap.Error(retryErr),
			)
		},
	})
	if err != nil {
		return scriptgen.AudioReference{}, fmt.Errorf("voiceover scriptgen: TTS generation for scene %s language %s failed: %w",
			input.SceneID, input.Language, err)
	}
	if result == nil {
		return scriptgen.AudioReference{}, fmt.Errorf("voiceover scriptgen: pipeline returned nil result for scene %s language %s",
			input.SceneID, input.Language)
	}
	// P0.4 async publish: StatusGenerated means TTS completed successfully
	// but Drive upload + timing publish are still running in the background
	// pool. The partial result carries local file paths and duration —
	// enough for the render to start. DriveFileID/DriveLink/TimingBundle
	// are not yet populated.
	if result.Status != voiceover.StatusCompleted && result.Status != voiceover.StatusGenerated {
		return scriptgen.AudioReference{}, fmt.Errorf("voiceover scriptgen: pipeline status %s for scene %s language %s: %s",
			result.Status, input.SceneID, input.Language, result.Error)
	}

	filePath := result.CleanedPath
	if filePath == "" {
		filePath = result.LocalPath
	}
	if filePath == "" {
		return scriptgen.AudioReference{}, fmt.Errorf("voiceover scriptgen: pipeline produced no local audio path for scene %s language %s",
			input.SceneID, input.Language)
	}

	assetID := strings.TrimSpace(result.ContentSHA256)
	if assetID == "" {
		// Some completed voiceover publishes return the canonical voiceover
		// row ID without the legacy content hash. The script timeline still
		// needs a stable asset reference in order to compile the generated
		// audio, so fall back to that canonical ID.
		assetID = strings.TrimSpace(result.ID)
	}
	if assetID == "" {
		return scriptgen.AudioReference{}, fmt.Errorf("voiceover scriptgen: pipeline returned no asset ID for scene %s language %s", input.SceneID, input.Language)
	}
	if strings.TrimSpace(result.SynthesisFingerprint) == "" {
		return scriptgen.AudioReference{}, fmt.Errorf("voiceover scriptgen: pipeline returned no synthesis fingerprint for scene %s language %s", input.SceneID, input.Language)
	}
	artifactSHA256, _, err := digest.SHA256File(filePath)
	if err != nil {
		return scriptgen.AudioReference{}, fmt.Errorf("voiceover scriptgen: hash audio artifact for scene %s: %w", input.SceneID, err)
	}
	ref := scriptgen.AudioReference{
		ID:                   assetID,
		URL:                  result.DriveLink,
		FilePath:             filePath,
		Duration:             float64(result.DurationMs) / 1000.0,
		SynthesisFingerprint: result.SynthesisFingerprint,
		SynthesisRunID:       input.RunID,
		ArtifactSHA256:       artifactSHA256,
		Provider:             "edge-tts",
		Voice:                voice,
		Pitch:                ttsPitch,
		Rate:                 cmd.TTSRate,
		// CacheHit means the per-item pipeline short-circuited on the
		// cross-run SQLite fingerprint cache — no TTS ran for this item.
		Cached: result.CacheHit,
	}
	if ref.Duration <= 0 {
		return scriptgen.AudioReference{}, fmt.Errorf("voiceover scriptgen: pipeline returned non-positive duration for scene %s language %s", input.SceneID, input.Language)
	}

	// Carry the full canonical artifact (word-level SSOT) so the runner's
	// phrase→timestamp projection is derived from the same bytes as the
	// audio. Nil when timing was disabled/unavailable/failed.
	if result.Timing != nil && result.Timing.Artifact != nil {
		ref.Timing = result.Timing.Artifact
	}
	// Carry the published timing bundle summary (timing.json SSOT + optional
	// SRT/VTT links + hashes) alongside the word-level artifact in Timing.
	if result.Timing != nil {
		ref.TimingBundle = &scriptpkg.VoiceoverTimingBinding{
			Status:       string(result.Timing.Status),
			JSONLink:     result.Timing.JSONLink,
			SRTLink:      result.Timing.SRTLink,
			VTTLink:      result.Timing.VTTLink,
			BoundaryMode: result.Timing.BoundaryMode,
			WordCount:    result.Timing.WordCount,
			DurationUS:   result.Timing.DurationUS,
			TextSHA256:   result.Timing.TextSHA256,
			AudioSHA256:  result.Timing.AudioSHA256,
		}
	}

	g.Log.Info("voiceover scriptgen: TTS generated",
		zap.String("scene_id", input.SceneID),
		zap.String("language", string(input.Language)),
		zap.String("file_path", filePath),
		zap.String("asset_id", assetID),
		zap.String("file_hash", result.ContentSHA256),
		zap.Bool("timing_captured", ref.Timing != nil),
	)

	return ref, nil
}

// normalizeTTSRate converts every caller-facing tts_rate spelling into the
// signed-percentage form Edge TTS expects ("+10%", "-20%"). Accepted inputs:
//
//	""             -> defaultScriptgenTTSRate
//	"+10%", "10%" -> "+10%"
//	"1.1x", "1.1" -> "+10%"
//	"0.8x", "0.8" -> "-20%"
//
// The percentage must stay in Edge's supported [-50%, +100%] window; the
// multiplier spelling is the same window expressed as [0.5x, 2.0x]. The
// canonical output is what reaches the TTS provider AND the cache
// fingerprint, so "1.1x" and "+10%" share one cache entry.
func normalizeTTSRate(raw string) (string, error) {
	rate, _, err := kernelaudio.NormalizeTTSRate(raw)
	return rate, err
}

// sanitizeFilename replaces characters unsafe for filenames with
// underscores. Keeps the result short enough for filesystem limits.
func sanitizeFilename(name string) string {
	replacer := strings.NewReplacer(
		"/", "_",
		"\\", "_",
		" ", "_",
		":", "_",
		"..", "_",
	)
	safe := replacer.Replace(name)
	// Keep it reasonably short (50 chars max) to avoid filesystem issues.
	if len(safe) > 50 {
		safe = safe[:50]
	}
	// Trim trailing/leading underscores and dots.
	safe = strings.Trim(safe, "_.")
	if safe == "" {
		safe = "unnamed"
	}
	return safe
}

// truncateText returns the first n characters of text for logging.
func truncateText(text string, maxLen int) string {
	if len(text) <= maxLen {
		return text
	}
	return text[:maxLen] + "..."
}

// Compile-time assertion: *ScriptVoiceoverGenerator implements
// scriptgeneration.VoiceoverGenerator. Drift in the Generate signature
// triggers a build error here (godlike/06 Pattern 0).
var _ scriptgen.VoiceoverGenerator = (*ScriptVoiceoverGenerator)(nil)
