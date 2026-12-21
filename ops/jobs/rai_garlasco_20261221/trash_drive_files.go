//go:build ignore

// One-off operational helper: trash the v1 Rai clip files superseded by the
// v2 (strategy=replace) re-submit. Run from the repository root:
//
//	go run ./ops/jobs/rai_garlasco_20261221/trash_drive_files.go \
//	    <drive-folder-id> <old-asset-id> [<old-asset-id> ...]
//
// Every asset id is matched against the Drive filename prefix inside the
// given folder; only exact prefix matches are trashed. Use the same
// credentials/token as the production uploader.
package main

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/platform/config"
	veloxdrive "github.com/Marcuss-ops/PipelineGen/internal/platform/drive"
	driveapi "google.golang.org/api/drive/v3"
)

func main() {
	if len(os.Args) < 3 {
		fmt.Fprintln(os.Stderr, "usage: trash_drive_files <folder-id> <asset-id>...")
		os.Exit(2)
	}
	folder := os.Args[1]
	want := map[string]bool{}
	for _, id := range os.Args[2:] {
		want[id] = false
	}
	ctx := context.Background()
	cfg, err := config.Get()
	if err != nil {
		fmt.Fprintln(os.Stderr, "config:", err)
		os.Exit(1)
	}
	svc, err := veloxdrive.NewDriveServiceFromFiles(ctx, cfg)
	if err != nil {
		fmt.Fprintln(os.Stderr, "drive service:", err)
		os.Exit(1)
	}
	pageToken := ""
	for {
		call := svc.Files.List().Q(fmt.Sprintf("'%s' in parents and trashed=false", folder)).
			Fields("nextPageToken,files(id,name,trashed)").PageSize(200).Context(ctx)
		if pageToken != "" {
			call = call.PageToken(pageToken)
		}
		list, err := call.Do()
		if err != nil {
			fmt.Fprintln(os.Stderr, "list:", err)
			os.Exit(1)
		}
		for _, f := range list.Files {
			for id := range want {
				if !strings.HasPrefix(f.Name, id) {
					continue
				}
				upd, err := svc.Files.Update(f.Id, &driveapi.File{Trashed: true}).
					Fields("id,name,trashed").Context(ctx).Do()
				if err != nil {
					fmt.Printf("ERR %s %v\n", id, err)
					os.Exit(1)
				}
				want[id] = true
				fmt.Printf("TRASH %s -> %s (%s) trashed=%v\n", id, upd.Id, upd.Name, upd.Trashed)
				break
			}
		}
		pageToken = list.NextPageToken
		if pageToken == "" {
			break
		}
	}
	missing := 0
	for id, done := range want {
		if !done {
			fmt.Printf("MISSING %s\n", id)
			missing++
		}
	}
	fmt.Printf("trashed %d/%d\n", len(want)-missing, len(want))
	if missing > 0 {
		os.Exit(1)
	}
}
