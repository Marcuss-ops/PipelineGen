//go:build ignore

// Read-only analysis of the indexed Corrado Malanga clips in the canonical
// PostgreSQL media SSOT. Writes a JSON snapshot for the enrichment job.
package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"

	_ "github.com/jackc/pgx/v5/stdlib"
)

type row struct {
	ID             string
	FolderID       string
	FolderPath     string
	Name           string
	Title          string
	Tags           string
	IndexState     string
	Channel        string
	SourceTitle    string
	VideoID        string
	Summary        string
	Topics         string
	TagsMeta       string
	Description    string
	VectorDesc     string
	Mentioned      string
	SearchText     string
	TranscriptLen  int
	HasTranscript  bool
	EmbeddingModel string
	IndexedHash    string
	ContentHash    string
	CreatedAt      string
	DurationMS     int64
}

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
	q := `
	SELECT m.id, COALESCE(m.folder_id,''), COALESCE(m.folder_path,''), COALESCE(m.name,''),
	       COALESCE(m.title,''), COALESCE(m.tags,'[]'), COALESCE(m.index_state,''),
	       COALESCE(COALESCE(NULLIF(m.metadata_json,''),'{}')::jsonb->>'source_channel',''),
	       COALESCE(COALESCE(NULLIF(m.metadata_json,''),'{}')::jsonb->>'source_title',''),
	       COALESCE(COALESCE(NULLIF(m.metadata_json,''),'{}')::jsonb->>'source_video_id',''),
	       COALESCE(COALESCE(NULLIF(m.metadata_json,''),'{}')::jsonb->>'summary',''),
	       COALESCE(COALESCE(NULLIF(m.metadata_json,''),'{}')::jsonb->>'topics',''),
	       COALESCE(COALESCE(NULLIF(m.metadata_json,''),'{}')::jsonb->>'tags',''),
	       COALESCE(COALESCE(NULLIF(m.metadata_json,''),'{}')::jsonb->>'description',''),
	       COALESCE(COALESCE(NULLIF(m.metadata_json,''),'{}')::jsonb->>'vector_description',''),
	       COALESCE(COALESCE(NULLIF(m.metadata_json,''),'{}')::jsonb->>'mentioned_people',''),
	       COALESCE(m.search_text,''),
	       COALESCE((SELECT length(t.text_content) FROM asset_text_tracks t
	                 WHERE t.asset_id=m.id AND t.text_kind='transcript' AND t.status='READY'
	                 ORDER BY t.is_original DESC LIMIT 1),0),
	       COALESCE(COALESCE(NULLIF(m.metadata_json,''),'{}')::jsonb->>'embedding_model',''),
	       COALESCE(COALESCE(NULLIF(m.metadata_json,''),'{}')::jsonb->>'indexed_content_hash',''),
	       COALESCE(m.content_sha256,''),
	       COALESCE(m.created_at,''), COALESCE(m.duration_ms,0)
	FROM media_assets m
	WHERE COALESCE(COALESCE(NULLIF(m.metadata_json,''),'{}')::jsonb->>'source_video_id','') IS NOT NULL
	  AND (
	    LOWER(COALESCE(m.folder_path,'')) LIKE '%malanga%'
	    OR LOWER(COALESCE(COALESCE(NULLIF(m.metadata_json,''),'{}')::jsonb->>'source_channel','')) LIKE '%malanga%'
	    OR LOWER(COALESCE(COALESCE(NULLIF(m.metadata_json,''),'{}')::jsonb->>'source_title','')) LIKE '%malanga%'
	    OR LOWER(COALESCE(m.name,'')) LIKE '%malanga%'
	    OR LOWER(COALESCE(m.title,'')) LIKE '%malanga%'
	  )
	ORDER BY m.id
	`
	rows, err := db.QueryContext(ctx, q)
	if err != nil {
		panic(err)
	}
	defer rows.Close()
	var all []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.ID, &r.FolderID, &r.FolderPath, &r.Name, &r.Title, &r.Tags, &r.IndexState,
			&r.Channel, &r.SourceTitle, &r.VideoID, &r.Summary, &r.Topics, &r.TagsMeta, &r.Description,
			&r.VectorDesc, &r.Mentioned, &r.SearchText, &r.TranscriptLen, &r.EmbeddingModel,
			&r.IndexedHash, &r.ContentHash, &r.CreatedAt, &r.DurationMS); err != nil {
			panic(err)
		}
		r.HasTranscript = r.TranscriptLen > 0
		all = append(all, r)
	}
	if err := rows.Err(); err != nil {
		panic(err)
	}
	byFolder := map[string]int{}
	byChannel := map[string]int{}
	byVideo := map[string]int{}
	byDay := map[string]int{}
	var stale, withDesc, withVecDesc, withTranscript, shortSearch, shortTitle, thinTopics, emptySummary int
	modelCount := map[string]int{}
	for _, r := range all {
		byFolder[r.FolderPath]++
		byChannel[r.Channel]++
		byVideo[r.VideoID]++
		day := r.CreatedAt
		if len(day) >= 10 {
			day = day[:10]
		}
		byDay[day]++
		if r.ContentHash != "" && r.ContentHash != r.IndexedHash {
			stale++
		}
		if strings.TrimSpace(r.Description) != "" {
			withDesc++
		}
		if strings.TrimSpace(r.VectorDesc) != "" {
			withVecDesc++
		}
		if r.HasTranscript {
			withTranscript++
		}
		if len(strings.Fields(r.SearchText)) < 30 {
			shortSearch++
		}
		if len(strings.Fields(r.Title)) < 3 {
			shortTitle++
		}
		if len(strings.Fields(r.Topics)) < 5 {
			thinTopics++
		}
		if strings.TrimSpace(r.Summary) == "" {
			emptySummary++
		}
		modelCount[r.EmbeddingModel]++
	}
	keys := func(m map[string]int) []string {
		out := make([]string, 0, len(m))
		for k := range m {
			out = append(out, k)
		}
		sort.Strings(out)
		return out
	}
	fmt.Printf("total_clips: %d\n", len(all))
	fmt.Printf("stale_index: %d\n", stale)
	fmt.Printf("with_transcript: %d\n", withTranscript)
	fmt.Printf("with_metadata_description: %d\n", withDesc)
	fmt.Printf("with_metadata_vector_description: %d\n", withVecDesc)
	fmt.Printf("search_text_under_30_words: %d\n", shortSearch)
	fmt.Printf("title_under_3_words: %d\n", shortTitle)
	fmt.Printf("topics_under_5_words: %d\n", thinTopics)
	fmt.Printf("empty_summary: %d\n", emptySummary)
	fmt.Printf("embedding_models: %v\n", modelCount)
	fmt.Println("-- by_day")
	for _, k := range keys(byDay) {
		fmt.Printf("  %s: %d\n", k, byDay[k])
	}
	fmt.Println("-- by_channel")
	for _, k := range keys(byChannel) {
		fmt.Printf("  %q: %d\n", k, byChannel[k])
	}
	fmt.Println("-- by_video")
	for _, k := range keys(byVideo) {
		fmt.Printf("  %s: %d\n", k, byVideo[k])
	}
	fmt.Println("-- by_folder")
	for _, k := range keys(byFolder) {
		fmt.Printf("  %q: %d\n", k, byFolder[k])
	}
	out, _ := json.MarshalIndent(all, "", " ")
	if len(os.Args) > 1 {
		if err := os.WriteFile(os.Args[1], out, 0o644); err != nil {
			panic(err)
		}
		fmt.Println("snapshot:", os.Args[1])
	}
}
