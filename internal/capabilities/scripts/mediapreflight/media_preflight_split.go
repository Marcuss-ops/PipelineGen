package mediapreflight

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	capabilityaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
)

var audioProbeCache sync.Map

// probeAudioDurationUS measures a local audio file's duration through the
// canonical probe port and caches it by (path, size, mtime). It returns 0
// when the probe cannot certify the duration; callers fail closed on 0.
func probeAudioDurationUS(ctx context.Context, prober AudioDurationProber, path string, info os.FileInfo) int64 {
	if cached, ok := audioProbeCache.Load(path); ok {
		if entry, ok := cached.(audioProbeCacheEntry); ok && info != nil &&
			entry.size == info.Size() && entry.mtimeNS == info.ModTime().UnixNano() {
			return entry.durationUS
		}
	}
	if prober == nil {
		return 0
	}
	probeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	durationUS, err := prober.ProbeAudioDurationUS(probeCtx, path)
	if err != nil || durationUS <= 0 {
		return 0
	}
	if info != nil {
		audioProbeCache.Store(path, audioProbeCacheEntry{size: info.Size(), mtimeNS: info.ModTime().UnixNano(), durationUS: durationUS})
	}
	return durationUS
}

func validateFixedClipAudio(ctx context.Context, resolved capabilityaudio.ResolvedAudioAsset, fixed FixedClipPreflight, prober AudioDurationProber) error {
	if strings.TrimSpace(resolved.Path) == "" {
		return fmt.Errorf("authoritative original audio resolved to an empty path")
	}
	info, statErr := os.Stat(resolved.Path)
	if statErr != nil {
		return fmt.Errorf("authoritative original audio path not readable: %s: %w", resolved.Path, statErr)
	}
	if fixed.SourceInMS < 0 || fixed.SourceOutMS < 0 || (fixed.SourceOutMS > 0 && fixed.SourceOutMS <= fixed.SourceInMS) {
		return fmt.Errorf("source window is invalid")
	}
	durationUS := resolved.DurationUS
	if durationUS <= 0 {
		// The resolver can return a row whose audio duration was never certified
		// (DurationUS=0). The old code returned nil when SourceOutMS>0, letting an
		// impossible window reach COMPILING_AUDIO minutes later
		// (job_..._230abec9: [0,15000]ms on a 1633ms audio). Probe the file once
		// (cached) and FAIL CLOSED if still unknown.
		durationUS = probeAudioDurationUS(ctx, prober, resolved.Path, info)
	}
	if durationUS <= 0 {
		return fmt.Errorf("source window [%d,%d]ms requires a certified original audio duration (resolver returned 0 and the local probe could not certify %s)", fixed.SourceInMS, fixed.SourceOutMS, resolved.Path)
	}
	if fixed.SourceInMS*1000 >= durationUS {
		return fmt.Errorf("source window starts at %dms beyond original audio duration %dms", fixed.SourceInMS, durationUS/1000)
	}
	if fixed.SourceOutMS > 0 && fixed.SourceOutMS*1000 > durationUS {
		return fmt.Errorf("source window [%d,%d]ms exceeds original audio duration %dms", fixed.SourceInMS, fixed.SourceOutMS, durationUS/1000)
	}
	return nil
}
