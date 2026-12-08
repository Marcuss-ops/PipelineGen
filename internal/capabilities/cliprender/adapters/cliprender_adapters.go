package adapters

// cliprender_adapters.go wires the concrete adapters for the clip.render
// parallel preparation phase. The capability (internal/capabilities/cliprender)
// owns the ports; THIS file (composition root) owns the mechanics:
//
//   - AssetMaterializer → local copy reuse + Drive download to scratch
//
// AssetResolver is NOT defined here: PostgreSQL is the media SSOT, so the only
// resolver is ClipRenderPGAssetResolver (cliprender_pg_resolver.go). The legacy
// SQLite `ClipRenderAssetResolver` was removed with the graceful-degrade
// fallback — there is no second media catalog to read from.

// Every adapter is fail-closed: a missing dependency surfaces a typed error
// at call time, never a silent no-op path. Each call emits structured zap
// logs so the upstream preparation timeline is reconstructible from the
// server log alone.

import (
	"context"
	"errors"
	"time"

	cliprender "github.com/Marcuss-ops/PipelineGen/internal/capabilities/cliprender"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset"
	drivepkg "github.com/Marcuss-ops/PipelineGen/internal/platform/drive"
	"go.uber.org/zap"
)

// ── AssetMaterializer ────────────────────────────────────────────────

// ClipRenderMaterializer ensures the asset bytes are local. Precedence:
// (1) the registry's local_path when the file exists, (2) a content-addressed
// scratch copy already downloaded in a prior run, (3) a fresh Drive download
// into scratch. A missing local copy AND missing Drive source fails closed.
// ClipRenderMaterializer is the clip.render-facing adapter that delegates
// every asset type (video, image, watermark, background) to the single
// CanonicalAssetMaterializer.
type ClipRenderMaterializer struct {
	canonical *drivepkg.CanonicalAssetMaterializer
	log       *zap.Logger
}

// NewClipRenderMaterializer wires the materializer over the canonical
// implementation. log is required so every materialize call is observable.
func NewClipRenderMaterializer(drive drivepkg.Reader, scratchDir string, log *zap.Logger) (*ClipRenderMaterializer, error) {
	if log == nil {
		log = zap.NewNop()
	}
	canonical, err := drivepkg.NewCanonicalAssetMaterializer(drive, scratchDir, log)
	if err != nil {
		return nil, err
	}
	return &ClipRenderMaterializer{canonical: canonical, log: log}, nil
}

// WithObjectStore attaches the content-addressed object store as the fallback
// source for rendered assets: a clip.render output or an awaited sequence
// artifact has no local copy and no Drive original, so the sequence phase can
// only assemble its siblings if the materializer can fetch them by digest.
// Returns the receiver for chaining at the composition root.
func (m *ClipRenderMaterializer) WithObjectStore(source drivepkg.ObjectSource) *ClipRenderMaterializer {
	if m != nil && m.canonical != nil {
		m.canonical.WithObjectStore(source)
	}
	return m
}

func (m *ClipRenderMaterializer) Materialize(ctx context.Context, ref cliprender.AssetRef) (*cliprender.MaterializedAsset, error) {
	if m == nil || m.canonical == nil {
		return nil, errors.New("clip.render: Drive reader not wired (asset materialization requires it)")
	}
	t0 := time.Now()
	m.log.Info("clip.render.materialize.start",
		zap.String("subsystem", "cliprender_materializer"),
		zap.String("asset_id", ref.AssetID),
		zap.String("title", ref.Title),
		zap.String("local_path", ref.LocalPath),
		zap.String("drive_file_id", ref.DriveFileID),
	)

	// Derive the extension from the media type when possible.
	ext := ".mp4"
	switch ref.MediaType {
	case "audio", "sound_effect":
		ext = ".m4a"
	case "image":
		ext = ".jpg"
	case "watermark":
		ext = ".png"
	}

	result, err := m.canonical.Materialize(ctx, drivepkg.MaterializeRequest{
		AssetID:     ref.AssetID,
		DriveFileID: ref.DriveFileID,
		// MEDIA-IDENTITY (Sept 2026): ExpectedSHA256 is a content-address slot
		// (drive.Materialize verifies the downloaded bytes against it), and the
		// ref field is named ContentSHA256 for historical reasons, so the value is
		// RESOLVED through the canonical rule: only a 64-hex SHA-256 becomes the
		// expected address. An EMPTY result here is the honest state — the asset's
		// byte identity is not known, so the download cannot be verified against
		// an address and the materializer proceeds unverified rather than being
		// handed an MD5 to compare as though it were a SHA-256 (which could only
		// ever mismatch and reject a perfectly good file).
		ExpectedSHA256: asset.ResolveContentAddress(ref.ContentSHA256),
		Extension:      ext,
		RegisteredPath: ref.LocalPath,
	})
	if err != nil {
		m.log.Error("clip.render.materialize.failed",
			zap.String("subsystem", "cliprender_materializer"),
			zap.String("asset_id", ref.AssetID),
			zap.Int64("duration_ms", time.Since(t0).Milliseconds()),
			zap.Error(err),
		)
		return nil, err
	}

	m.log.Info("clip.render.materialize.done",
		zap.String("subsystem", "cliprender_materializer"),
		zap.String("asset_id", ref.AssetID),
		zap.String("title", ref.Title),
		zap.String("branch", result.OriginTag()),
		zap.Bool("cache_hit", result.FromCache),
		zap.Bool("from_cache", result.FromCache),
		zap.String("local_path", result.LocalPath),
		zap.String("sha256", result.SHA256),
		zap.Int64("size_bytes", result.SizeBytes),
		zap.Int64("total_ms", time.Since(t0).Milliseconds()),
	)

	return &cliprender.MaterializedAsset{
		AssetID:    ref.AssetID,
		Title:      ref.Title,
		LocalPath:  result.LocalPath,
		SHA256:     result.SHA256,
		SizeBytes:  result.SizeBytes,
		DurationMS: ref.DurationMS,
		FromCache:  result.FromCache,
		// Carry the source identity past materialization: the local path is a
		// content-addressed scratch file, so the acquisition chain would
		// otherwise have no video id / clip window to fetch subtitles for.
		VideoID:     ref.VideoID,
		DriveFileID: ref.DriveFileID,
		StartSec:    ref.StartSec,
		EndSec:      ref.EndSec,
	}, nil
}
