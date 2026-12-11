package runtimeenv

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadSetsMissingVariablesAndKeepsOverrides(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "pipelinegen.env")
	content := "" +
		"# canonical service environment\n" +
		"VELOX_ENV_TEST_ALPHA=from-file\n" +
		"export VELOX_ENV_TEST_BETA=\"quoted value\"\n" +
		"VELOX_ENV_TEST_GAMMA='single'\n" +
		"not a kv line\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("VELOX_ENV_TEST_ALPHA", "from-shell")
	os.Unsetenv("VELOX_ENV_TEST_BETA")
	os.Unsetenv("VELOX_ENV_TEST_GAMMA")
	t.Cleanup(func() {
		os.Unsetenv("VELOX_ENV_TEST_BETA")
		os.Unsetenv("VELOX_ENV_TEST_GAMMA")
	})

	loaded, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !loaded {
		t.Fatal("Load did not report the file as present")
	}
	if got := os.Getenv("VELOX_ENV_TEST_ALPHA"); got != "from-shell" {
		t.Fatalf("explicit env was overwritten: %q", got)
	}
	if got := os.Getenv("VELOX_ENV_TEST_BETA"); got != "quoted value" {
		t.Fatalf("beta = %q, want the unquoted value", got)
	}
	if got := os.Getenv("VELOX_ENV_TEST_GAMMA"); got != "single" {
		t.Fatalf("gamma = %q, want the unquoted value", got)
	}
}

func TestLoadMissingFileIsNotAnError(t *testing.T) {
	loaded, err := Load(filepath.Join(t.TempDir(), "absent.env"))
	if err != nil || loaded {
		t.Fatalf("missing file: loaded=%v err=%v, want false/nil", loaded, err)
	}
}
