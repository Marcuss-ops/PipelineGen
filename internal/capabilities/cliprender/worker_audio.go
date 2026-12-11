package cliprender

// worker_audio.go owns source-audio normalization.
//
// The output contract requires AAC 48kHz stereo. A mono source used to fail
// only at the very end (the settle gate reported "channels 1 != 2") and the
// standard workaround was to attach an artificial SFX cue, because the only
// audio preparation step was the SFX mix. That made an unrelated foley cue a
// REQUIRED part of an otherwise plain render.
//
// Normalization is now a first-class preparation step: probe once, and when the
// source is mono/other codec/wrong rate, re-encode ONLY the audio (video is
// stream-copied) into a content-addressed derived source. No SFX is invented,
// and the render boundary still copies the audio stream it is handed.

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
)

// sourceAudioInfo is the probe result for the source's first audio stream.
type sourceAudioInfo struct {
	HasAudio   bool
	Codec      string
	SampleRate int
	Channels   int
}

// probeSourceAudio reads the first audio stream. An input with no audio is a
// fact (HasAudio=false), not a probe failure.
func probeSourceAudio(ctx context.Context, path string) (sourceAudioInfo, error) {
	args := []string{
		"-v", "error", "-select_streams", "a:0",
		"-show_entries", "stream=codec_name,sample_rate,channels",
		"-of", "csv=p=0", path,
	}
	out, err := exec.CommandContext(ctx, ffprobePath(), args...).Output()
	if err != nil {
		return sourceAudioInfo{}, fmt.Errorf("clip.render: probe source audio: %w", err)
	}
	line := strings.TrimSpace(string(out))
	if line == "" {
		return sourceAudioInfo{}, nil
	}
	if i := strings.IndexByte(line, '\n'); i >= 0 {
		line = line[:i]
	}
	parts := strings.Split(line, ",")
	info := sourceAudioInfo{HasAudio: true}
	if len(parts) > 0 {
		info.Codec = strings.TrimSpace(parts[0])
	}
	if len(parts) > 1 {
		info.SampleRate, _ = strconv.Atoi(strings.TrimSpace(parts[1]))
	}
	if len(parts) > 2 {
		info.Channels, _ = strconv.Atoi(strings.TrimSpace(parts[2]))
	}
	return info, nil
}

// ensureCompatibleSourceAudio returns the source unchanged when its audio
// already satisfies the output contract, or a derived audio-normalized source
// otherwise. A source with no audio fails closed when the contract requires an
// audio stream, with an actionable message instead of a late settle failure.
func (w *Worker) ensureCompatibleSourceAudio(ctx context.Context, source *MaterializedAsset, contract *ResolvedContract, runDir string) (*MaterializedAsset, error) {
	if source == nil {
		return nil, fmt.Errorf("clip.render: audio normalization requires a materialized source")
	}
	if contract == nil || contract.AudioStreams <= 0 {
		return source, nil
	}
	// A non-materialized/in-memory source (the preparation port may hand back a
	// synthetic path in tests) has no audio stream to probe. Skip normalization
	// and let the producing boundary certify the bytes it was given; a REAL
	// file that fails the probe is still a hard error below.
	if _, statErr := os.Stat(source.LocalPath); statErr != nil {
		return source, nil
	}
	info, err := probeSourceAudio(ctx, source.LocalPath)
	if err != nil {
		return nil, err
	}
	if !info.HasAudio {
		return nil, fmt.Errorf("clip.render: source has no audio stream but the output contract requires %s/%dHz/%dch; supply a source with audio or use a video-only output contract",
			contract.AudioCodec, contract.AudioSampleRate, contract.AudioChannels)
	}
	if audioCompatible(info, contract) {
		return source, nil
	}
	out := filepath.Join(runDir, "source-audio-normalized.mp4")
	if err := normalizeSourceAudio(ctx, source.LocalPath, source.DurationMS, contract, out); err != nil {
		return nil, err
	}
	sha, size, err := digest.SHA256File(out)
	if err != nil {
		return nil, fmt.Errorf("clip.render: hash audio-normalized source: %w", err)
	}
	if err := uploadObject(ctx, sha, out, "video/mp4"); err != nil {
		return nil, err
	}
	derived := *source
	derived.LocalPath = out
	derived.SHA256 = sha
	derived.SizeBytes = size
	derived.FromCache = false
	return &derived, nil
}

func audioCompatible(info sourceAudioInfo, contract *ResolvedContract) bool {
	codec := strings.ToLower(strings.TrimSpace(info.Codec))
	wantCodec := strings.ToLower(strings.TrimSpace(contract.AudioCodec))
	if wantCodec != "" && codec != "" && codec != wantCodec {
		return false
	}
	if contract.AudioSampleRate > 0 && info.SampleRate != contract.AudioSampleRate {
		return false
	}
	if contract.AudioChannels > 0 && info.Channels != contract.AudioChannels {
		return false
	}
	return true
}

// normalizeSourceAudio re-encodes the audio track only. Video is copied, so
// the pixels are untouched and the extra step cannot change the rendered look.
func normalizeSourceAudio(ctx context.Context, sourcePath string, durationMS int64, contract *ResolvedContract, outPath string) error {
	if strings.TrimSpace(sourcePath) == "" {
		return fmt.Errorf("clip.render: audio normalization requires a source path")
	}
	args := []string{
		"-hide_banner", "-loglevel", "error", "-y",
		"-i", sourcePath,
		"-map", "0:v:0", "-map", "0:a:0",
		"-c:v", "copy",
		"-c:a", audioCodecForFFmpeg(contract.AudioCodec),
		"-b:a", audioBitrateForFFmpeg(contract.AudioBitrate),
	}
	if contract.AudioSampleRate > 0 {
		args = append(args, "-ar", strconv.Itoa(contract.AudioSampleRate))
	}
	if contract.AudioChannels > 0 {
		args = append(args, "-ac", strconv.Itoa(contract.AudioChannels))
	}
	if durationMS > 0 {
		args = append(args, "-t", formatSecondsMS(durationMS))
	}
	args = append(args, "-movflags", "+faststart", outPath)
	output, err := exec.CommandContext(ctx, ffmpegPath(), args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("clip.render: normalize source audio: %w: %s", err, strings.TrimSpace(string(output)))
	}
	info, statErr := os.Stat(outPath)
	if statErr != nil || info.Size() == 0 {
		return fmt.Errorf("clip.render: audio-normalized source missing at %s", outPath)
	}
	return nil
}

func audioCodecForFFmpeg(codec string) string {
	switch strings.ToLower(strings.TrimSpace(codec)) {
	case "", "aac":
		return "aac"
	case "mp3":
		return "libmp3lame"
	case "opus":
		return "libopus"
	default:
		return codec
	}
}

func audioBitrateForFFmpeg(bitrate string) string {
	trimmed := strings.TrimSpace(bitrate)
	if trimmed == "" {
		return "192k"
	}
	return trimmed
}
