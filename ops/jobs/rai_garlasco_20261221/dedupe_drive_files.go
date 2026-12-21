//go:build ignore

// One-off operational helper: after the v2 replace re-upload, keep only the
// newest Drive file per deterministic asset id in each Rai clip folder.
// Run: go run ./ops/jobs/rai_garlasco_20261221/dedupe_drive_files.go <folder>...
package main

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"sort"

	"github.com/Marcuss-ops/PipelineGen/internal/platform/config"
	veloxdrive "github.com/Marcuss-ops/PipelineGen/internal/platform/drive"
	driveapi "google.golang.org/api/drive/v3"
)

var assetPrefix = regexp.MustCompile(`^(yt_[A-Za-z0-9_-]+_\d+_\d+_v1)_`)

type entry struct {
	id      string
	name    string
	created string
}

func main() {
	ctx := context.Background()
	cfg, err := config.Get()
	if err != nil {
		panic(err)
	}
	svc, err := veloxdrive.NewDriveServiceFromFiles(ctx, cfg)
	if err != nil {
		panic(err)
	}
	trashed := 0
	for _, folder := range os.Args[1:] {
		list, err := svc.Files.List().Q(fmt.Sprintf("'%s' in parents and trashed=false", folder)).
			Fields("files(id,name,createdTime)").PageSize(200).Context(ctx).Do()
		if err != nil {
			fmt.Println("ERR", folder, err)
			continue
		}
		groups := map[string][]entry{}
		for _, f := range list.Files {
			m := assetPrefix.FindStringSubmatch(f.Name)
			if m == nil {
				continue
			}
			groups[m[1]] = append(groups[m[1]], entry{f.Id, f.Name, f.CreatedTime})
		}
		for id, files := range groups {
			if len(files) < 2 {
				continue
			}
			sort.Slice(files, func(i, j int) bool { return files[i].created > files[j].created })
			for _, old := range files[1:] {
				if _, err := svc.Files.Update(old.id, &driveapi.File{Trashed: true}).
					Fields("id,trashed").Context(ctx).Do(); err != nil {
					fmt.Printf("ERR %s %v\n", old.id, err)
					continue
				}
				fmt.Printf("TRASH-OLD %s %s %s (kept %s)\n", id, old.id, old.created, files[0].id)
				trashed++
			}
		}
	}
	fmt.Println("trashed", trashed)
}
