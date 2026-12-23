package drive

import (
	"github.com/Marcuss-ops/PipelineGen/cmd/admin/internal/cli"

	"context"
	"fmt"
	"os"
	"strings"
	"time"

	driveapi "google.golang.org/api/drive/v3"

	"github.com/Marcuss-ops/PipelineGen/internal/app/wiring"
)

// RunRestoreDriveFiles moves Drive files out of the trash (trashed=false).
// It is the exact inverse of `trash-drive-files` and exists so a clip whose
// published copy was trashed while its catalog row stayed ACTIVE/INDEXED can be
// put back in place instead of deleting the asset row.
func RunRestoreDriveFiles(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("at least one Drive file ID is required")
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
	if root == nil || root.Drive == nil || root.Drive.DriveUploader == nil ||
		root.Drive.DriveUploader.Service == nil {
		return fmt.Errorf("drive service is not configured")
	}
	svc := root.Drive.DriveUploader.Service

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
	defer cancel()

	seen := make(map[string]struct{})
	restored, already, failed := 0, 0, 0
	for _, rawID := range args {
		for _, id := range strings.Split(rawID, ",") {
			id = strings.TrimSpace(id)
			if id == "" {
				continue
			}
			if _, ok := seen[id]; ok {
				continue
			}
			seen[id] = struct{}{}
			meta, err := svc.Files.Get(id).
				Fields("id, name, trashed, parents").
				SupportsAllDrives(true).
				Context(ctx).Do()
			if err != nil {
				fmt.Printf("  FAILED %s: %v\n", id, err)
				failed++
				continue
			}
			if !meta.Trashed {
				fmt.Printf("  already live: %s (%s)\n", id, meta.Name)
				already++
				continue
			}
			updated, err := svc.Files.Update(id, &driveapi.File{Trashed: false, ForceSendFields: []string{"Trashed"}}).
				Fields("id, trashed, parents").SupportsAllDrives(true).Context(ctx).Do()
			if err != nil {
				fmt.Fprintf(os.Stderr, "  FAILED to restore %s: %v\n", id, err)
				failed++
				continue
			}
			if updated != nil && updated.Trashed {
				fmt.Fprintf(os.Stderr, "  FAILED to restore %s: Drive still reports trashed=true\n", id)
				failed++
				continue
			}
			fmt.Printf("  restored: %s (%s)\n", meta.Name, id)
			restored++
		}
	}
	fmt.Printf("restore-drive-files complete: restored=%d already_live=%d failed=%d\n",
		restored, already, failed)
	if failed > 0 {
		return fmt.Errorf("restore-drive-files: %d file(s) failed", failed)
	}
	return nil
}
