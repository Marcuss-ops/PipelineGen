package drive

// materializer.go provides the CanonicalAssetMaterializer — the single,
// reusable mechanic that ensures an asset's bytes are available locally
// and content-verified.
//
// Every caller (clip.render, BGM/SFX resolver, localization, VidRush,
// images) should use this ONE implementation. The key invariants:
//
//   1. Cache is content-addressed: scratch/assets/<sha256>/source.<ext>
//      (when expectedSHA256 is known), not scratch/assets/<asset_id>.mp4.
//   2. The cache hit check verifies the computed SHA256 matches the
//      expected value — a stale cache silently serving wrong bytes is a
//      bug, not a feature. Verification is memoized per process by size
//      and modification time (digest.Verifier), so the full-file read
//      happens when the bytes enter the system, not once per consumer.
//   3. Downloads write to a .part file, verify the hash, fsync, then
//      atomically rename to the canonical path. An interrupted download
//      never leaves a partial file at the canonical location.
//   4. The extension is caller-specified — never hardcoded (.m4a, .mp4
//      forced on unrelated media types).
//   5. Fail-closed: a hash mismatch against expectedSHA256 is a typed
//      error; too-small/empty output is rejected.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
	"go.uber.org/zap"
	"golang.org/x/sync/singleflight"
)

// MaterializeRequest is the input for a single asset materialization.
//
// The bytes are resolved from the registered local copy, the content-addressed
// cache, the Drive original, or — for assets that have no local copy and no
// Drive original — the content-addressed object store attached with
// WithObjectStore.
// All fields except AssetID and DriveFileID are optional; the
// materializer degrades gracefully when expectedSHA256 or extension is
// unknown.
type MaterializeRequest struct {
	// AssetID is the canonical media_assets.id (for logging).
	AssetID string
	// DriveFileID is the canonical Drive file identifier for download.
	DriveFileID string `json:"-"`
	// ExpectedSHA256 is the canonical content SHA-256 for this asset
	// version. When non-empty the materializer content-addresses the
	// cache under scratch/<sha256>/source.<ext> AND verifies the
	// downloaded bytes match — a mismatch is a typed error.
	ExpectedSHA256 string
	// Extension is the file extension WITH the leading dot (".mp4",
	// ".m4a", ".png", ".wav"). Empty means no extension is appended.
	Extension string
	// RegisteredPath is the asset's registered local_path from SQLite.
	// When non-empty and the file exists, it is returned directly
	// (after hashing for verification).
	RegisteredPath string
}

// MaterializeResult is the output of a successful materialization.
type MaterializeResult struct {
	LocalPath string `json:"-"` // absolute path to the verified local file
	SHA256    string // hex-encoded SHA-256 of the bytes at LocalPath
	SizeBytes int64  // file size in bytes
	FromCache bool   // true if no download was performed
	Branch    string // internal branch name (for logging)
}

// OriginTag returns the branch label for observability.
func (r *MaterializeResult) OriginTag() string {
	if r == nil {
		return "nil"
	}
	if r.Branch != "" {
		return r.Branch
	}
	if r.FromCache {
		return "cache"
	}
	return "download"
}

// CanonicalAssetMaterializer is the single, reusable asset materializer
// for every asset type (video, audio, image, watermark, background,
// overlay). It is safe for concurrent use.
type CanonicalAssetMaterializer struct {
	reader     Reader
	scratchDir string
	log        *zap.Logger
	// verifier owns content verification for this materializer. Cache hits
	// are confirmed from the digest recorded when the bytes entered the
	// system (size+modtime keyed) instead of re-reading the whole file on
	// every call: a batch of N jobs over one source must hash it ONCE, not N
	// times. It is the shared kernel authority, so the clip.render layer and
	// this layer cannot disagree about what "already verified" means.
	verifier *digest.Verifier
	// downloads collapses same-path misses inside one process. The on-disk
	// protocol below remains safe across processes by using unique temp files
	// and no-overwrite winner adoption.
	downloads singleflight.Group
	// objects is the content-addressed object-store fallback. It is optional:
	// rendered clip/sequence artifacts live only there (no local copy, no Drive
	// original), while Drive-backed media never needs it.
	objects ObjectSource
}

// NewCanonicalAssetMaterializer builds the materializer. reader is the
// Drive download source; scratchDir is the root for cache assets (a
// subdirectory "assets" is created under it). log is required for
// structured observability of every materialize call.
func NewCanonicalAssetMaterializer(reader Reader, scratchDir string, log *zap.Logger) (*CanonicalAssetMaterializer, error) {
	if reader == nil {
		return nil, errors.New("canonical asset materializer: Drive reader is required")
	}
	if log == nil {
		log = zap.NewNop()
	}
	return &CanonicalAssetMaterializer{
		reader:     reader,
		scratchDir: scratchDir,
		log:        log,
		verifier:   digest.Shared(),
	}, nil
}

// WithObjectStore attaches the content-addressed object store as the fallback
// source for assets whose only location is the store (rendered clips and
// assembled sequences). A nil source disables the fallback, so a deployment
// without a store behaves exactly as before. Returns the receiver for
// chaining at the composition root.
func (m *CanonicalAssetMaterializer) WithObjectStore(source ObjectSource) *CanonicalAssetMaterializer {
	if m != nil {
		m.objects = source
	}
	return m
}

// Materialize ensures the asset bytes are local and content-verified.
//
// Precedence:
//  1. RegisteredPath: if the file exists at the registered SQLite path,
//     hash it, return it.
//  2. Content-addressed cache: if ExpectedSHA256 is non-empty, check
//     scratch/assets/<sha256>/source.<ext> — verify the hash, return on
//     match.
//  3. Legacy asset_id cache: check scratch/assets/<assetID><ext> — hash
//     it, return it.
//  4. Object store: when there is no Drive source but the content address
//     is known and a store is attached, fetch scratch/assets/<sha256>/
//     source.<ext> from the store, verify the hash, adopt the bytes.
//  5. Download: fetch from Drive into a .part file, hash-verify against
//     ExpectedSHA256 (when known), fsync, rename into the cache.
//
// Fail-closed: an asset with no local copy, no Drive source and no
// resolvable content address, a hash mismatch against ExpectedSHA256, or a
// zero-length output is a typed error.
func (m *CanonicalAssetMaterializer) Materialize(ctx context.Context, req MaterializeRequest) (*MaterializeResult, error) {
	if m == nil || m.reader == nil {
		return nil, errors.New("canonical asset materializer: Drive reader not wired")
	}
	t0 := time.Now()
	expected := cleanExpectedSHA256(req.ExpectedSHA256)

	m.log.Info("canonical_materializer.materialize.start",
		zap.String("asset_id", req.AssetID),
		zap.String("registered_path", req.RegisteredPath),
		zap.String("drive_file_id", req.DriveFileID),
		zap.String("expected_sha256", expected),
		zap.String("extension", req.Extension),
	)

	// (1) Registered local copy.
	if req.RegisteredPath != "" {
		if info, err := os.Stat(req.RegisteredPath); err == nil && !info.IsDir() {
			return m.verifyAndReturn(req.RegisteredPath, "registered_local", req, t0)
		}
	}

	// (2) Content-addressed cache: scratch/assets/<sha256>/source.<ext>
	if expected != "" {
		for _, casPath := range m.contentAddressedCandidates(expected, req.Extension) {
			info, statErr := os.Stat(casPath)
			if statErr != nil || info.IsDir() {
				continue
			}
			computed, size, hashErr := m.contentVerifier().Verify(casPath)
			if hashErr == nil && computed == expected {
				m.log.Info("canonical_materializer.materialize.done",
					zap.String("asset_id", req.AssetID),
					zap.String("branch", "cas_cache"),
					zap.Bool("cache_hit", true),
					zap.Bool("from_cache", true),
					zap.String("local_path", casPath),
					zap.Int64("size_bytes", size),
					zap.Int64("total_ms", time.Since(t0).Milliseconds()),
				)
				return &MaterializeResult{
					LocalPath: casPath,
					SHA256:    computed,
					SizeBytes: size,
					FromCache: true,
					Branch:    "cas_cache",
				}, nil
			}
			// Hash mismatch: the cached bytes are stale. Remove and
			// re-download. log as a warning — this is a cache integrity
			// anomaly the operator should investigate.
			m.log.Warn("canonical_materializer.cas_cache_mismatch",
				zap.String("asset_id", req.AssetID),
				zap.String("cached_path", casPath),
				zap.String("expected_sha256", expected),
				zap.String("computed_sha256", computed),
			)
			_ = os.Remove(casPath)
		}
	}

	// (3) Drive identity index (only useful when the content address is not
	// known yet). A previous consumer of the same drive_file_id may have
	// already downloaded and verified these bytes; its digest turns that into
	// the same content-addressed path a SHA-knowing consumer would use. This
	// is what stops the same clip being downloaded twice in one run (audio
	// analysis, then the clip materializer) and across runs.
	if expected == "" && req.DriveFileID != "" {
		if digest := m.lookupDriveDigest(req.DriveFileID); digest != "" {
			for _, indexPath := range m.contentAddressedCandidates(digest, req.Extension) {
				info, statErr := os.Stat(indexPath)
				if statErr != nil || info.IsDir() {
					continue
				}
				computed, size, hashErr := m.contentVerifier().Verify(indexPath)
				if hashErr == nil && computed == digest {
					m.log.Info("canonical_materializer.materialize.done",
						zap.String("asset_id", req.AssetID),
						zap.String("branch", "drive_index_cache"),
						zap.Bool("cache_hit", true),
						zap.Bool("from_cache", true),
						zap.String("drive_file_id", req.DriveFileID),
						zap.String("local_path", indexPath),
						zap.Int64("size_bytes", size),
						zap.Int64("total_ms", time.Since(t0).Milliseconds()),
					)
					return &MaterializeResult{
						LocalPath: indexPath,
						SHA256:    computed,
						SizeBytes: size,
						FromCache: true,
						Branch:    "drive_index_cache",
					}, nil
				}
			}
		}
	}

	// (4) Legacy asset_id cache (fallback when expectedSHA256 is unknown).
	if expected == "" {
		legacyPath := m.legacyPath(req.AssetID, req.Extension)
		if info, err := os.Stat(legacyPath); err == nil && !info.IsDir() {
			return m.verifyAndReturn(legacyPath, "legacy_cache", req, t0)
		}
	}

	// (5) Object-store fallback. A rendered clip or awaited sequence artifact has
	// no local copy and no Drive original: its only location is the
	// content-addressed store, and the digest is enough to fetch and verify it.
	// Without this branch a sequence could join its sibling renders only after
	// an operator copied the bytes and registered a local_path.
	if req.DriveFileID == "" && expected != "" && m.objects != nil {
		return m.downloadFromObjectStore(ctx, req, expected, t0)
	}

	// (6) Drive download.
	if req.DriveFileID == "" {
		m.log.Error("canonical_materializer.materialize.failed",
			zap.String("asset_id", req.AssetID),
			zap.String("branch", "no_drive_source"),
			zap.Int64("duration_ms", time.Since(t0).Milliseconds()),
		)
		return nil, fmt.Errorf("asset %q has neither a local copy, a Drive source, nor a content-addressed object-store fallback", req.AssetID)
	}
	return m.downloadAndVerify(ctx, req, expected, t0)
}

// verifyAndReturn hashes the file at path, optionally validates against
// ExpectedSHA256, and returns the result. It is used for the registered
// local path and legacy cache paths.
func (m *CanonicalAssetMaterializer) verifyAndReturn(path, branch string, req MaterializeRequest, t0 time.Time) (*MaterializeResult, error) {
	computed, size, err := m.contentVerifier().Verify(path)
	if err != nil {
		m.log.Error("canonical_materializer.materialize.failed",
			zap.String("asset_id", req.AssetID),
			zap.String("branch", branch),
			zap.Error(err),
		)
		return nil, fmt.Errorf("hash %s %q: %w", branch, path, err)
	}
	expected := cleanExpectedSHA256(req.ExpectedSHA256)
	if expected != "" && computed != expected {
		m.log.Error("canonical_materializer.materialize.failed",
			zap.String("asset_id", req.AssetID),
			zap.String("branch", branch),
			zap.String("expected_sha256", expected),
			zap.String("computed_sha256", computed),
		)
		return nil, fmt.Errorf("asset %q: %s hash mismatch: expected %s, got %s", req.AssetID, branch, expected, computed)
	}
	m.log.Info("canonical_materializer.materialize.done",
		zap.String("asset_id", req.AssetID),
		zap.String("branch", branch),
		zap.Bool("cache_hit", true),
		zap.Bool("from_cache", true),
		zap.String("local_path", path),
		zap.Int64("size_bytes", size),
		zap.Int64("total_ms", time.Since(t0).Milliseconds()),
	)
	return &MaterializeResult{
		LocalPath: path,
		SHA256:    computed,
		SizeBytes: size,
		FromCache: true,
		Branch:    branch,
	}, nil
}

// downloadAndVerify downloads the asset from Drive into a .part file,
// verifies the hash, and atomically renames into the appropriate cache
// location.
func (m *CanonicalAssetMaterializer) downloadAndVerify(ctx context.Context, req MaterializeRequest, expected string, t0 time.Time) (*MaterializeResult, error) {
	// Collapse concurrent misses for ONE source. Keying on the Drive identity
	// (not the per-consumer asset id) is what makes two different consumers of
	// the same bytes share a single download.
	key := strings.TrimSpace(req.DriveFileID)
	if key == "" {
		key = expected
	}
	if key == "" {
		key = req.AssetID
	}
	key += "\x00" + req.Extension
	value, err, _ := m.downloads.Do(key, func() (any, error) {
		return m.downloadAndVerifyLeader(ctx, req, expected, t0)
	})
	if err != nil {
		return nil, err
	}
	result, ok := value.(*MaterializeResult)
	if !ok || result == nil {
		return nil, fmt.Errorf("materialize asset %q: singleflight returned an invalid result", req.AssetID)
	}
	return result, nil
}

// downloadAndVerifyLeader performs one miss resolution. It is called through
// singleflight for in-process deduplication, while its unique temp file and
// no-overwrite adoption make concurrent processes safe too.
func (m *CanonicalAssetMaterializer) downloadAndVerifyLeader(ctx context.Context, req MaterializeRequest, expected string, t0 time.Time) (*MaterializeResult, error) {
	cacheDir := filepath.Join(m.scratchDir, "assets")
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		m.log.Error("canonical_materializer.materialize.failed",
			zap.String("asset_id", req.AssetID),
			zap.String("branch", "mkdir"),
			zap.Error(err),
		)
		return nil, fmt.Errorf("create scratch dir: %w", err)
	}

	// Determine the final cache path. When the content address is unknown the
	// bytes are written next to the cache and adopted under the digest they
	// actually hash to once the download completes, so an unverified consumer
	// still produces a content-addressed artifact the next consumer can find.
	var finalPath string
	if expected != "" {
		finalPath = m.contentAddressedPath(expected, req.Extension)
	}
	// Content-addressed paths include a per-hash directory. Ensure it exists
	// before creating the atomic .part file; Drive-only sources otherwise fail
	// before the download starts on a cold cache.
	downloadDir := cacheDir
	if finalPath != "" {
		downloadDir = filepath.Dir(finalPath)
	}
	if err := os.MkdirAll(downloadDir, 0o755); err != nil {
		return nil, fmt.Errorf("create materializer cache path: %w", err)
	}

	// If the final path already exists with the right hash, it was just
	// downloaded by a concurrent call or the CAS cache was populated.
	if finalPath != "" {
		if info, err := os.Stat(finalPath); err == nil && !info.IsDir() {
			computed, size, hashErr := m.contentVerifier().Verify(finalPath)
			if hashErr == nil {
				if expected == "" || computed == expected {
					m.log.Info("canonical_materializer.materialize.done",
						zap.String("asset_id", req.AssetID),
						zap.String("branch", "download_concurrent_cache"),
						zap.Bool("cache_hit", true),
						zap.Bool("from_cache", true),
						zap.String("local_path", finalPath),
						zap.Int64("size_bytes", size),
						zap.Int64("total_ms", time.Since(t0).Milliseconds()),
					)
					return &MaterializeResult{
						LocalPath: finalPath,
						SHA256:    computed,
						SizeBytes: size,
						FromCache: true,
						Branch:    "download_concurrent_cache",
					}, nil
				}
			}
		}
	}

	// Download to a unique temp file in the destination directory. A shared
	// finalPath+".part" lets concurrent processes truncate and remove each
	// other's bytes; CreateTemp gives every writer an independent inode.
	downloadStart := time.Now()

	rc, _, err := m.reader.DownloadFile(ctx, req.DriveFileID)
	if err != nil {
		m.log.Error("canonical_materializer.drive_download.failed",
			zap.String("asset_id", req.AssetID),
			zap.String("drive_file_id", req.DriveFileID),
			zap.Int64("duration_ms", time.Since(downloadStart).Milliseconds()),
			zap.Error(err),
		)
		return nil, fmt.Errorf("download asset %q from Drive: %w", req.AssetID, err)
	}
	defer func() { _ = rc.Close() }()

	out, err := os.CreateTemp(downloadDir, ".source-*.part")
	if err != nil {
		m.log.Error("canonical_materializer.materialize.failed",
			zap.String("asset_id", req.AssetID),
			zap.String("branch", "create_part"),
			zap.Error(err),
		)
		return nil, fmt.Errorf("create part file in %q: %w", downloadDir, err)
	}
	partPath := out.Name()
	defer func() { _ = os.Remove(partPath) }()
	m.log.Info("canonical_materializer.drive_download.start",
		zap.String("asset_id", req.AssetID),
		zap.String("drive_file_id", req.DriveFileID),
		zap.String("part_path", partPath),
		zap.String("final_path", finalPath),
	)

	n, copyErr := io.Copy(out, rc)

	// fsync before close to flush OS buffers.
	syncErr := out.Sync()
	closeErr := out.Close()

	computed, _, hashErr := m.contentVerifier().Verify(partPath)
	if copyErr == nil && hashErr != nil {
		copyErr = hashErr
	}

	// On any write/close error, clean up the part file.
	if copyErr != nil || closeErr != nil || syncErr != nil {
		if copyErr != nil {
			m.log.Error("canonical_materializer.materialize.failed",
				zap.String("asset_id", req.AssetID),
				zap.String("branch", "write_part"),
				zap.Int64("bytes_written", n),
				zap.Error(copyErr),
			)
			return nil, fmt.Errorf("write part file %q: %w", partPath, copyErr)
		}
		if syncErr != nil {
			m.log.Error("canonical_materializer.materialize.failed",
				zap.String("asset_id", req.AssetID),
				zap.String("branch", "sync_part"),
				zap.Error(syncErr),
			)
			return nil, fmt.Errorf("sync part file %q: %w", partPath, syncErr)
		}
		m.log.Error("canonical_materializer.materialize.failed",
			zap.String("asset_id", req.AssetID),
			zap.String("branch", "close_part"),
			zap.Error(closeErr),
		)
		return nil, fmt.Errorf("close part file %q: %w", partPath, closeErr)
	}

	if n <= 0 {
		m.log.Error("canonical_materializer.materialize.failed",
			zap.String("asset_id", req.AssetID),
			zap.String("branch", "empty_download"),
		)
		return nil, fmt.Errorf("asset %q downloaded empty from Drive", req.AssetID)
	}

	// Hash verification against expected SHA256.
	if expected != "" && computed != expected {
		m.log.Error("canonical_materializer.materialize.failed",
			zap.String("asset_id", req.AssetID),
			zap.String("branch", "hash_mismatch"),
			zap.String("expected_sha256", expected),
			zap.String("computed_sha256", computed),
		)
		return nil, fmt.Errorf("asset %q: downloaded hash %s does not match expected %s", req.AssetID, computed, expected)
	}

	// The verified digest is now the address of the bytes. For an unverified
	// request this is the moment the content-addressed path becomes known.
	if finalPath == "" {
		if computed == "" {
			return nil, fmt.Errorf("asset %q: downloaded bytes produced no digest", req.AssetID)
		}
		finalPath = m.contentAddressedPath(computed, req.Extension)
		if err := os.MkdirAll(filepath.Dir(finalPath), 0o755); err != nil {
			return nil, fmt.Errorf("create materializer cache path: %w", err)
		}
	}

	// Adopt the completed inode without overwriting another process's winner.
	// Both writers have verified the same expected digest, so the first link is
	// the winner and later writers reuse it after verification.
	if err := os.Link(partPath, finalPath); err != nil {
		if !os.IsExist(err) {
			return nil, fmt.Errorf("adopt part file %q as %q: %w", partPath, finalPath, err)
		}
		winnerSHA, winnerSize, winnerErr := m.contentVerifier().Verify(finalPath)
		if winnerErr == nil && (expected == "" || winnerSHA == expected) {
			return &MaterializeResult{
				LocalPath: finalPath,
				SHA256:    winnerSHA,
				SizeBytes: winnerSize,
				FromCache: true,
				Branch:    "download_concurrent_cache",
			}, nil
		}
		return nil, fmt.Errorf("materialize asset %q: existing cache winner %q is invalid (sha=%q err=%v)", req.AssetID, finalPath, winnerSHA, winnerErr)
	}
	// Persist the drive_file_id → digest join so the NEXT consumer (or run)
	// resolves these bytes without the content address and without the network.
	m.recordDriveDigest(req.DriveFileID, computed)

	m.log.Info("canonical_materializer.materialize.done",
		zap.String("asset_id", req.AssetID),
		zap.String("branch", "drive_download"),
		zap.Bool("cache_hit", false),
		zap.Bool("from_cache", false),
		zap.String("drive_file_id", req.DriveFileID),
		zap.String("local_path", finalPath),
		zap.String("computed_sha256", computed),
		zap.Int64("size_bytes", n),
		zap.Int64("download_ms", time.Since(downloadStart).Milliseconds()),
		zap.Int64("total_ms", time.Since(t0).Milliseconds()),
	)
	return &MaterializeResult{
		LocalPath: finalPath,
		SHA256:    computed,
		SizeBytes: n,
		FromCache: false,
	}, nil
}

// downloadFromObjectStore resolves one content address from the object store.
// It mirrors the Drive path's safety protocol: singleflight per content
// address, unique .part file, hash verification, and no-overwrite adoption of
// a concurrent winner.
func (m *CanonicalAssetMaterializer) downloadFromObjectStore(ctx context.Context, req MaterializeRequest, expected string, t0 time.Time) (*MaterializeResult, error) {
	key := "objectstore\x00" + expected + "\x00" + req.Extension
	value, err, _ := m.downloads.Do(key, func() (any, error) {
		return m.downloadFromObjectStoreLeader(ctx, req, expected, t0)
	})
	if err != nil {
		return nil, err
	}
	result, ok := value.(*MaterializeResult)
	if !ok || result == nil {
		return nil, fmt.Errorf("materialize asset %q: object store singleflight returned an invalid result", req.AssetID)
	}
	return result, nil
}

// downloadFromObjectStoreLeader performs one object-store miss resolution. The
// bytes land in the same content-addressed cache the Drive path uses, so the
// two sources are interchangeable for every later consumer.
func (m *CanonicalAssetMaterializer) downloadFromObjectStoreLeader(ctx context.Context, req MaterializeRequest, expected string, t0 time.Time) (*MaterializeResult, error) {
	finalPath := m.contentAddressedPath(expected, req.Extension)
	if info, statErr := os.Stat(finalPath); statErr == nil && !info.IsDir() {
		computed, size, hashErr := m.contentVerifier().Verify(finalPath)
		if hashErr == nil && computed == expected {
			m.log.Info("canonical_materializer.materialize.done",
				zap.String("asset_id", req.AssetID),
				zap.String("branch", "objectstore_concurrent_cache"),
				zap.Bool("cache_hit", true),
				zap.Bool("from_cache", true),
				zap.String("local_path", finalPath),
				zap.Int64("size_bytes", size),
				zap.Int64("total_ms", time.Since(t0).Milliseconds()),
			)
			return &MaterializeResult{
				LocalPath: finalPath,
				SHA256:    computed,
				SizeBytes: size,
				FromCache: true,
				Branch:    "objectstore_concurrent_cache",
			}, nil
		}
	}
	downloadDir := filepath.Dir(finalPath)
	if err := os.MkdirAll(downloadDir, 0o755); err != nil {
		return nil, fmt.Errorf("create materializer cache path: %w", err)
	}

	downloadStart := time.Now()
	rc, _, err := m.objects.DownloadObject(ctx, expected)
	if err != nil {
		m.log.Error("canonical_materializer.objectstore_download.failed",
			zap.String("asset_id", req.AssetID),
			zap.String("expected_sha256", expected),
			zap.Int64("duration_ms", time.Since(downloadStart).Milliseconds()),
			zap.Error(err),
		)
		return nil, fmt.Errorf("asset %q materialize from object store: %w", req.AssetID, err)
	}
	defer func() { _ = rc.Close() }()

	out, err := os.CreateTemp(downloadDir, ".source-*.part")
	if err != nil {
		return nil, fmt.Errorf("create part file in %q: %w", downloadDir, err)
	}
	partPath := out.Name()
	defer func() { _ = os.Remove(partPath) }()

	n, copyErr := io.Copy(out, rc)
	syncErr := out.Sync()
	closeErr := out.Close()

	computed, _, hashErr := m.contentVerifier().Verify(partPath)
	if copyErr == nil && hashErr != nil {
		copyErr = hashErr
	}
	if copyErr != nil {
		m.log.Error("canonical_materializer.objectstore_download.failed",
			zap.String("asset_id", req.AssetID),
			zap.String("branch", "write_part"),
			zap.Int64("bytes_written", n),
			zap.Error(copyErr),
		)
		return nil, fmt.Errorf("write object store part file %q: %w", partPath, copyErr)
	}
	if syncErr != nil {
		return nil, fmt.Errorf("sync object store part file %q: %w", partPath, syncErr)
	}
	if closeErr != nil {
		return nil, fmt.Errorf("close object store part file %q: %w", partPath, closeErr)
	}
	if n <= 0 {
		return nil, fmt.Errorf("asset %q downloaded empty from object store", req.AssetID)
	}
	if computed != expected {
		m.log.Error("canonical_materializer.objectstore_download.failed",
			zap.String("asset_id", req.AssetID),
			zap.String("branch", "hash_mismatch"),
			zap.String("expected_sha256", expected),
			zap.String("computed_sha256", computed),
		)
		return nil, fmt.Errorf("asset %q: object store hash %s does not match expected %s", req.AssetID, computed, expected)
	}

	if err := os.Link(partPath, finalPath); err != nil {
		if !os.IsExist(err) {
			return nil, fmt.Errorf("adopt object store download %q as %q: %w", partPath, finalPath, err)
		}
		winnerSHA, winnerSize, winnerErr := m.contentVerifier().Verify(finalPath)
		if winnerErr == nil && winnerSHA == expected {
			return &MaterializeResult{
				LocalPath: finalPath,
				SHA256:    winnerSHA,
				SizeBytes: winnerSize,
				FromCache: true,
				Branch:    "objectstore_concurrent_cache",
			}, nil
		}
		return nil, fmt.Errorf("materialize asset %q: existing object store cache winner %q is invalid (sha=%q err=%v)", req.AssetID, finalPath, winnerSHA, winnerErr)
	}

	m.log.Info("canonical_materializer.materialize.done",
		zap.String("asset_id", req.AssetID),
		zap.String("branch", "objectstore_download"),
		zap.Bool("cache_hit", false),
		zap.Bool("from_cache", false),
		zap.String("local_path", finalPath),
		zap.String("computed_sha256", computed),
		zap.Int64("size_bytes", n),
		zap.Int64("download_ms", time.Since(downloadStart).Milliseconds()),
		zap.Int64("total_ms", time.Since(t0).Milliseconds()),
	)
	return &MaterializeResult{
		LocalPath: finalPath,
		SHA256:    computed,
		SizeBytes: n,
		FromCache: false,
		Branch:    "objectstore_download",
	}, nil
}

// contentAddressedPath returns scratch/assets/<sha256>/source.<ext>.
func (m *CanonicalAssetMaterializer) contentAddressedPath(sha256, ext string) string {
	return filepath.Join(m.scratchDir, "assets", sha256, "source"+ext)
}

// contentAddressedCandidates lists the cache paths that may hold one digest:
// the requested extension first, then any other extension already materialized
// for the same bytes. Two consumers of one clip can derive different extensions
// (the audio reader trusts the Drive file name, the renderer derives it from the
// media type); the digest is what identifies the bytes, so a cache hit must not
// depend on the spelling of the suffix.
func (m *CanonicalAssetMaterializer) contentAddressedCandidates(sha256, ext string) []string {
	exact := m.contentAddressedPath(sha256, ext)
	matches, err := filepath.Glob(filepath.Join(m.scratchDir, "assets", sha256, "source.*"))
	if err != nil {
		return []string{exact}
	}
	out := make([]string, 0, 1+len(matches))
	out = append(out, exact)
	for _, match := range matches {
		if match != exact {
			out = append(out, match)
		}
	}
	return out
}

// driveIndexDir is the persistent drive_file_id → digest join. It lives beside
// the CAS (not under the OS temp dir) so the same clip resolved by two
// consumers, or by two runs, downloads once.
func (m *CanonicalAssetMaterializer) driveIndexDir() string {
	return filepath.Join(m.scratchDir, "index", "drive")
}

// driveDigestPath maps a Drive id to a safe file name. Ids are normally
// URL-safe tokens; anything else is hashed instead of sanitised so two ids can
// never collapse onto one pointer.
func (m *CanonicalAssetMaterializer) driveDigestPath(driveFileID string) string {
	safe := true
	for _, r := range driveFileID {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
		default:
			safe = false
		}
	}
	name := driveFileID
	if !safe {
		// The digest SSOT owns the algorithm: a direct crypto/sha256 import in
		// this package is a hard architecture gate (godlike/06).
		name = "h-" + digest.SHA256String(driveFileID)
	}
	return filepath.Join(m.driveIndexDir(), name)
}

// lookupDriveDigest returns the digest a previous download recorded for this
// Drive id, or "" when the id was never materialized here. A read error is
// indistinguishable from a miss on purpose: the index is an optimisation, so a
// missing or unreadable pointer falls through to the normal resolution path.
func (m *CanonicalAssetMaterializer) lookupDriveDigest(driveFileID string) string {
	driveFileID = strings.TrimSpace(driveFileID)
	if driveFileID == "" {
		return ""
	}
	raw, err := os.ReadFile(m.driveDigestPath(driveFileID))
	if err != nil {
		return ""
	}
	return cleanExpectedSHA256(strings.TrimSpace(string(raw)))
}

// recordDriveDigest writes the join atomically. A failure is logged and
// ignored: the bytes are already safely cached under their content address, so
// the only cost of a missing pointer is one extra Cache lookup next time.
func (m *CanonicalAssetMaterializer) recordDriveDigest(driveFileID, digest string) {
	driveFileID = strings.TrimSpace(driveFileID)
	digest = cleanExpectedSHA256(strings.TrimSpace(digest))
	if driveFileID == "" || digest == "" {
		return
	}
	path := m.driveDigestPath(driveFileID)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		m.log.Warn("canonical_materializer.drive_index.mkdir", zap.String("drive_file_id", driveFileID), zap.Error(err))
		return
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".digest-*.tmp")
	if err != nil {
		m.log.Warn("canonical_materializer.drive_index.create", zap.String("drive_file_id", driveFileID), zap.Error(err))
		return
	}
	tmpName := tmp.Name()
	defer func() { _ = os.Remove(tmpName) }()
	if _, err := tmp.WriteString(digest); err != nil {
		_ = tmp.Close()
		m.log.Warn("canonical_materializer.drive_index.write", zap.String("drive_file_id", driveFileID), zap.Error(err))
		return
	}
	if err := tmp.Close(); err != nil {
		m.log.Warn("canonical_materializer.drive_index.close", zap.String("drive_file_id", driveFileID), zap.Error(err))
		return
	}
	if err := os.Rename(tmpName, path); err != nil {
		m.log.Warn("canonical_materializer.drive_index.rename", zap.String("drive_file_id", driveFileID), zap.Error(err))
	}
}

// legacyPath returns scratch/assets/<assetID><ext> (used when
// expectedSHA256 is not known — a transitional path).
func (m *CanonicalAssetMaterializer) legacyPath(assetID, ext string) string {
	return filepath.Join(m.scratchDir, "assets", assetID+ext)
}

// ── helpers ─────────────────────────────────────────────────────────

// contentVerifier returns the materializer's verifier, tolerating a
// zero-value materializer (a nil verifier still hashes correctly, it just
// loses the memo).
func (m *CanonicalAssetMaterializer) contentVerifier() *digest.Verifier {
	if m == nil {
		return nil
	}
	return m.verifier
}

// copyFile copies src to dst (used as a fallback when os.Rename fails
// across device boundaries).

// cleanExpectedSHA256 returns the value when it is a canonical 64-char
// lowercase hex SHA-256, and "" otherwise. A prefixed, uppercase, or
// legacy hash must never be used for content-addressed caching.
func cleanExpectedSHA256(s string) string {
	if len(s) != 64 {
		return ""
	}
	for i := 0; i < 64; i++ {
		c := s[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return ""
		}
	}
	return s
}
