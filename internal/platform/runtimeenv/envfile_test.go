package runtimeenv

import (
	"os"
	"path/filepath"
	"testing"
)

// TestLoadNeverImportsCredentials pins the authentication SSOT: the loader may
// supply paths, never a secret. A CLI that received the token here would
// bypass scripts/with-velox-auth.
func TestLoadNeverImportsCredentials(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "pipelinegen.env")
	content := "" +
		"VELOX_ENV_TEST_PATH=/var/lib/pipelinegen\n" +
		"VELOX_ADMIN_TOKEN=super-secret\n" +
		"AWS_SECRET_ACCESS_KEY=also-secret\n" +
		"SOME_PASSWORD=secret\n" +
		"QUASIKEY_WORD=not-a-secret-term\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"VELOX_ENV_TEST_PATH", "VELOX_ADMIN_TOKEN", "AWS_SECRET_ACCESS_KEY", "SOME_PASSWORD"} {
		_ = os.Unsetenv(key)
	}
	t.Cleanup(func() {
		for _, key := range []string{"VELOX_ENV_TEST_PATH", "VELOX_ADMIN_TOKEN", "AWS_SECRET_ACCESS_KEY", "SOME_PASSWORD"} {
			_ = os.Unsetenv(key)
		}
	})

	if _, err := Load(path); err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got := os.Getenv("VELOX_ENV_TEST_PATH"); got != "/var/lib/pipelinegen" {
		t.Fatalf("non-secret setting not loaded: %q", got)
	}
	for _, key := range []string{"VELOX_ADMIN_TOKEN", "AWS_SECRET_ACCESS_KEY", "SOME_PASSWORD"} {
		if got := os.Getenv(key); got != "" {
			t.Fatalf("%s was imported from the env file: %q", key, got)
		}
	}
}

func TestIsCredentialKey(t *testing.T) {
	for key, want := range map[string]bool{
		"VELOX_ADMIN_TOKEN":    true,
		"API_KEY":              true,
		"GEMINI_APIKEY":        true,
		"DB_PASSWORD":          true,
		"CLIENT_SECRET":        true,
		"PIPELINEGEN_ENV_FILE": false,
		"VELOX_DATA_DIR":       false,
		"":                     false,
	} {
		if got := IsCredentialKey(key); got != want {
			t.Fatalf("IsCredentialKey(%q) = %v, want %v", key, got, want)
		}
	}
}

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
	_ = os.Unsetenv("VELOX_ENV_TEST_BETA")
	_ = os.Unsetenv("VELOX_ENV_TEST_GAMMA")
	t.Cleanup(func() {
		_ = os.Unsetenv("VELOX_ENV_TEST_BETA")
		_ = os.Unsetenv("VELOX_ENV_TEST_GAMMA")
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
