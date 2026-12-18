//go:build ignore

package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
)

type row struct {
	AssetID    string `json:"asset_id"`
	FolderID   string `json:"folder_id"`
	FolderPath string `json:"folder_path"`
}

func main() {
	if len(os.Args) < 3 {
		fmt.Fprintln(os.Stderr, "usage: patch_folders.go <check|apply> map.json")
		os.Exit(2)
	}
	mode := os.Args[1]
	raw, err := os.ReadFile(os.Args[2])
	if err != nil {
		panic(err)
	}
	var rows []row
	if err := json.Unmarshal(raw, &rows); err != nil {
		panic(err)
	}
	dsn := os.Getenv("PIPELINEGEN_MEDIA_POSTGRES_DSN")
	if dsn == "" {
		fmt.Fprintln(os.Stderr, "PIPELINEGEN_MEDIA_POSTGRES_DSN missing (use admin-service-env)")
		os.Exit(2)
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		panic(err)
	}
	defer db.Close()
	now := time.Now().UTC().Format(time.RFC3339)
	updated, same, missing := 0, 0, 0
	for _, r := range rows {
		var curID, curPath string
		err := db.QueryRow(`SELECT COALESCE(folder_id,''), COALESCE(folder_path,'') FROM media_assets WHERE id=$1`, r.AssetID).Scan(&curID, &curPath)
		if err == sql.ErrNoRows {
			missing++
			fmt.Printf("MISSING %s\n", r.AssetID)
			continue
		}
		if err != nil {
			panic(err)
		}
		if curID == r.FolderID && curPath == r.FolderPath {
			same++
			if mode == "check" {
				fmt.Printf("OK %s folder=%s path=%q\n", r.AssetID, curID, curPath)
			}
			continue
		}
		if mode == "check" {
			fmt.Printf("NEED %s now=(%s,%q) want=(%s,%q)\n", r.AssetID, curID, curPath, r.FolderID, r.FolderPath)
			updated++
			continue
		}
		res, err := db.Exec(`UPDATE media_assets SET folder_id = COALESCE(NULLIF($1, ''), folder_id), folder_path = COALESCE(NULLIF($2, ''), folder_path), updated_at = $3, updated_at_ts = NULLIF($3, '')::timestamptz WHERE id = $4`, r.FolderID, r.FolderPath, now, r.AssetID)
		if err != nil {
			panic(err)
		}
		if n, _ := res.RowsAffected(); n == 1 {
			updated++
		}
	}
	fmt.Printf("mode=%s total=%d updated=%d already_ok=%d missing=%d\n", mode, len(rows), updated, same, missing)
}
