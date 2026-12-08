package drive

import (
	"errors"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
)

func TestCASDownloadSameFilenameDifferentBytesCoexists(t *testing.T) {
	root := t.TempDir()
	a := strings.NewReader("drive-id-a bytes")
	b := strings.NewReader("drive-id-b bytes, different")

	pathA, shaA, sizeA, err := downloadDriveClipToCAS(root, a, ".mp4", 0)
	if err != nil {
		t.Fatalf("download A: %v", err)
	}
	pathB, shaB, sizeB, err := downloadDriveClipToCAS(root, b, ".mp4", 0)
	if err != nil {
		t.Fatalf("download B: %v", err)
	}
	if pathA == pathB || shaA == shaB {
		t.Fatalf("two payloads collided on %q (sha %s)", pathA, shaA)
	}
	for path, wantSize := range map[string]int64{pathA: sizeA, pathB: sizeB} {
		info, statErr := os.Stat(path)
		if statErr != nil || info.Size() != wantSize {
			t.Fatalf("CAS file %q size = %v, want %d", path, info, wantSize)
		}
	}
	if !strings.HasSuffix(pathA, shaA+".mp4") {
		t.Fatalf("path %q does not end with its content address", pathA)
	}
}

func TestCASDownloadIsAtomicOnStreamFailure(t *testing.T) {
	root := t.TempDir()
	src := io.MultiReader(strings.NewReader("partial"), errorReader{})
	path, _, _, err := downloadDriveClipToCAS(root, src, ".mp4", 0)
	if err == nil {
		t.Fatal("interrupted stream was accepted")
	}
	if path != "" {
		t.Fatalf("interrupted stream published %q", path)
	}
	entries, readErr := os.ReadDir(root)
	if readErr != nil {
		t.Fatalf("read CAS root: %v", readErr)
	}
	if len(entries) != 0 {
		t.Fatalf("interrupted stream left %d entries in CAS (temp file not cleaned)", len(entries))
	}
}

func TestCASDownloadRejectsSizeMismatchAndKeepsNoFile(t *testing.T) {
	root := t.TempDir()
	path, _, _, err := downloadDriveClipToCAS(root, strings.NewReader("12345"), ".mp4", 99)
	if err == nil || path != "" {
		t.Fatalf("size mismatch accepted: path=%q err=%v", path, err)
	}
	entries, _ := os.ReadDir(root)
	if len(entries) != 0 {
		t.Fatalf("size mismatch left %d entries", len(entries))
	}
}

func TestCASDownloadReusesVerifiedExistingBytes(t *testing.T) {
	root := t.TempDir()
	path, sha, size, err := downloadDriveClipToCAS(root, strings.NewReader("same bytes"), ".mp4", 0)
	if err != nil {
		t.Fatalf("first download: %v", err)
	}
	again, againSHA, againSize, err := downloadDriveClipToCAS(root, strings.NewReader("same bytes"), ".mp4", 0)
	if err != nil {
		t.Fatalf("second download: %v", err)
	}
	if again != path || againSHA != sha || againSize != size {
		t.Fatalf("identical bytes not reused: %q/%q vs %q/%q", again, againSHA, path, sha)
	}
	entries, _ := os.ReadDir(root)
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".part-") {
			t.Fatalf("temp file survived reuse: %s", entry.Name())
		}
	}
}

func TestCASDownloadReplacesCorruptAddress(t *testing.T) {
	root := t.TempDir()
	first, sha, _, err := downloadDriveClipToCAS(root, strings.NewReader("good bytes"), ".mp4", 0)
	if err != nil {
		t.Fatalf("seed: %v", err)
	}
	if err := os.WriteFile(first, []byte("corrupt"), 0o644); err != nil {
		t.Fatalf("corrupt: %v", err)
	}
	repaired, repairedSHA, _, err := downloadDriveClipToCAS(root, strings.NewReader("good bytes"), ".mp4", 0)
	if err != nil {
		t.Fatalf("repair: %v", err)
	}
	if repaired != first || repairedSHA != sha {
		t.Fatalf("repair moved the address: %q/%q vs %q/%q", repaired, repairedSHA, first, sha)
	}
	computed, _, err := digest.SHA256File(repaired)
	if err != nil || computed != sha {
		t.Fatalf("repaired bytes hash = %q (err %v), want %q", computed, err, sha)
	}
}

type errorReader struct{}

func (errorReader) Read([]byte) (int, error) { return 0, errors.New("stream interrupted") }
