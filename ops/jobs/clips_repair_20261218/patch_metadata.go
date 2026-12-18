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

type manifestItem struct {
	ClipID   string                 `json:"clip_id"`
	Metadata map[string]interface{} `json:"metadata"`
}

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: patch_metadata.go manifest.json")
		os.Exit(2)
	}
	raw, err := os.ReadFile(os.Args[1])
	if err != nil {
		panic(err)
	}
	var items []manifestItem
	if err := json.Unmarshal(raw, &items); err != nil {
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
	var dataType, colType string
	if err := db.QueryRow(`SELECT data_type, udt_name FROM information_schema.columns WHERE table_name='media_assets' AND column_name='metadata_json' LIMIT 1`).Scan(&dataType, &colType); err != nil {
		panic(err)
	}
	fmt.Printf("metadata_json column: data_type=%s udt=%s\n", dataType, colType)
	var castSuffix string
	if dataType == "jsonb" {
		castSuffix = "::jsonb"
	} else if dataType == "json" {
		castSuffix = "::json"
	} else {
		castSuffix = "::text"
	}
	now := time.Now().UTC().Format(time.RFC3339)
	updated := 0
	for _, it := range items {
		patchBytes, err := json.Marshal(it.Metadata)
		if err != nil {
			panic(err)
		}
		var q string
		if castSuffix == "::text" {
			q = fmt.Sprintf(`UPDATE media_assets SET metadata_json = ((COALESCE(NULLIF(metadata_json,''),'{}')::jsonb || $1::jsonb)::text), updated_at = $2 WHERE id = $3`)
		} else {
			q = fmt.Sprintf(`UPDATE media_assets SET metadata_json = (COALESCE(metadata_json::jsonb,'{}'::jsonb) || $1::jsonb)%s, updated_at = $2 WHERE id = $3`, castSuffix)
		}
		res, err := db.Exec(q, string(patchBytes), now, it.ClipID)
		if err != nil {
			panic(fmt.Errorf("%s: %w", it.ClipID, err))
		}
		n, _ := res.RowsAffected()
		if n == 1 {
			updated++
		} else {
			fmt.Printf("MISSING %s\n", it.ClipID)
		}
	}
	fmt.Printf("patched typed metadata on %d/%d assets\n", updated, len(items))
}
