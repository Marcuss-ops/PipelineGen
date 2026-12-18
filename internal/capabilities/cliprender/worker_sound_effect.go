package cliprender

// worker_sound_effect.go owns the SFX mix step. Cues are resolved to local
// indexed audio, validated against the clip duration, and mixed into a DERIVED
// source artifact before the plan is compiled. The renderer therefore keeps
// copying the audio stream and every certification fact the render boundary
// reports still describes the bytes it was handed.
//
// The derived source is content-addressed and PUT into the artifact object
// store, which is the same store RenderingGen materializes plan sources from:
// the plan carries the derived sha256, so the render fetches exactly the mixed
// bytes. A post-render remux was rejected on purpose — it would invalidate the
// certified artifact and force a second certification pass.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/config"
)

// resolveSoundEffects materializes every cue and validates its window against
// the clip duration. Cues whose asset cannot be resolved fail the render: an
// SFX the caller asked for is never silently dropped.
func (w *Worker) resolveSoundEffects(ctx context.Context, req *RenderRequest, durationMS int64) ([]ResolvedSoundEffect, error) {
	if req == nil || req.Audio == nil || len(req.Audio.SoundEffects) == 0 {
		return nil, nil
	}
	cues := make([]ResolvedSoundEffect, 0, len(req.Audio.SoundEffects))
	for i, spec := range req.Audio.SoundEffects {
		asset, err := w.preparer.MaterializeAsset(ctx, spec.AssetID)
		if err != nil {
			return nil, fmt.Errorf("clip.render: materialize sound effect %d (%s): %w", i, spec.AssetID, err)
		}
		if asset == nil || asset.LocalPath == "" || asset.SHA256 == "" {
			return nil, fmt.Errorf("clip.render: sound effect %d (%s) materialized without bytes", i, spec.AssetID)
		}
		cueMS := spec.DurationMS
		if cueMS == 0 {
			cueMS = DefaultSoundEffectMS
		}
		if cueMS > MaxSoundEffectMS {
			cueMS = MaxSoundEffectMS
		}
		startMS, err := SoundEffectStartMS(spec, durationMS, req.LightLeak)
		if err != nil {
			return nil, fmt.Errorf("clip.render: sound effect %d: %w", i, err)
		}
		if startMS < 0 || startMS+cueMS > durationMS {
			return nil, fmt.Errorf("clip.render: sound effect %d window %d..%d exceeds clip duration %d", i, startMS, startMS+cueMS, durationMS)
		}
		cues = append(cues, ResolvedSoundEffect{Asset: asset, StartMS: startMS, DurationMS: cueMS, GainDB: spec.GainDB})
	}
	return cues, nil
}

// applySoundEffects mixes the resolved cues into an audio-only master and
// stages only those bytes in the object store. The video source is never
// copied, hashed or re-uploaded, so its SHA remains the original one.
func (w *Worker) applySoundEffects(ctx context.Context, source *MaterializedAsset, cues []ResolvedSoundEffect, runDir string) (*MaterializedAsset, error) {
	if source == nil {
		return nil, errors.New("clip.render: sound effects require a materialized source")
	}
	if len(cues) == 0 {
		return nil, nil
	}
	out := filepath.Join(runDir, "audio-with-sfx.m4a")
	if err := mixSoundEffectsAudioOnly(ctx, source.LocalPath, source.DurationMS, cues, out); err != nil {
		return nil, err
	}
	sha, size, err := digest.SHA256File(out)
	if err != nil {
		return nil, fmt.Errorf("clip.render: hash SFX audio master: %w", err)
	}
	if err := uploadObject(ctx, sha, out, "audio/mp4"); err != nil {
		return nil, err
	}
	return &MaterializedAsset{
		AssetID:    "audio-" + sha,
		LocalPath:  out,
		SHA256:     sha,
		SizeBytes:  size,
		DurationMS: source.DurationMS,
		FromCache:  false,
	}, nil
}

// mixSoundEffectsAudioOnly builds and runs the ffmpeg mix. The output has no
// video stream at all: only the master audio is encoded once, at the
// contract's 48kHz stereo.
func mixSoundEffectsAudioOnly(ctx context.Context, sourcePath string, durationMS int64, cues []ResolvedSoundEffect, outPath string) error {
	if strings.TrimSpace(sourcePath) == "" || durationMS <= 0 || len(cues) == 0 {
		return errors.New("clip.render: sound effect mix requires source and duration")
	}
	hasAudio, err := sourceHasAudioStream(ctx, sourcePath)
	if err != nil {
		return fmt.Errorf("clip.render: probe source audio stream: %w", err)
	}
	args := []string{"-hide_banner", "-loglevel", "error", "-y", "-i", sourcePath}
	for _, cue := range cues {
		args = append(args, "-i", cue.Asset.LocalPath)
	}

	durSec := strconv.FormatFloat(float64(durationMS)/1000, 'f', 3, 64)
	var base string
	if hasAudio {
		// A source whose audio ends before the video used to truncate any SFX
		// placed near the tail (amix duration=first ended at the short stream).
		// Pad and trim the base to the exact clip duration first.
		base = fmt.Sprintf("[0:a]aresample=48000,aformat=sample_fmts=fltp:channel_layouts=stereo,apad=whole_dur=%s,atrim=0:%s,asetpts=N/SR/TB[base]", durSec, durSec)
	} else {
		// A silent/audio-less source used to fail the mix on [0:a]. Synthesize
		// a silent stereo bed of the clip duration so the cues still land.
		base = fmt.Sprintf("anullsrc=r=48000:cl=stereo,atrim=0:%s,asetpts=N/SR/TB[base]", durSec)
	}
	filters := []string{base}
	mixInputs := "[base]"
	for i, cue := range cues {
		delay := cue.StartMS
		// A foley cue is punctuation: start at its transient, not at whatever
		// silence precedes it. Without this, trimming a 1s whoosh to 300ms
		// keeps only its quiet onset and the cue is inaudible under the clip.
		filters = append(filters, fmt.Sprintf(
			"[%d:a]aresample=48000,silenceremove=start_periods=1:start_threshold=-35dB:start_silence=0.01,atrim=0:%.3f,asetpts=N/SR/TB,aformat=sample_fmts=fltp:channel_layouts=stereo,volume=%.2fdB,adelay=%d|%d[s%d]",
			i+1, float64(cue.DurationMS)/1000, cue.GainDB, delay, delay, i))
		mixInputs += fmt.Sprintf("[s%d]", i)
	}
	filters = append(filters, fmt.Sprintf("%samix=inputs=%d:duration=longest:normalize=0,atrim=0:%s,asetpts=N/SR/TB,alimiter=limit=0.95[a]", mixInputs, len(cues)+1, durSec))

	args = append(args,
		"-filter_complex", strings.Join(filters, ";"),
		"-vn",
		"-map", "[a]",
		"-c:a", "aac", "-b:a", "192k", "-ar", "48000", "-ac", "2",
		"-t", durSec,
		"-movflags", "+faststart",
		outPath,
	)
	cmd := exec.CommandContext(ctx, ffmpegPath(), args...)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("clip.render: mix sound effects: %w: %s", err, strings.TrimSpace(string(output)))
	}
	info, statErr := os.Stat(outPath)
	if statErr != nil || info.Size() == 0 {
		return fmt.Errorf("clip.render: mixed source missing at %s", outPath)
	}
	return nil
}

// sourceHasAudioStream reports whether the source carries a decodable audio
// stream. A video-only or muted source is valid input for the SFX mix: the
// mix synthesizes a silent bed instead of failing on [0:a].
func sourceHasAudioStream(ctx context.Context, path string) (bool, error) {
	cmd := exec.CommandContext(ctx, ffprobePath(), "-v", "error", "-select_streams", "a:0",
		"-show_entries", "stream=index", "-of", "csv=p=0", path)
	out, err := cmd.Output()
	if err != nil {
		return false, err
	}
	return strings.TrimSpace(string(out)) != "", nil
}

// probeDurationMS reads the source duration when the asset registry carries no
// duration (a freshly ingested asset is DISCOVERED, not probed yet). The
// render cannot seal a plan without a duration, so probing is the fail-closed
// fallback rather than a silent zero.
//
// The VIDEO stream duration wins over the container duration: the plan drives
// a video frame count, and an audio track whose AAC priming makes the container
// slightly longer must not make the renderer ask for frames past the last
// encoded one. Format duration is only the fallback for audio-only inputs.
func probeDurationMS(ctx context.Context, path string) (int64, error) {
	read := func(selectStream bool) (float64, error) {
		args := []string{"-v", "error"}
		if selectStream {
			args = append(args, "-select_streams", "v:0", "-show_entries", "stream=duration")
		} else {
			args = append(args, "-show_entries", "format=duration")
		}
		args = append(args, "-of", "default=noprint_wrappers=1:nokey=1", path)
		out, err := exec.CommandContext(ctx, ffprobePath(), args...).Output()
		if err != nil {
			return 0, err
		}
		value := strings.TrimSpace(string(out))
		if i := strings.IndexByte(value, '\n'); i >= 0 {
			value = strings.TrimSpace(value[:i])
		}
		return strconv.ParseFloat(value, 64)
	}
	seconds, err := read(true)
	if err != nil || seconds <= 0 {
		seconds, err = read(false)
	}
	if err != nil || seconds <= 0 {
		return 0, fmt.Errorf("clip.render: probe source duration: no usable duration for %s", path)
	}
	return int64(seconds * 1000), nil
}

func ffmpegPath() string {
	if p := strings.TrimSpace(os.Getenv("FFMPEG_PATH")); p != "" {
		return p
	}
	return "ffmpeg"
}

func ffprobePath() string {
	if p := strings.TrimSpace(os.Getenv("FFPROBE_PATH")); p != "" {
		return p
	}
	if ff := strings.TrimSpace(os.Getenv("FFMPEG_PATH")); ff != "" {
		return filepath.Join(filepath.Dir(ff), "ffprobe")
	}
	return "ffprobe"
}

// uploadObject stages a content-addressed file in the artifact object store.
// PUT verifies the digest server-side (422 on mismatch), so a 2xx is proof the
// bytes under the key are the bytes the plan names. An existing object is
// reused: content addressing makes the key immutable.
func uploadObject(ctx context.Context, sha, path, contentType string) error {
	base := strings.TrimRight(firstNonEmpty(
		os.Getenv("RENDERINGGEN_STORE_URL"),
		os.Getenv("OBJECTSTORE_PUBLIC_URL"),
		config.LoopbackBaseURL(9000),
	), "/")
	url := base + "/objects/" + sha

	headCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if req, err := http.NewRequestWithContext(headCtx, http.MethodHead, url, nil); err == nil {
		if resp, err := http.DefaultClient.Do(req); err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return nil
			}
		}
	}

	f, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("clip.render: open mixed source for upload: %w", err)
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return fmt.Errorf("clip.render: stat mixed source: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, url, io.NopCloser(f))
	if err != nil {
		return fmt.Errorf("clip.render: build object upload: %w", err)
	}
	req.ContentLength = info.Size()
	if strings.TrimSpace(contentType) == "" {
		contentType = "application/octet-stream"
	}
	req.Header.Set("Content-Type", contentType)
	if token := strings.TrimSpace(os.Getenv("OBJECTSTORE_TOKEN")); token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("clip.render: upload mixed source: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusNoContent {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return fmt.Errorf("clip.render: upload mixed source: object store %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return nil
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
