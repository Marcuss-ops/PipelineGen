// Package usecase — process_segment_step3to5.go: canonical owner of
// Steps 3-5 (cut / retry / runtime fail-closed).
//
// godlike/06 SSOT (one canonical owner per fact):
//   - Step 3 cut request shape (`youtubeports.VideoCutRequest`) lives ONLY here
//   - Step 4 retry.Do + RetryOptions{MaxAttempts=3, InitialBackoff=2s,
//     MaxBackoff=30s, IsRetryable=IsTransientExtractionError} lives ONLY here
//   - Step 5 fail-closed gates (EmptyLocalPath / InvalidLocalArtifact
//     / HashFailed) live ONLY here
//
// godlike/07 min-blast-radius: the 4-step body preserves every inline
// detail verbatim (cutReq literal, retry.Do arg shape, per-iteration
// os.Remove, stat gate conditions, MD5File error classification).
// No behavior drift.
package usecase

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"go.uber.org/zap"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/mediaexec"
	youtubetypes "github.com/Marcuss-ops/PipelineGen/internal/capabilities/youtube/dto"
	youtubeports "github.com/Marcuss-ops/PipelineGen/internal/capabilities/youtube/ports"
	retry "github.com/Marcuss-ops/PipelineGen/pkg/retry"
)

// step3to5_CutRetryHash returns (fileHash, localPath, err) after running
// the canonical Step 3 + Step 4 + Step 5 sequence:
//
//   - Pre-flight: video pipeline port nil-guard (typed error)
//   - Cut request composition (Step 3) with cmd.VideoURL / cmd.Strategy
//   - Step 4: retry.Do{IsRetryable=IsTransientExtractionError} — 3 attempts
//     with 2s→30s exponential backoff, per-attempt os.Remove of any
//     stale partial slice in cmd.OutDir
//   - Step 5: runtime fail-closed on localPath (empty / missing / zero
//     size / hash failure) with typed *ExtractionError propagation
//
// Mutates `out` on success (Item.LocalPath / Item.Filename / Item.ContentSHA256 /
// ContentSHA256 → top-level out.ContentSHA256). On any typed error path,
// `u.fail` has already populated out.Item.Status="failed" +
// out.Item.Error + out.Error.
//
// YouTube segments are cut from the staged SECTION that contains them when the
// fanout staged one (cmd.PreDownloadedPath + cmd.PreDownloadedOffsetSec, one
// yt-dlp --download-sections call per merged block of requested windows), and
// fall back to a per-segment sectioned download when it did not. Either way the
// pipeline downloads only the seconds the run publishes — never the full source
// (see extraction_staging.go).
// stagedBoundaryKeyframeAligned reports whether a segment starting at startSec
// begins exactly at the staged source's origin (stagedOffsetSec). Only then is
// a stream copy guaranteed to start on the staged file's opening IDR rather
// than on the nearest preceding keyframe.
func stagedBoundaryKeyframeAligned(startSec int, stagedOffsetSec float64) bool {
	return math.Abs(float64(startSec)-stagedOffsetSec) < 1e-3
}

// resolveSegmentCutMode is the single decision point for copy-vs-render on the
// extraction path.
//
// A copyright treatment is executed as an FFmpeg filter chain, so the segment
// MUST be re-encoded: the Rust executor rejects cut_copy when a treatment is
// present (transform_operations.rs). Forcing Normalize here keeps the
// fail-closed verdict on the Go side instead of failing a job after a
// successful download (ticket rossella-izzo-clips-20261212/04).
//
// Otherwise a stream copy is eligible only when the boundary is PROVABLY
// keyframe aligned. Every staged section opens with an IDR at its own t=0
// (yt-dlp rewrites the cut with --force-keyframes-at-cuts, the mirror path
// encodes it locally), so the single segment that starts exactly at the staged
// origin is aligned; any segment starting mid-file would be a stream-copy at an
// arbitrary GOP offset, which shifts the clip start by up to one GOP and still
// emits a "valid" file with the wrong seconds. Those render once.
func resolveSegmentCutMode(
	cmd youtubetypes.ProcessSegmentCommand,
	profile mediaexec.VideoProfile,
	startSec, endSec int,
	keepAudio bool,
) mediaexec.CutMode {
	return resolveSegmentCutModePolicy(cmd, profile, startSec, endSec, keepAudio, true)
}

// resolveSegmentCutModePolicy is the same decision with the copy-first canary
// flag (jobs.youtube_cut_copy_first). When copyFirst is false every segment
// renders once through the certified x264 profile, which is the documented
// rollback path for new assets. The flag never changes the target profile or
// the audio contract, only whether the copy branch is reachable.
func resolveSegmentCutModePolicy(
	cmd youtubetypes.ProcessSegmentCommand,
	profile mediaexec.VideoProfile,
	startSec, endSec int,
	keepAudio bool,
	copyFirst bool,
) mediaexec.CutMode {
	if !copyFirst {
		return mediaexec.CutModeNormalize
	}
	if cmd.Copyright.Active() {
		return mediaexec.CutModeNormalize
	}
	if cmd.PreDownloadedPath == "" || cmd.SourceFacts == nil {
		return mediaexec.CutModeNormalize
	}
	if cmd.PreDownloadedStreamCopied {
		// Stream-copied section: the container keeps a hidden keyframe pre-roll
		// (negative PTS behind the MP4 edit list). The accurate-seek render trims
		// it; a -c copy cut would emit the extra pre-roll and shift the clip.
		return mediaexec.CutModeNormalize
	}
	return mediaexec.ResolveCutMode(mediaexec.CutEligibilityInput{
		Source:         *cmd.SourceFacts,
		Target:         profile,
		StartSec:       float64(startSec),
		EndSec:         float64(endSec),
		KeepAudio:      keepAudio,
		StreamCopySafe: stagedBoundaryKeyframeAligned(startSec, cmd.PreDownloadedOffsetSec),
	})
}

func (u *ProcessYouTubeSegmentUseCase) step3to5_CutRetryHash(
	ctx context.Context,
	cmd youtubetypes.ProcessSegmentCommand,
	out *youtubetypes.ProcessSegmentResult,
	clipID string,
	startSec int,
	endSec int,
	duration int,
	keepAudio bool,
) (fileHash string, localPath string, err error) {
	// policyVer is NOT threaded into step3to5: it's only consumed
	// downstream by Step 9 (buildClipAsset filename) + Step 10
	// (metadata writer audit-pin) via step6to9. Threading it here
	// would be a phantom param (godlike/07 minimum-blast-radius: no
	// YAGNI hooks; if a future step needs it, the orchestrator can
	// re-introduce it at that seam).

	// Step 3 — coords into VideoPipeline for cut/download.
	//
	// CutMode (Sept 2026 single-pass contract): the canonical
	// CutModeResolver is the SOLE owner of copy-vs-render. With the staged
	// full source + its probed facts, the segment is cut EXACTLY ONCE:
	// stream-copy when the source is already canonical, one render
	// otherwise. There is no longer a copy-then-render chain, and the
	// caller-facing Normalize flag is retired (the resolver decides, not
	// the API).
	cutMode := resolveSegmentCutModePolicy(cmd, u.media.CutProfile, startSec, endSec, keepAudio, !u.media.DisableCopyFirst)
	cutReq := youtubeports.VideoCutRequest{
		URL:               cmd.VideoURL,
		VideoID:           cmd.VideoID,
		Start:             float64(startSec),
		Duration:          float64(duration),
		OutputName:        strings.TrimSuffix(out.Item.Filename, ".mp4"),
		ForceKeyframes:    cmd.ForceKeyframes,
		KeepAudio:         keepAudio,
		CutMode:           cutMode,
		Strategy:          string(cmd.Strategy),
		OutputDir:         cmd.OutDir,
		PreDownloadedPath: cmd.PreDownloadedPath,
		SourceOffsetSec:   cmd.PreDownloadedOffsetSec,
		// Explicit segment requests already carry the authoritative summary,
		// topics and speakers. Do not spawn a best-effort yt-dlp metadata
		// subprocess before every clip download.
		SkipMetadataFetch: true,
		Copyright:         cmd.Copyright,
	}

	// Step 4 — retry download with exponential backoff. Pre-flight guard.
	if u.core.VideoPipeline == nil {
		typed := NewExtractionError(FailureCodeVideoProcessingFailed, false, "video pipeline port not wired", nil)
		return "", "", u.fail(out, typed)
	}

	var dlResult *youtubeports.VideoCutResult
	err = retry.Do(ctx, func() error {
		// Best-effort pre-cleanup of any stale partial slice from a prior
		// attempt: missing-file is the canonical no-op success (the file
		// never existed or already wiped); any other remove error is logged
		// Debug and ignored so the retry loop proceeds (godlike/07
		// NO-FAKE-AVAILABILITY: cleanup is sanitized, not silent).
		if rmStale := filepath.Join(cmd.OutDir, out.Item.Filename); rmStale != "" {
			if rmErr := os.Remove(rmStale); rmErr != nil && !os.IsNotExist(rmErr) {
				if u.core.Log != nil {
					u.core.Log.Debug("retry pre-cleanup failed (best-effort, proceeding)",
						zap.String("path", rmStale),
						zap.Error(rmErr))
				}
			}
		}
		var dlErr error
		dlResult, dlErr = u.core.VideoPipeline.DownloadAndCutYouTubeVideo(ctx, cutReq)
		return dlErr
	}, retry.RetryOptions{
		MaxAttempts:    3,
		InitialBackoff: 2 * time.Second,
		MaxBackoff:     30 * time.Second,
		IsRetryable:    IsTransientExtractionError,
	})
	if err != nil {
		code, retryable := ClassifyVideoProcessingFailure(err)
		typed := NewExtractionError(
			code,
			retryable,
			fmt.Sprintf("video processing failed: %v", err),
			err,
		)
		return "", "", u.fail(out, typed)
	}

	// Step 5 — runtime fail-closed (Commit 2/6 #5): empty path,
	// missing/zero-size file, and hash failure all fail-closed
	// with the typed ExtractionError taxonomy.
	if dlResult != nil {
		localPath = dlResult.LocalPath
	}
	if cmd.Copyright.Active() {
		if dlResult == nil || dlResult.CopyrightReceipt == nil {
			typed := NewExtractionError(FailureCodeVideoProcessingFailed, false,
				"copyright receipt missing from cut result despite requested treatment", nil)
			return "", "", u.fail(out, typed)
		}
		out.CopyrightReceipt = dlResult.CopyrightReceipt
	}
	if localPath == "" {
		typed := NewExtractionError(FailureCodeEmptyLocalPath, false,
			"video pipeline returned empty LocalPath", nil)
		return "", "", u.fail(out, typed)
	}
	stat, statErr := os.Stat(localPath)
	if statErr != nil || stat.Size() == 0 {
		typed := NewExtractionError(FailureCodeInvalidLocalArtifact, false,
			fmt.Sprintf("local artifact %q missing or zero-size (stat_err=%v)", localPath, statErr),
			statErr)
		return "", "", u.fail(out, typed)
	}
	// This stat is the ONLY size probe on the path, and the bytes it measures
	// are exactly the bytes Step 8 uploads to Drive: the value is therefore the
	// canonical Drive object size, not a re-derivation. It is carried to Step 9
	// so the asset_locations row records it instead of the 0 placeholder.
	out.Item.SizeBytes = stat.Size()
	if u.core.Hash != nil {
		var hashErr error
		// Canonical content identity: SHA-256 of the actual byte stream.
		// MD5File (Google Drive receipt) is a separate concern — never identity.
		fileHash, hashErr = u.core.Hash.SHA256File(localPath)
		if hashErr != nil || fileHash == "" {
			typed := NewExtractionError(FailureCodeHashFailed, false,
				fmt.Sprintf("hash.SHA256File failed for %q (err=%v)", localPath, hashErr),
				hashErr)
			return "", "", u.fail(out, typed)
		}
	}
	out.Item.LocalPath = localPath
	out.Item.Filename = filepath.Base(localPath)
	out.Item.ContentSHA256 = fileHash
	out.ContentSHA256 = fileHash
	return fileHash, localPath, nil
}
