package mediareindex

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSplitIDsDeduplicates(t *testing.T) {
	got := SplitIDs(" a, b ,, a, c ")
	want := []string{"a", "b", "c"}
	if len(got) != len(want) {
		t.Fatalf("SplitIDs = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("SplitIDs = %v, want %v", got, want)
		}
	}
}

func TestReadEnvValue(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".env")
	if err := os.WriteFile(path, []byte("OTHER=1\nPIPELINEGEN_MEDIA_POSTGRES_DSN=\"postgres://x\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := ReadEnvValue(path, "PIPELINEGEN_MEDIA_POSTGRES_DSN"); got != "postgres://x" {
		t.Fatalf("ReadEnvValue = %q", got)
	}
	if got := ReadEnvValue(path, "MISSING"); got != "" {
		t.Fatalf("missing key = %q", got)
	}
}

func TestResolveDSNPrecedence(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".env")
	if err := os.WriteFile(path, []byte("PIPELINEGEN_MEDIA_POSTGRES_DSN=envfile\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := ResolveDSN("flag", path); got != "flag" {
		t.Fatalf("flag must win, got %q", got)
	}
	t.Setenv("PIPELINEGEN_MEDIA_POSTGRES_DSN", "envvar")
	if got := ResolveDSN("", path); got != "envvar" {
		t.Fatalf("env must win over file, got %q", got)
	}
	t.Setenv("PIPELINEGEN_MEDIA_POSTGRES_DSN", "")
	if got := ResolveDSN("", path); got != "envfile" {
		t.Fatalf("file fallback, got %q", got)
	}
}
