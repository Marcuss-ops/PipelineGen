package wiring

import (
	"os"
	"path/filepath"
	"testing"
)

// TestMain gives the package a hermetic mediasampler worker.
//
// bin/ is a build artifact and is gitignored, so a clean checkout (and the
// CI checkout) has no bin/mediasampler. WireServices correctly fails closed at
// the media-ranker boundary when the worker is missing, which made the four
// composition tests fail for a reason that has nothing to do with the code they
// exercise. Compose against a stub executable instead: the tests assert the
// wiring graph, not the Rust worker, and an explicitly configured
// VELOX_RUST_MEDIASAMPLER_PATH always wins.
func TestMain(m *testing.M) {
	cleanup := func() {}
	if os.Getenv("VELOX_RUST_MEDIASAMPLER_PATH") == "" {
		dir, err := os.MkdirTemp("", "wiring-mediasampler-*")
		if err != nil {
			panic("wiring TestMain: create mediasampler stub dir: " + err.Error())
		}
		path := filepath.Join(dir, "mediasampler")
		if err := os.WriteFile(path, []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
			panic("wiring TestMain: write mediasampler stub: " + err.Error())
		}
		if err := os.Setenv("VELOX_RUST_MEDIASAMPLER_PATH", path); err != nil {
			panic("wiring TestMain: set VELOX_RUST_MEDIASAMPLER_PATH: " + err.Error())
		}
		cleanup = func() { _ = os.RemoveAll(dir) }
	}

	code := m.Run()
	cleanup()
	os.Exit(code)
}
