//go:build ignore

// Read-only inspection for the Malanga vector-enrichment job.
// Prints the canonical media_assets row fields that feed search_text + embedding.
package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"

	_ "github.com/jackc/pgx/v5/stdlib"
)

func main() {
	dsn := os.Getenv("PIPELINEGEN_MEDIA_POSTGRES_DSN")
	if dsn == "" {
		fmt.Fprintln(os.Stderr, "missing PIPELINEGEN_MEDIA_POSTGRES_DSN")
		os.Exit(2)
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		panic(err)
	}
	defer db.Close()
	ctx := context.Background()
	for _, id := range os.Args[1:] {
		var name, title, category, tags, metadataJSON, searchText, indexState, sourceURL string
		err := db.QueryRowContext(ctx, `
			SELECT COALESCE(name,''), COALESCE(title,''), COALESCE(category,''), COALESCE(tags,'[]'),
			       COALESCE(metadata_json,'{}'), COALESCE(search_text,''), COALESCE(index_state,''),
			       COALESCE(source_url,'')
			FROM media_assets WHERE id=$1`, id).Scan(
			&name, &title, &category, &tags, &metadataJSON, &searchText, &indexState, &sourceURL)
		if err != nil {
			fmt.Println(id, "ERR", err)
			continue
		}
		var meta map[string]any
		_ = json.Unmarshal([]byte(metadataJSON), &meta)
		keys := make([]string, 0, len(meta))
		for k := range meta {
			keys = append(keys, k)
		}
		fmt.Printf("=== %s\n", id)
		fmt.Printf("name: %q\ntitle: %q\ncategory: %q\ntags: %s\nindex_state: %s\nsource_url: %s\n",
			name, title, category, tags, indexState, sourceURL)
		fmt.Printf("metadata keys: %v\n", keys)
		fmt.Printf("meta.title: %v\nmeta.summary: %v\nmeta.topics: %v\nmeta.tags: %v\nmeta.description: %v\nmeta.vector_description: %v\n",
			meta["title"], meta["summary"], meta["topics"], meta["tags"], meta["description"], meta["vector_description"])
		if len(searchText) > 1600 {
			searchText = searchText[:1600] + "…"
		}
		fmt.Printf("search_text(%d): %s\n", len(searchText), searchText)
	}
}
