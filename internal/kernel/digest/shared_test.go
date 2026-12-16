package digest

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestSharedIsOneInstance pins the contract the layers rely on: every caller
// that has no reason to inject a hasher gets the SAME memo. Before Shared(),
// four construction sites each called NewVerifier and could hash one 20 MB
// source once per layer.
func TestSharedIsOneInstance(t *testing.T) {
	shared := Shared()
	if shared == nil || shared != Shared() {
		t.Fatal("Shared() must return one stable, non-nil verifier")
	}
	if fresh := NewVerifier(nil); fresh == Shared() {
		t.Fatal("NewVerifier must stay an independent instance for callers with their own hasher")
	}
}

// TestSharedMemoIsVisibleToEveryConsumer proves the shared state is observable
// from a different construction path. The file is rewritten with the SAME size
// and the SAME modification time, which is exactly what the (size, modTime)
// validity rule treats as unchanged: the shared verifier answers from its memo
// with the digest it already recorded, while an independent verifier must
// re-read the bytes and report the new digest.
func TestSharedMemoIsVisibleToEveryConsumer(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "source.mp4")
	if err := os.WriteFile(path, []byte("AAAA"), 0o600); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}

	first, _, err := Shared().Verify(path)
	if err != nil {
		t.Fatal(err)
	}

	// Same length, different content, same mtime: only a memo can tell.
	if err := os.WriteFile(path, []byte("BBBB"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}

	memoized, _, err := Shared().Verify(path)
	if err != nil {
		t.Fatal(err)
	}
	if memoized != first {
		t.Fatalf("shared verifier re-read the file: %s != %s", memoized, first)
	}

	independent, _, err := NewVerifier(nil).Verify(path)
	if err != nil {
		t.Fatal(err)
	}
	if independent == first {
		t.Fatalf("independent verifier reused the shared memo: %s", independent)
	}
	_ = time.Now
}
