// Package capabilities — audio_asset_resolver_adapter_test.go: regression
// guards for the AudioAssetSource adapter, specifically the certified
// duration handoff. The loop expander can only be deterministic when the
// resolved asset carries DurationUS from the canonical asset registry, so
// the adapter must project Asset.Duration (registry `duration_ms` column)
// into ResolvedAudioAsset.DurationUS — never probe the file, never guess.
package audio

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	asset "github.com/Marcuss-ops/PipelineGen/internal/kernel/asset"

	"github.com/stretchr/testify/require"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/mediaregistry"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset/detail"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/drive"
	"google.golang.org/api/googleapi"
)

// fakeAssetStore is a minimal in-memory detail.Store for the adapter tests.
// It returns the seeded Details for a requested id and is otherwise inert
// (the adapter only ever calls Get).
type fakeAssetStore struct {
	byID map[string]*asset.Details
}

func (f *fakeAssetStore) Get(_ context.Context, id string) (*asset.Details, error) {
	if details, ok := f.byID[id]; ok {
		return details, nil
	}
	return nil, os.ErrNotExist
}

func (f *fakeAssetStore) List(context.Context, asset.Filter) ([]*asset.Summary, error) {
	return nil, nil
}
func (f *fakeAssetStore) Save(context.Context, *asset.Details) error { return nil }
func (f *fakeAssetStore) Delete(context.Context, string) error       { return nil }

// newTestAudioAdapter builds an adapter wired to a no-op materializer.
// The materializer only passes through registered local paths; it fails
// closed when no local path exists and no Drive source is available.
func newTestAudioAdapter(t *testing.T, byID map[string]*asset.Details) *AudioAssetSourceAdapter {
	canonical, err := drive.NewCanonicalAssetMaterializer(&testDriveReader{t: t}, t.TempDir(), nil)
	require.NoError(t, err)
	return NewAudioAssetSourceAdapter(detail.NewService(&fakeAssetStore{byID: byID}, nil), canonical)
}

// testDriveReader is a drive.Reader stub that works for test-only
// registered-local-path usage — the DownloadFile branch is never hit in
// these tests.
type testDriveReader struct{ t *testing.T }

func (r *testDriveReader) DownloadFile(_ context.Context, _ string) (io.ReadCloser, string, error) {
	r.t.Fatal("unexpected DownloadFile call in audio adapter test")
	panic("unreachable")
}
func (r *testDriveReader) GetFileMD5(_ context.Context, _ string) (string, error) {
	return "", nil
}
func (r *testDriveReader) GetFileMeta(_ context.Context, _ string) (*drive.FileMeta, error) {
	return nil, nil
}
func (r *testDriveReader) ListFiles(_ context.Context, _ string) ([]drive.DriveFileInfo, error) {
	return nil, nil
}
func (r *testDriveReader) FindFileByName(_ context.Context, _, _ string) (drive.ExistingFileLookup, error) {
	return drive.ExistingFileLookup{}, nil
}
func (r *testDriveReader) FileIsNotTrashed(_ context.Context, _ string) (bool, error) {
	return true, nil
}
func (r *testDriveReader) FileExists(_ context.Context, _ string) (bool, error) {
	return false, nil
}
func (r *testDriveReader) SearchFiles(_ context.Context, _ string) ([]drive.DriveFileInfo, error) {
	return nil, nil
}

var _ drive.Reader = (*testDriveReader)(nil)

// fakeAssetMaterializer records the request and returns the exact result the
// adapter must project. It is the narrow seam that proves the registry fallback
// does not silently invent bytes or identity.
type fakeAssetMaterializer struct {
	req    drive.MaterializeRequest
	result *drive.MaterializeResult
	err    error
}

func (f *fakeAssetMaterializer) Materialize(_ context.Context, req drive.MaterializeRequest) (*drive.MaterializeResult, error) {
	f.req = req
	return f.result, f.err
}

type sequenceMaterializer struct {
	requests []drive.MaterializeRequest
	errors   []error
	result   *drive.MaterializeResult
}

func (m *sequenceMaterializer) Materialize(_ context.Context, req drive.MaterializeRequest) (*drive.MaterializeResult, error) {
	m.requests = append(m.requests, req)
	index := len(m.requests) - 1
	if index < len(m.errors) && m.errors[index] != nil {
		return nil, m.errors[index]
	}
	return m.result, nil
}

// TestResolveOverlayBackgroundMaterializesMissingRegistryPlate pins r110: a
// registry-owned plate with no media-catalog row and no local fixture is
// downloaded through the canonical materializer with its Drive identity and
// certified SHA, instead of failing after selection.
func TestResolveOverlayBackgroundMaterializesMissingRegistryPlate(t *testing.T) {
	t.Chdir(t.TempDir())
	plate, ok := mediaregistry.LookupEditorialBackground("drive-background-02")
	require.True(t, ok)
	materializer := &fakeAssetMaterializer{result: &drive.MaterializeResult{
		LocalPath: "/cache/drive-background-02.mp4", SHA256: plate.SHA256,
	}}
	adapter := NewAudioAssetSourceAdapter(nil, materializer)

	got, err := adapter.ResolveOverlayBackground(context.Background(), "drive-background-02")
	require.NoError(t, err)
	require.Equal(t, plate.ID, got.AssetID)
	require.Equal(t, materializer.result.LocalPath, got.LocalPath)
	require.Equal(t, plate.SHA256, got.SHA256)
	require.Equal(t, plate.MediaType, got.MediaType)
	require.Equal(t, plate.DriveFileID, materializer.req.DriveFileID)
	require.Equal(t, plate.SHA256, materializer.req.ExpectedSHA256)
	require.Equal(t, ".mp4", materializer.req.Extension)
}

func TestResolveOverlayBackgroundRetriesSameDigestAliasOnlyOnDriveNotFound(t *testing.T) {
	t.Chdir(t.TempDir())
	plate, ok := mediaregistry.LookupEditorialBackground("drive-background-01")
	require.True(t, ok)
	materializer := &sequenceMaterializer{
		errors: []error{fmt.Errorf("requested alias: %w", &googleapi.Error{Code: 404})},
		result: &drive.MaterializeResult{LocalPath: "/cache/verified.mp4", SHA256: plate.SHA256},
	}
	adapter := NewAudioAssetSourceAdapter(nil, materializer)

	got, err := adapter.ResolveOverlayBackground(context.Background(), plate.ID)
	require.NoError(t, err)
	require.Equal(t, plate.ID, got.AssetID, "public alias remains stable")
	require.Equal(t, plate.SHA256, got.SHA256)
	require.Len(t, materializer.requests, 2)
	require.Equal(t, plate.DriveFileID, materializer.requests[0].DriveFileID)
	require.Equal(t, "drive-background-05", materializer.requests[1].AssetID)
	require.Equal(t, plate.SHA256, materializer.requests[1].ExpectedSHA256)
}

func TestResolveOverlayBackgroundDoesNotRetryNon404MaterializationError(t *testing.T) {
	t.Chdir(t.TempDir())
	plate, ok := mediaregistry.LookupEditorialBackground("drive-background-01")
	require.True(t, ok)
	materializer := &sequenceMaterializer{errors: []error{errors.New("temporary network failure")}}
	adapter := NewAudioAssetSourceAdapter(nil, materializer)

	_, err := adapter.ResolveOverlayBackground(context.Background(), plate.ID)
	require.ErrorContains(t, err, "temporary network failure")
	require.Len(t, materializer.requests, 1)
}

// TestAudioAssetSourceAdapterCarriesCertifiedDuration certifies the
// registry's certified duration (Asset.Duration, loaded from duration_ms)
// reaches ResolvedAudioAsset.DurationUS, alongside the verified local path.
func TestAudioAssetSourceAdapterCarriesCertifiedDuration(t *testing.T) {
	dir := t.TempDir()
	local := filepath.Join(dir, "bgm.m4a")
	require.NoError(t, os.WriteFile(local, []byte("audio"), 0o600))

	audioAsset := &asset.Asset{ID: "bgm_20s", MediaType: asset.MediaTypeAudio, Duration: 20 * time.Second}
	audioAsset.SetLocalPath(local)

	adapter := newTestAudioAdapter(t, map[string]*asset.Details{
		"bgm_20s": {Asset: audioAsset},
	})

	resolved, err := adapter.ResolveAudioAsset(context.Background(), "bgm_20s")
	require.NoError(t, err)
	require.Equal(t, "bgm_20s", resolved.AssetID)
	require.Equal(t, local, resolved.Path)
	require.Equal(t, int64(20_000_000), resolved.DurationUS)
}

// TestAudioAssetSourceAdapter_SoundEffectCarriesCertifiedDuration mirrors
// the BGM case for sound_effect assets: the gate accepts the media type and
// the duration is still projected from the registry.
func TestAudioAssetSourceAdapter_SoundEffectCarriesCertifiedDuration(t *testing.T) {
	dir := t.TempDir()
	local := filepath.Join(dir, "whoosh.m4a")
	require.NoError(t, os.WriteFile(local, []byte("audio"), 0o600))

	sfxAsset := &asset.Asset{ID: "sfx_whoosh", MediaType: asset.MediaTypeSoundEffect, Duration: 2 * time.Second}
	sfxAsset.SetLocalPath(local)

	adapter := newTestAudioAdapter(t, map[string]*asset.Details{
		"sfx_whoosh": {Asset: sfxAsset},
	})

	resolved, err := adapter.ResolveAudioAsset(context.Background(), "sfx_whoosh")
	require.NoError(t, err)
	require.Equal(t, "sfx_whoosh", resolved.AssetID)
	require.Equal(t, int64(2_000_000), resolved.DurationUS)
}

// TestAudioAssetSourceAdapter_ZeroDurationIsPreserved certifies that a
// registry asset without a recorded duration yields DurationUS == 0 (not a
// guessed probe value) — the loop expander fails closed on it downstream.
func TestAudioAssetSourceAdapter_ZeroDurationIsPreserved(t *testing.T) {
	dir := t.TempDir()
	local := filepath.Join(dir, "bgm.m4a")
	require.NoError(t, os.WriteFile(local, []byte("audio"), 0o600))

	audioAsset := &asset.Asset{ID: "bgm_unknown", MediaType: asset.MediaTypeAudio}
	audioAsset.SetLocalPath(local)

	adapter := newTestAudioAdapter(t, map[string]*asset.Details{
		"bgm_unknown": {Asset: audioAsset},
	})

	resolved, err := adapter.ResolveAudioAsset(context.Background(), "bgm_unknown")
	require.NoError(t, err)
	require.Equal(t, int64(0), resolved.DurationUS)
}

// TestAudioAssetSourceAdapter_RejectsNonAudioMediaType certifies the media
// type gate runs before any path resolution: a video clip asset never
// reaches the mixer even if it has a local path.
func TestAudioAssetSourceAdapter_RejectsNonAudioMediaType(t *testing.T) {
	dir := t.TempDir()
	local := filepath.Join(dir, "clip.mp4")
	require.NoError(t, os.WriteFile(local, []byte("video"), 0o600))

	clipAsset := &asset.Asset{ID: "clip_1", MediaType: asset.MediaTypeClip, Duration: 10 * time.Second}
	clipAsset.SetLocalPath(local)

	adapter := newTestAudioAdapter(t, map[string]*asset.Details{
		"clip_1": {Asset: clipAsset},
	})

	_, err := adapter.ResolveAudioAsset(context.Background(), "clip_1")
	require.Error(t, err)
	require.Contains(t, err.Error(), "media type")
}

// TestAudioAssetSourceAdapter_UnwiredRegistryFailsClosed certifies the
// nil-registry guard: the adapter must never fabricate a path when the
// registry is not wired.
func TestAudioAssetSourceAdapter_UnwiredRegistryFailsClosed(t *testing.T) {
	adapter := NewAudioAssetSourceAdapter(nil, nil)
	_, err := adapter.ResolveAudioAsset(context.Background(), "bgm_1")
	require.Error(t, err)
	require.Contains(t, err.Error(), "registry not wired")
}

func TestProbeFirstAudioStreamDurationUSConvertsSecondsToMicroseconds(t *testing.T) {
	probe := filepath.Join(t.TempDir(), "ffprobe")
	require.NoError(t, os.WriteFile(probe, []byte("#!/bin/sh\nprintf '15.022\\n'\n"), 0o700))
	t.Setenv("FFPROBE_PATH", probe)

	durationUS, err := probeFirstAudioStreamDurationUS(context.Background(), "/tmp/intro.mp4")
	require.NoError(t, err)
	require.Equal(t, int64(15_022_000), durationUS)
}
