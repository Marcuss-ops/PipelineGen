// Package audio wires the
// concrete AudioAssetSource adapter for the BGM/SFX asset resolution
// phase. The capability (internal/capabilities/scripts) owns the port;
// THIS file (composition root) owns the mechanics:
//
//   - asset registry lookup (canonical detail.Service)
//   - media-type gate (only audio / sound_effect assets are accepted)
//   - local copy reuse + Drive download into scratch (delegates to the
//     single CanonicalAssetMaterializer — no second materialization path)
//
// Mirrors the clip.render resolver/materializer pair
// (cliprender_adapters.go): the same registry and Drive sources feed both
// phases, and every failure mode is fail-closed — an unknown asset_id, a
// non-audio asset, or an asset with no local copy and no Drive source is
// a typed error, never a silent no-op path.
package audio

import (
	"context"
	"errors"
	"fmt"
	"math"
	"mime"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	scriptgen "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts"
	scriptaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/audio"
	asset "github.com/Marcuss-ops/PipelineGen/internal/kernel/asset"

	mediasub "github.com/Marcuss-ops/PipelineGen/internal/app/modules/media"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/mediaexec"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/mediaregistry"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
	drivepkg "github.com/Marcuss-ops/PipelineGen/internal/platform/drive"
)

// AudioAssetSourceAdapter resolves a background-music or sound-effect
// asset_id to a verified local path. Precedence: (1) the registry's
// local_path when the file exists, (2) a content-addressed scratch copy
// (CAS when sha256 is known, legacy asset_id otherwise), (3) a fresh
// Drive download into scratch. Delegates to the single
// CanonicalAssetMaterializer — no second download path.
type AudioAssetSourceAdapter struct {
	assets     mediasub.AssetDetailsLookup
	canonical  AssetMaterializer
	mediaProbe interface {
		Probe(context.Context, string) (*mediaexec.MediaInfo, error)
	}
	// sfxPool is optional: it lists the indexed one-shot effects the random
	// selector may choose from. When it is absent the selector keeps the
	// built-in whoosh vocabulary.
	sfxPool SoundEffectCandidateLister
}

// SoundEffectCandidateLister is the optional listing surface of the media
// SSOT. A source without an indexed SFX library legitimately omits it.
type SoundEffectCandidateLister interface {
	ListSoundEffectCandidates(ctx context.Context) ([]scriptaudio.SoundEffectCandidate, error)
}

// AssetMaterializer is the narrow port the adapter needs from the canonical
// materializer. Keeping it injectable avoids a second materialization path in
// tests while production still wires drive.CanonicalAssetMaterializer.
type AssetMaterializer interface {
	Materialize(context.Context, drivepkg.MaterializeRequest) (*drivepkg.MaterializeResult, error)
}

// NewAudioAssetSourceAdapter binds audio/background resolution to the media
// registry and the canonical asset materializer.
func NewAudioAssetSourceAdapter(assets mediasub.AssetDetailsLookup, canonical AssetMaterializer, pool ...SoundEffectCandidateLister) *AudioAssetSourceAdapter {
	adapter := &AudioAssetSourceAdapter{assets: assets, canonical: canonical}
	if len(pool) > 0 {
		adapter.sfxPool = pool[0]
	}
	return adapter
}

// SetClipAudioMediaProber binds the canonical media probe used to measure the
// materialized clip itself. Catalog duration commonly describes the video
// container; audio source windows must use the same measured duration the
// renderer sees after decoding the file.
func (r *AudioAssetSourceAdapter) SetClipAudioMediaProber(prober interface {
	Probe(context.Context, string) (*mediaexec.MediaInfo, error)
}) {
	if r != nil {
		r.mediaProbe = prober
	}
}

// ListSoundEffectCandidates implements scripts.SoundEffectPoolSource. An
// unwired pool returns no candidates (not an error), so the selector falls
// back to the built-in whoosh aliases.
func (r *AudioAssetSourceAdapter) ListSoundEffectCandidates(ctx context.Context) ([]scriptaudio.SoundEffectCandidate, error) {
	if r == nil || r.sfxPool == nil {
		return nil, nil
	}
	return r.sfxPool.ListSoundEffectCandidates(ctx)
}

// ResolveOverlayBackground implements scripts.OverlayBackgroundSource. The
// catalog is authoritative when it contains the asset; the local background
// directory is a deliberate cache fallback for built-in operator assets such
// as classic1 that predate catalog registration. Both branches return a
// verified SHA-256 so the RenderingGen object store remains the single CAS.
func (r *AudioAssetSourceAdapter) ResolveOverlayBackground(ctx context.Context, assetID string) (scriptgen.OverlayBackgroundAsset, error) {
	assetID = strings.TrimSpace(assetID)
	if assetID == "" {
		return scriptgen.OverlayBackgroundAsset{}, errors.New("overlay background asset_id is empty")
	}
	if r != nil && r.assets != nil {
		details, err := r.assets.Get(ctx, assetID)
		if err == nil && details != nil && details.Asset != nil {
			a := details.Asset
			kind := strings.ToLower(string(a.MediaType))
			if !strings.HasPrefix(kind, "image") && !strings.HasPrefix(kind, "video") {
				return scriptgen.OverlayBackgroundAsset{}, fmt.Errorf("overlay background asset %q has media type %q", assetID, a.MediaType)
			}
			ext := filepath.Ext(a.Filename)
			if ext == "" {
				ext = ".mp4"
			}
			if r.canonical == nil {
				return scriptgen.OverlayBackgroundAsset{}, errors.New("overlay background materializer not wired")
			}
			materialized, matErr := r.canonical.Materialize(ctx, drivepkg.MaterializeRequest{
				AssetID: assetID, DriveFileID: a.DriveFileID(), ExpectedSHA256: a.Sha256(),
				Extension: ext, RegisteredPath: strings.TrimSpace(a.LocalPath()),
			})
			if matErr != nil {
				return scriptgen.OverlayBackgroundAsset{}, fmt.Errorf("materialize overlay background %q: %w", assetID, matErr)
			}
			return scriptgen.OverlayBackgroundAsset{AssetID: a.ID, LocalPath: materialized.LocalPath, URL: a.SourceURL, SHA256: materialized.SHA256, MediaType: string(a.MediaType)}, nil
		}
	}

	path := localOverlayBackgroundPath(assetID)
	if path == "" {
		// The editorial background registry is the canonical alias -> Drive
		// identity map. A plate can be absent from the media catalog and the
		// local fixture cache (for example drive-background-02 after a clean
		// deploy); materialize its registered bytes instead of failing the
		// entire job after selecting it (r110). The expected SHA makes the
		// download content-addressed and fail-closed on drift.
		if plate, ok := mediaregistry.ResolveEditorialBackgroundReference(assetID); ok {
			if r == nil || r.canonical == nil {
				return scriptgen.OverlayBackgroundAsset{}, errors.New("overlay background materializer not wired")
			}
			materialized, matErr := r.canonical.Materialize(ctx, drivepkg.MaterializeRequest{
				AssetID: plate.ID, DriveFileID: plate.DriveFileID,
				ExpectedSHA256: plate.SHA256, Extension: filepath.Ext(plate.Filename),
			})
			// Some editorial aliases intentionally point at identical bytes
			// (01 and 05 currently share a certified digest). If the requested
			// Drive object was deleted, try another registry entry with the same
			// digest. The canonical materializer still verifies the bytes against
			// the requested digest. Never mask permission, network, or hash errors.
			if drivepkg.DriveIsNotFound(matErr) {
				for _, candidate := range mediaregistry.EditorialBackgroundAssets() {
					if candidate.ID == plate.ID || candidate.SHA256 != plate.SHA256 || candidate.DriveFileID == "" {
						continue
					}
					materialized, matErr = r.canonical.Materialize(ctx, drivepkg.MaterializeRequest{
						AssetID: candidate.ID, DriveFileID: candidate.DriveFileID,
						ExpectedSHA256: plate.SHA256, Extension: filepath.Ext(candidate.Filename),
					})
					if matErr == nil || !drivepkg.DriveIsNotFound(matErr) {
						break
					}
				}
			}
			if matErr != nil {
				return scriptgen.OverlayBackgroundAsset{}, fmt.Errorf("materialize overlay background %q: %w", plate.ID, matErr)
			}
			return scriptgen.OverlayBackgroundAsset{
				AssetID: plate.ID, LocalPath: materialized.LocalPath,
				SHA256: materialized.SHA256, MediaType: plate.MediaType,
			}, nil
		}
		return scriptgen.OverlayBackgroundAsset{}, fmt.Errorf("overlay background asset %q not found in catalog or local cache", assetID)
	}
	hash, err := sha256File(path)
	if err != nil {
		return scriptgen.OverlayBackgroundAsset{}, fmt.Errorf("hash overlay background %q: %w", assetID, err)
	}
	if plate, ok := mediaregistry.ResolveEditorialBackgroundReference(assetID); ok && hash != plate.SHA256 {
		return scriptgen.OverlayBackgroundAsset{}, fmt.Errorf("overlay background %q has local hash %q, want catalog hash %q", assetID, hash, plate.SHA256)
	}
	mimeType := mime.TypeByExtension(filepath.Ext(path))
	if mimeType == "" {
		mimeType = "video/mp4"
	}
	return scriptgen.OverlayBackgroundAsset{AssetID: assetID, LocalPath: path, SHA256: hash, MediaType: mimeType}, nil
}

func localOverlayBackgroundPath(assetID string) string {
	name := filepath.Base(assetID)
	if name == "." || name == string(filepath.Separator) || name != assetID {
		return ""
	}
	candidates := []string{
		filepath.Join("data", "backgrounds", name),
		filepath.Join("RenderingGen", "assets", "backgrounds", name),
	}
	// Editorial background aliases are the public identity; their local
	// filenames are catalog-owned and can differ from the alias (for example
	// drive-background-crime -> background-crime.mp4). Resolve that mapping
	// from the media registry instead of keeping a second alias table here.
	if plate, ok := mediaregistry.ResolveEditorialBackgroundReference(assetID); ok {
		candidates = append(candidates,
			filepath.Join("data", "backgrounds", plate.Filename),
			filepath.Join("RenderingGen", "assets", "backgrounds", plate.Filename),
			// The production PipelineGen service runs with refactored/ as
			// WorkingDirectory while the canonical RenderingGen assets live
			// beside it at the repository root.
			filepath.Join("..", "data", "backgrounds", plate.Filename),
			filepath.Join("..", "RenderingGen", "assets", "backgrounds", plate.Filename),
		)
	}
	if filepath.Ext(name) == "" {
		for _, ext := range []string{".mp4", ".mov", ".webm", ".png", ".jpg", ".jpeg"} {
			candidates = append(candidates,
				filepath.Join("data", "backgrounds", name+ext),
				filepath.Join("RenderingGen", "assets", "backgrounds", name+ext))
		}
	}
	for _, candidate := range candidates {
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() && info.Size() > 0 {
			return candidate
		}
	}
	return ""
}

func sha256File(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	return digest.SHA256Reader(f)
}

// ResolveAudioAsset implements scripts.AudioAssetSource. Only
// audio/sound_effect assets are accepted: handing a video or image path
// to the audio renderer would fail late and obscurely, so the gate is
// applied here at resolution time. The certified source duration from the
// registry is carried on the resolved asset so the loop expander can make
// deterministic decisions in Go.
func (r *AudioAssetSourceAdapter) ResolveAudioAsset(ctx context.Context, assetID string) (audio.ResolvedAudioAsset, error) {
	if r == nil || r.assets == nil {
		return audio.ResolvedAudioAsset{}, errors.New("audio asset resolution: asset registry not wired")
	}
	if r.canonical == nil {
		return audio.ResolvedAudioAsset{}, errors.New("audio asset resolution: materializer not wired")
	}
	details, err := r.assets.Get(ctx, assetID)
	if err != nil {
		return audio.ResolvedAudioAsset{}, fmt.Errorf("load audio asset %q: %w", assetID, err)
	}
	if details == nil || details.Asset == nil {
		return audio.ResolvedAudioAsset{}, fmt.Errorf("audio asset %q not found", assetID)
	}
	a := details.Asset
	switch a.MediaType {
	case asset.MediaTypeAudio, asset.MediaTypeSoundEffect:
	case asset.MediaType("video"):
		// Some registry assets are MP4 containers with a certified audio
		// stream (for example the local background test asset). FFmpeg can
		// select that stream for a BGM layer; rejecting the container solely
		// from its primary media type prevents otherwise valid audio-only
		// extraction. The renderer still fails closed if the container has no
		// audio stream.
	default:
		return audio.ResolvedAudioAsset{}, fmt.Errorf("audio asset %q has media type %q; only audio and sound_effect assets can be mixed", assetID, a.MediaType)
	}

	// Derive the extension from the asset's filename when available.
	// Never hardcode .m4a — the original asset may be WAV/MP3/AAC.
	ext := filepath.Ext(a.Filename)
	if ext == "" {
		ext = ".m4a"
	}

	result, matErr := r.canonical.Materialize(ctx, drivepkg.MaterializeRequest{
		AssetID:        assetID,
		DriveFileID:    a.DriveFileID(),
		ExpectedSHA256: a.Sha256(),
		Extension:      ext,
		RegisteredPath: strings.TrimSpace(a.LocalPath()),
	})
	if matErr != nil {
		return audio.ResolvedAudioAsset{}, fmt.Errorf("audio asset %q: %w", assetID, matErr)
	}

	return audio.ResolvedAudioAsset{
		AssetID:    a.ID,
		Path:       result.LocalPath,
		DurationUS: a.Duration.Microseconds(),
	}, nil
}

// ResolveClipAudioAsset materializes a registered video clip for use as an
// audio source. MP4 is intentionally preserved: the audio renderer can read
// its embedded audio stream, so no lossy/intermediate extraction is needed.
func (r *AudioAssetSourceAdapter) ResolveClipAudioAsset(ctx context.Context, assetID string) (audio.ResolvedAudioAsset, error) {
	if r == nil || r.assets == nil || r.canonical == nil {
		return audio.ResolvedAudioAsset{}, errors.New("clip audio resolution: registry/materializer not wired")
	}
	details, err := r.assets.Get(ctx, assetID)
	if err != nil {
		return audio.ResolvedAudioAsset{}, fmt.Errorf("load clip asset %q: %w", assetID, err)
	}
	if details == nil || details.Asset == nil {
		return audio.ResolvedAudioAsset{}, fmt.Errorf("clip asset %q not found", assetID)
	}
	a := details.Asset
	ext := filepath.Ext(a.Filename)
	if ext == "" {
		ext = ".mp4"
	}
	result, err := r.canonical.Materialize(ctx, drivepkg.MaterializeRequest{
		AssetID:        assetID,
		DriveFileID:    a.DriveFileID(),
		ExpectedSHA256: a.BinarySHA256(),
		Extension:      ext,
		RegisteredPath: strings.TrimSpace(a.LocalPath()),
	})
	if err != nil {
		return audio.ResolvedAudioAsset{}, fmt.Errorf("materialize clip %q: %w", assetID, err)
	}
	durationUS := a.Duration.Microseconds()
	videoDurationUS := int64(0)
	if r.mediaProbe != nil {
		info, probeErr := r.mediaProbe.Probe(ctx, result.LocalPath)
		if probeErr != nil {
			return audio.ResolvedAudioAsset{}, fmt.Errorf("probe materialized clip %q audio source: %w", assetID, probeErr)
		}
		if info == nil || !info.HasAudio || info.Duration <= 0 {
			return audio.ResolvedAudioAsset{}, fmt.Errorf("clip %q has no measurable audio stream", assetID)
		}
		videoDurationUS = info.Duration.Microseconds()
		durationUS = videoDurationUS
		// The generic media probe reports the container/video duration. Audio
		// tracks can end earlier (AAC packets in this clip end 143ms before the
		// last video frame), so protected original-audio ranges need the first
		// audio stream's own duration when ffprobe exposes it.
		if audioDurationUS, audioProbeErr := probeFirstAudioStreamDurationUS(ctx, result.LocalPath); audioProbeErr == nil && audioDurationUS > 0 && audioDurationUS < durationUS {
			durationUS = audioDurationUS
		}
	}
	return audio.ResolvedAudioAsset{AssetID: a.ID, Path: result.LocalPath, DurationUS: durationUS, VideoDurationUS: videoDurationUS}, nil
}

func probeFirstAudioStreamDurationUS(ctx context.Context, path string) (int64, error) {
	probe := strings.TrimSpace(os.Getenv("FFPROBE_PATH"))
	if probe == "" {
		if ffmpeg := strings.TrimSpace(os.Getenv("FFMPEG_PATH")); ffmpeg != "" {
			probe = filepath.Join(filepath.Dir(ffmpeg), "ffprobe")
		} else {
			probe = "ffprobe"
		}
	}
	args := []string{"-v", "error", "-select_streams", "a:0", "-show_entries", "stream=duration", "-of", "default=noprint_wrappers=1:nokey=1", path}
	out, err := exec.CommandContext(ctx, probe, args...).Output()
	if err != nil {
		return 0, err
	}
	value := strings.TrimSpace(string(out))
	if value == "" || value == "N/A" {
		return 0, fmt.Errorf("first audio stream duration is unavailable")
	}
	seconds, err := strconv.ParseFloat(value, 64)
	if err != nil || seconds <= 0 {
		return 0, fmt.Errorf("invalid first audio stream duration %q", value)
	}
	// time.Duration stores nanoseconds, so multiplying seconds by
	// time.Microsecond would return nanoseconds (1,000x too small), despite
	// this function's microsecond contract. Convert seconds to microseconds.
	return int64(math.Round(seconds * 1_000_000)), nil
}
