//go:build ignore

package main

import (
	"context"
	"fmt"
	"os"

	"github.com/Marcuss-ops/PipelineGen/internal/platform/config"
	veloxdrive "github.com/Marcuss-ops/PipelineGen/internal/platform/drive"
)

func main() {
	ctx := context.Background()
	cfg, _ := config.Get()
	svc, err := veloxdrive.NewDriveServiceFromFiles(ctx, cfg)
	if err != nil {
		panic(err)
	}
	for _, folder := range os.Args[1:] {
		list, err := svc.Files.List().Q(fmt.Sprintf("'%s' in parents and trashed=false", folder)).
			Fields("files(id,name,createdTime,trashed)").PageSize(200).Context(ctx).Do()
		if err != nil {
			fmt.Println(folder, "ERR", err)
			continue
		}
		fmt.Println("FOLDER", folder, len(list.Files))
		for _, f := range list.Files {
			fmt.Println(" ", f.Id, f.CreatedTime, f.Name)
		}
	}
}
