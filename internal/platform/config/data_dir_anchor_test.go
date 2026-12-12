package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestGetFromPathAnchorsRelativeDataDir pins ticket
// rossella-izzo-clips-20261212/05: a relative storage.data_dir means "next to
// this config file", never "wherever the process happens to stand".
func TestGetFromPathAnchorsRelativeDataDir(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yaml")
	require.NoError(t, os.WriteFile(cfgPath, []byte("storage:\n  data_dir: data\n"), 0o600))
	t.Setenv("VELOX_DATA_DIR", "")

	// Run from an unrelated cwd: the anchored value must not depend on it.
	origCwd, err := os.Getwd()
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.Chdir(origCwd) })
	require.NoError(t, os.Chdir(t.TempDir()))

	cfg, err := GetFromPath(cfgPath)
	require.NoError(t, err)
	require.Equal(t, filepath.Join(dir, "data"), cfg.Storage.DataDir)
}

// TestGetFromPathKeepsAbsoluteDataDir is the control: an absolute value is the
// operator's explicit statement and is never rewritten.
func TestGetFromPathKeepsAbsoluteDataDir(t *testing.T) {
	dir := t.TempDir()
	absolute := filepath.Join(dir, "media-root")
	cfgPath := filepath.Join(dir, "config.yaml")
	require.NoError(t, os.WriteFile(cfgPath, []byte("storage:\n  data_dir: "+absolute+"\n"), 0o600))
	t.Setenv("VELOX_DATA_DIR", "")

	cfg, err := GetFromPath(cfgPath)
	require.NoError(t, err)
	require.Equal(t, absolute, cfg.Storage.DataDir)
}

// TestResolveDefaultConfigPathPrefersCwd keeps the historical lookup first.
func TestResolveDefaultConfigPathPrefersCwd(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "config.yaml"), []byte("storage:\n  data_dir: data\n"), 0o600))
	origCwd, err := os.Getwd()
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.Chdir(origCwd) })
	require.NoError(t, os.Chdir(dir))

	require.Equal(t, "config.yaml", resolveDefaultConfigPath())
}
