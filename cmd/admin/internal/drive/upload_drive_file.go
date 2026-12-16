package drive

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/Marcuss-ops/PipelineGen/cmd/admin/internal/cli"
	"github.com/Marcuss-ops/PipelineGen/internal/app/wiring"
	capdelivery "github.com/Marcuss-ops/PipelineGen/internal/capabilities/delivery"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/checksum"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/delivery"
)

// uploadIdentity is the streaming identity of the local file. It is computed
// once, before the upload, and travels with the request: the same bytes get the
// same idempotency key across retries and cross-session recovery.
type uploadIdentity struct {
	SHA256 string `json:"sha256"`
	MD5    string `json:"md5"`
	Size   int64  `json:"size_bytes"`
}

func identifyLocalFile(path string) (uploadIdentity, error) {
	f, err := os.Open(path)
	if err != nil {
		return uploadIdentity{}, err
	}
	defer func() { _ = f.Close() }()
	st, err := f.Stat()
	if err != nil {
		return uploadIdentity{}, err
	}
	sha := digest.NewSHA256()
	md5hex, err := checksum.LegacyMD5Reader(io.TeeReader(f, sha))
	if err != nil {
		return uploadIdentity{}, err
	}
	return uploadIdentity{
		SHA256: hex.EncodeToString(sha.Sum(nil)),
		MD5:    md5hex,
		Size:   st.Size(),
	}, nil
}

type uploadOutput struct {
	FileID   string `json:"file_id"`
	Name     string `json:"name"`
	Size     int64  `json:"size_bytes"`
	SHA256   string `json:"sha256"`
	MD5      string `json:"md5"`
	WebLink  string `json:"web_link,omitempty"`
	Verified bool   `json:"verified"`
	Reused   bool   `json:"reused"`
}

// RunUploadDriveFile is the canonical operator upload for large artifacts.
//
// It exists because the MCP Drive connector rejects files above ~512 MB, so
// 30–35 minute deliveries (785–1065 MB) were pushed by ad-hoc /tmp scripts with
// a double hop (worker → local → Drive) and no resume. The command uses the
// same chunked/resumable uploader as the renderer, derives a deterministic
// idempotency key from the bytes, and can verify the Drive-side MD5.
func RunUploadDriveFile(args []string) error {
	fs := flag.NewFlagSet("upload-drive-file", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	input := fs.String("input", "", "local file to upload (alias: --file)")
	folderID := fs.String("folder-id", "", "Google Drive destination folder ID (alias: --parent)")
	filename := fs.String("filename", "", "destination filename on Drive (default: basename) (alias: --name)")
	targetFileID := fs.String("target-file-id", "", "update this exact Drive file ID in place; validates that it is in --folder-id with the requested filename")
	// The ticket-shaped aliases are honoured alongside the historical names: an
	// operator must not have to remember two spellings of the same upload.
	fileAlias := fs.String("file", "", "alias of --input")
	parentAlias := fs.String("parent", "", "alias of --folder-id")
	nameAlias := fs.String("name", "", "alias of --filename")
	resume := fs.Bool("resume", false, "reuse an already-uploaded file with the same sha256 + destination instead of uploading again")
	description := fs.String("description", "", "optional Drive description")
	expectedSHA := fs.String("sha256", "", "expected hex SHA-256 (optional; the file is always hashed)")
	idemKey := fs.String("idempotency-key", "", "explicit idempotency key (default: derived from destination + SHA-256)")
	verifyMD5 := fs.Bool("verify-md5", false, "verify the Drive-side MD5 after upload")
	asJSON := fs.Bool("json", false, "emit one JSON object instead of text")
	timeout := fs.Duration("timeout", 2*time.Hour, "overall command timeout")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *input == "" {
		*input = *fileAlias
	}
	if *folderID == "" {
		*folderID = *parentAlias
	}
	if *filename == "" {
		*filename = *nameAlias
	}

	if *input == "" {
		return fmt.Errorf("-input is required")
	}
	if *folderID == "" {
		return fmt.Errorf("-folder-id is required")
	}
	if *filename == "" {
		*filename = filepathBase(*input)
	}
	if *timeout <= 0 {
		return fmt.Errorf("-timeout must be positive")
	}

	if _, err := os.Stat(*input); err != nil {
		return fmt.Errorf("input file unavailable: %w", err)
	}
	identity, err := identifyLocalFile(*input)
	if err != nil {
		return fmt.Errorf("hash input: %w", err)
	}
	if want := strings.TrimSpace(*expectedSHA); want != "" && !strings.EqualFold(want, identity.SHA256) {
		return fmt.Errorf("input SHA-256 %s does not match the declared %s", identity.SHA256, want)
	}
	key := strings.TrimSpace(*idemKey)
	if key == "" {
		key = capdelivery.DeriveIdempotencyKey(capdelivery.DestinationAdmin, *filename, identity.SHA256, 1)
	}

	cfg, log, cleanup, err := cli.AppLogger()
	if err != nil {
		return err
	}
	defer cleanup()

	root, _, rootCleanup, err := wiring.InitComposition(cfg, log)
	if err != nil {
		return fmt.Errorf("initialize composition: %w", err)
	}
	defer rootCleanup()

	if root == nil || root.Drive == nil || root.Drive.Publisher == nil {
		return fmt.Errorf("drive publisher is required for upload")
	}
	adminUpload, err := delivery.NewAdminUploadService(root.Drive.Publisher)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()

	if !*asJSON {
		fmt.Printf("Uploading %s (%d bytes, sha256=%s) to Drive folder %s as %s...\n",
			*input, identity.Size, identity.SHA256, *folderID, *filename)
	}
	policy := uploadConflictPolicy(*resume)
	result, err := adminUpload.Publish(ctx, delivery.AdminUploadCommand{
		LocalPath:      *input,
		FolderID:       *folderID,
		Filename:       *filename,
		TargetFileID:   *targetFileID,
		Description:    *description,
		ContentHash:    identity.SHA256,
		IdempotencyKey: key,
		SizeBytes:      identity.Size,
		ConflictPolicy: policy,
	})
	if err != nil {
		return fmt.Errorf("upload file: %w", err)
	}
	if result == nil || strings.TrimSpace(result.FileID) == "" {
		return fmt.Errorf("upload completed without a Drive file ID")
	}

	verified := false
	if *verifyMD5 {
		if root.Drive.DriveUploader == nil {
			return fmt.Errorf("-verify-md5 requested but the Drive uploader/reader is not wired")
		}
		remote, err := root.Drive.DriveUploader.GetFileMD5(ctx, result.FileID)
		if err != nil {
			return fmt.Errorf("verify Drive MD5: %w", err)
		}
		if !strings.EqualFold(strings.TrimSpace(remote), identity.MD5) {
			return fmt.Errorf("drive MD5 %q does not match local %q", remote, identity.MD5)
		}
		verified = true
	}

	out := uploadOutput{
		FileID: result.FileID, Name: *filename, Size: identity.Size,
		SHA256: identity.SHA256, MD5: identity.MD5, WebLink: result.WebViewLink,
		Verified: verified, Reused: result.Action == delivery.PublishActionSkipped,
	}
	if *asJSON {
		encoded, err := json.Marshal(out)
		if err != nil {
			return err
		}
		fmt.Println(string(encoded))
		return nil
	}
	verdict := ""
	if verified {
		verdict = " md5=verified"
	}
	fmt.Printf("File uploaded successfully: id=%s size=%d sha256=%s%s link=%s\n",
		out.FileID, out.Size, out.SHA256, verdict, out.WebLink)
	return nil
}

// uploadConflictPolicy is the resume contract: ConflictSkip + the deterministic
// key makes the uploader look the key up first, reuse the file when it exists,
// and only upload when it does not. Without --resume the historical overwrite
// behaviour is preserved.
func uploadConflictPolicy(resume bool) delivery.ConflictPolicy {
	if resume {
		return delivery.ConflictSkip
	}
	return delivery.ConflictOverwrite
}

// filepathBase avoids importing path/filepath in a file that already has a
// dependency-heavy import block; the basename semantics are the same.
func filepathBase(path string) string {
	trimmed := strings.TrimRight(path, string(os.PathSeparator))
	if idx := strings.LastIndex(trimmed, string(os.PathSeparator)); idx >= 0 {
		return trimmed[idx+1:]
	}
	return trimmed
}
