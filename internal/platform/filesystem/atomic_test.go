package filesystem

import (
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
)

func writeStaged(t *testing.T, dir string, payload []byte) (string, string) {
	t.Helper()
	f, err := os.CreateTemp(dir, ".stage-*.part")
	if err != nil {
		t.Fatal(err)
	}
	name := f.Name()
	if _, err := f.Write(payload); err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return name, digest.SHA256String(string(payload))
}

// Sequential and reversed order must be idempotent for identical bytes and
// fail closed without replacing a different result already published.
func TestPublishStagedFileSequentialAndReversedOrder(t *testing.T) {
	dir := t.TempDir()
	first := []byte("first certified variant")
	second := []byte("different certified variant")

	stagedFirst, shaFirst := writeStaged(t, dir, first)
	dest := filepath.Join(dir, "variants", "v2", "first.mp4")
	if sha, size, err := PublishStagedFile(stagedFirst, dest, shaFirst, int64(len(first))); err != nil || sha != shaFirst || size != int64(len(first)) {
		t.Fatalf("publish first: sha=%q size=%d err=%v", sha, size, err)
	}
	// Publishing the same bytes again is a dedup success.
	stagedCopy, _ := writeStaged(t, dir, first)
	if _, _, err := PublishStagedFile(stagedCopy, dest, shaFirst, int64(len(first))); err != nil {
		t.Fatalf("republish identical bytes: %v", err)
	}
	// A different variant at the same path must be refused.
	stagedSecond, shaSecond := writeStaged(t, dir, second)
	if _, _, err := PublishStagedFile(stagedSecond, dest, shaSecond, int64(len(second))); err == nil {
		t.Fatal("different bytes replaced an existing published result")
	}
	got, err := os.ReadFile(dest)
	if err != nil || string(got) != string(first) {
		t.Fatalf("destination = %q/%v, want unchanged %q", got, err, first)
	}

	// Reversed order on a fresh destination: second wins, first is refused.
	reversedDest := filepath.Join(dir, "variants", "v2", "reversed.mp4")
	if _, _, err := PublishStagedFile(stagedSecond, reversedDest, shaSecond, int64(len(second))); err != nil {
		t.Fatalf("reversed publish: %v", err)
	}
	stagedFirstAgain, _ := writeStaged(t, dir, first)
	if _, _, err := PublishStagedFile(stagedFirstAgain, reversedDest, shaFirst, int64(len(first))); err == nil {
		t.Fatal("reversed order replaced the first published result")
	}
	got, err = os.ReadFile(reversedDest)
	if err != nil || string(got) != string(second) {
		t.Fatalf("reversed destination = %q/%v, want %q", got, err, second)
	}
}

// Parallel producers of the same variant must converge on one complete file;
// parallel producers of different bytes must let one winner commit and never
// corrupt the destination.
func TestPublishStagedFileParallelSameBytes(t *testing.T) {
	dir := t.TempDir()
	payload := []byte("parallel identical certified variant")
	sha := digest.SHA256String(string(payload))
	dest := filepath.Join(dir, "variants", "v2", "parallel.mp4")

	const writers = 8
	var wg sync.WaitGroup
	errs := make(chan error, writers)
	for i := 0; i < writers; i++ {
		staged, _ := writeStaged(t, dir, payload)
		wg.Add(1)
		go func(staged string) {
			defer wg.Done()
			if _, _, err := PublishStagedFile(staged, dest, sha, int64(len(payload))); err != nil {
				errs <- err
			}
		}(staged)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("parallel identical publish failed: %v", err)
	}
	got, err := os.ReadFile(dest)
	if err != nil || string(got) != string(payload) {
		t.Fatalf("parallel destination = %q/%v, want complete payload", got, err)
	}
}

func TestPublishStagedFileParallelDifferentBytes(t *testing.T) {
	dir := t.TempDir()
	dest := filepath.Join(dir, "variants", "v2", "race.mp4")
	payloads := [][]byte{[]byte("variant A bytes"), []byte("variant B bytes"), []byte("variant C bytes")}
	var wg sync.WaitGroup
	var mu sync.Mutex
	winners := 0
	for _, payload := range payloads {
		staged, sha := writeStaged(t, dir, payload)
		wg.Add(1)
		go func(staged, sha string, payload []byte) {
			defer wg.Done()
			if _, _, err := PublishStagedFile(staged, dest, sha, int64(len(payload))); err == nil {
				mu.Lock()
				winners++
				mu.Unlock()
			}
		}(staged, sha, payload)
	}
	wg.Wait()
	if winners != 1 {
		t.Fatalf("winners = %d, want exactly 1", winners)
	}
	got, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	matched := false
	for _, payload := range payloads {
		if string(got) == string(payload) {
			matched = true
		}
	}
	if !matched {
		t.Fatalf("destination contains neither complete variant: %q", got)
	}
}

// A crash before publication leaves no destination file; a partial staged file
// that does not match the certified size is refused without exposing it.
func TestPublishStagedFileRejectsPartialStagedFile(t *testing.T) {
	dir := t.TempDir()
	payload := []byte("complete certified bytes")
	staged, sha := writeStaged(t, dir, payload[:5])
	dest := filepath.Join(dir, "variants", "v2", "partial.mp4")
	if _, _, err := PublishStagedFile(staged, dest, sha, int64(len(payload))); err == nil {
		t.Fatal("partial staged file must be refused")
	}
	if _, err := os.Stat(dest); !os.IsNotExist(err) {
		t.Fatalf("partial file exposed at destination (err=%v)", err)
	}
}
