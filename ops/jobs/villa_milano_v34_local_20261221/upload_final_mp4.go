//go:build ignore

package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/Marcuss-ops/PipelineGen/internal/platform/config"
	veloxdrive "github.com/Marcuss-ops/PipelineGen/internal/platform/drive"
	"google.golang.org/api/drive/v3"
)

func main() {
	if len(os.Args) != 4 {
		fmt.Fprintf(os.Stderr, "usage: %s <parent_folder_id> <subfolder_name> <mp4_path>\n", os.Args[0])
		os.Exit(2)
	}
	parentID, subfolderName, mp4Path := os.Args[1], os.Args[2], os.Args[3]

	ctx := context.Background()
	cfg, err := config.Get()
	if err != nil {
		fmt.Fprintf(os.Stderr, "config error: %v\n", err)
		os.Exit(1)
	}
	svc, err := veloxdrive.NewDriveServiceFromFiles(ctx, cfg)
	if err != nil {
		fmt.Fprintf(os.Stderr, "drive init error: %v\n", err)
		os.Exit(1)
	}

	// Reuse existing subfolder if already present, otherwise create it.
	q := fmt.Sprintf("'%s' in parents and name = '%s' and mimeType = 'application/vnd.google-apps.folder' and trashed = false", parentID, subfolderName)
	list, err := svc.Files.List().Q(q).Fields("files(id,name)").PageSize(10).Context(ctx).Do()
	if err != nil {
		fmt.Fprintf(os.Stderr, "list subfolder error: %v\n", err)
		os.Exit(1)
	}
	var folderID string
	if len(list.Files) > 0 {
		folderID = list.Files[0].Id
		fmt.Printf("REUSED_FOLDER %s %s\n", folderID, list.Files[0].Name)
	} else {
		created, err := svc.Files.Create(&drive.File{
			Name:     subfolderName,
			MimeType: "application/vnd.google-apps.folder",
			Parents:  []string{parentID},
		}).Fields("id,name,webViewLink").Context(ctx).Do()
		if err != nil {
			fmt.Fprintf(os.Stderr, "create subfolder error: %v\n", err)
			os.Exit(1)
		}
		folderID = created.Id
		fmt.Printf("CREATED_FOLDER %s %s %s\n", folderID, created.Name, created.WebViewLink)
	}

	f, err := os.Open(mp4Path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "open mp4 error: %v\n", err)
		os.Exit(1)
	}
	defer f.Close()

	st, err := f.Stat()
	if err != nil {
		fmt.Fprintf(os.Stderr, "stat mp4 error: %v\n", err)
		os.Exit(1)
	}

	name := filepath.Base(mp4Path)
	uploaded, err := svc.Files.Create(&drive.File{
		Name:     name,
		MimeType: "video/mp4",
		Parents:  []string{folderID},
	}).Media(f).Fields("id,name,size,md5Checksum,webViewLink,parents").Context(ctx).Do()
	if err != nil {
		fmt.Fprintf(os.Stderr, "upload error: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("UPLOADED id=%s name=%s local_bytes=%d drive_bytes=%s md5=%s link=%s\n",
		uploaded.Id, uploaded.Name, st.Size(), uploaded.Size, uploaded.Md5Checksum, uploaded.WebViewLink)
}
