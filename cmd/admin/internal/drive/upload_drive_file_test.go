package drive

import (
	"crypto/md5"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/platform/delivery"
)

func TestIdentifyLocalFileStreamsCanonicalIdentity(t *testing.T) {
	body := []byte("large-artifact-bytes")
	path := filepath.Join(t.TempDir(), "artifact.mp4")
	if err := os.WriteFile(path, body, 0o640); err != nil {
		t.Fatal(err)
	}
	got, err := identifyLocalFile(path)
	if err != nil {
		t.Fatal(err)
	}
	sha := sha256.Sum256(body)
	sum := md5.Sum(body)
	if got.SHA256 != hex.EncodeToString(sha[:]) {
		t.Fatalf("sha256 = %s", got.SHA256)
	}
	if got.MD5 != hex.EncodeToString(sum[:]) {
		t.Fatalf("md5 = %s", got.MD5)
	}
	if got.Size != int64(len(body)) {
		t.Fatalf("size = %d", got.Size)
	}
}

func TestRunUploadDriveFileRejectsMissingRequiredFlagsBeforeComposition(t *testing.T) {
	err := RunUploadDriveFile([]string{"-input", "/tmp/does-not-matter.mp4"})
	if err == nil || !strings.Contains(err.Error(), "-folder-id is required") {
		t.Fatalf("error = %v, want the missing folder-id verdict", err)
	}
}

func TestRunUploadDriveFileRejectsMissingInput(t *testing.T) {
	err := RunUploadDriveFile(nil)
	if err == nil || !strings.Contains(err.Error(), "-input is required") {
		t.Fatalf("error = %v, want the missing input verdict", err)
	}
}

func TestRunUploadDriveFileAcceptsTicketShapedAliases(t *testing.T) {
	// --file is parsed and reaches the folder requirement.
	err := RunUploadDriveFile([]string{"--file", "/tmp/video.mp4"})
	if err == nil || !strings.Contains(err.Error(), "-folder-id is required") {
		t.Fatalf("error = %v, want the missing folder-id verdict after --file", err)
	}
	// --parent/--name are parsed too: the next gate is the local file check.
	err = RunUploadDriveFile([]string{"--file", "/tmp/definitely-absent.mp4", "--parent", "folder", "--name", "final.mp4"})
	if err == nil || !strings.Contains(err.Error(), "input file unavailable") {
		t.Fatalf("error = %v, want the input-unavailable verdict after --parent/--name", err)
	}
}

func TestUploadConflictPolicy(t *testing.T) {
	if got := uploadConflictPolicy(true); got != delivery.ConflictSkip {
		t.Fatalf("--resume policy = %v, want ConflictSkip", got)
	}
	if got := uploadConflictPolicy(false); got != delivery.ConflictOverwrite {
		t.Fatalf("default policy = %v, want ConflictOverwrite", got)
	}
}

func TestFilepathBaseHandlesTrailingSeparator(t *testing.T) {
	if got := filepathBase("/tmp/render/final.mp4"); got != "final.mp4" {
		t.Fatalf("base = %q", got)
	}
	if got := filepathBase("/tmp/render/"); got != "render" {
		t.Fatalf("base with trailing separator = %q", got)
	}
}
