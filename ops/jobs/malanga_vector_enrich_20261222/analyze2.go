//go:build ignore

// Read-only analysis of the indexed Corrado Malanga clips in the canonical
// PostgreSQL media SSOT. Scope = every clip whose asset ID starts with
// yt_<one of the Malanga source video IDs>_ (robust to IDs containing "_").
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

type videoList struct {
	Videos []struct {
		ID    string `json:"id"`
		Batch string `json:"batch"`
	} `json:"videos"`
}

type row2 struct {
	ID             string `json:"id"`
	FolderID       string `json:"folder_id"`
	FolderPath     string `json:"folder_path"`
	Name           string `json:"name"`
	Title          string `json:"title"`
	Tags           string `json:"tags"`
	IndexState     string `json:"index_state"`
	Channel        string `json:"source_channel"`
	SourceTitle    string `json:"source_title"`
	VideoID        string `json:"source_video_id"`
	Summary        string `json:"summary"`
	Topics         string `json:"topics"`
	TagsMeta       string `json:"tags_meta"`
	Description    string `json:"description"`
	VectorDesc     string `json:"vector_description"`
	Mentioned      string `json:"mentioned_people"`
	Speakers       string `json:"speakers"`
	SearchText     string `json:"search_text"`
	TranscriptLen  int    `json:"transcript_len"`
	EmbeddingModel string `json:"embedding_model"`
	IndexedHash    string `json:"indexed_content_hash"`
	ContentHash    string `json:"content_hash"`
	CreatedAt      string `json:"created_at"`
	DurationMS     int64  `json:"duration_ms"`
	StartSec       string `json:"start_sec"`
	EndSec         string `json:"end_sec"`
}

func main() {
	cfgPath := "ops/jobs/malanga_vector_enrich_20261222/malanga_videos.json"
	outPath := ""
	if len(os.Args) > 1 {
		cfgPath = os.Args[1]
	}
	if len(os.Args) > 2 {
		outPath = os.Args[2]
	}
	raw, err := os.ReadFile(cfgPath)
	if err != nil {
		panic(err)
	}
	var cfg videoList
	if err := json.Unmarshal(raw, &cfg); err != nil {
		panic(err)
	}
	vids := make([]string, 0, len(cfg.Videos))
	for _, v := range cfg.Videos {
		vids = append(vids, v.ID)
	}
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
	WITH vids AS (SELECT unnest($1::text[]) AS vid)
	SELECT m.id,
	       COALESCE(m.folder_id,''), COALESCE(m.folder_path,''), COALESCE(m.name,''),
	       COALESCE(m.title,''), COALESCE(m.tags,'[]'), COALESCE(m.index_state,''),
	       COALESCE(NULLIF(m.metadata_json,''),'{}')::jsonb->>'source_channel',
	       COALESCE(NULLIF(m.metadata_json,''),'{}')::jsonb->>'source_title',
	       COALESCE(NULLIF(m.metadata_json,''),'{}')::jsonb->>'source_video_id',
	       COALESCE(NULLIF(m.metadata_json,''),'{}')::jsonb->>'summary',
	       COALESCE(NULLIF(m.metadata_json,''),'{}')::jsonb->>'topics',
	       COALESCE(NULLIF(m.metadata_json,''),'{}')::jsonb->>'tags',
	       COALESCE(NULLIF(m.metadata_json,''),'{}')::jsonb->>'description',
	       COALESCE(NULLIF(m.metadata_json,''),'{}')::jsonb->>'vector_description',
	       COALESCE(NULLIF(m.metadata_json,''),'{}')::jsonb->>'mentioned_people',
	       COALESCE(NULLIF(m.metadata_json,''),'{}')::jsonb->>'speakers',
	       COALESCE(m.search_text,''),
	       COALESCE((SELECT length(t.text_content) FROM asset_text_tracks t
	                 WHERE t.asset_id=m.id AND t.text_kind='transcript' AND t.status='READY'
	                 ORDER BY t.is_original DESC LIMIT 1),0),
	       COALESCE(NULLIF(m.metadata_json,''),'{}')::jsonb->>'embedding_model',
	       COALESCE(NULLIF(m.metadata_json,''),'{}')::jsonb->>'indexed_content_hash',
	       COALESCE(NULLIF(m.content_sha256,''), NULLIF(m.binary_sha256,''), ''),
	       COALESCE(m.created_at,''), COALESCE(m.duration_ms,0),
	       COALESCE(NULLIF(m.metadata_json,''),'{}')::jsonb->>'start_sec',
	       COALESCE(NULLIF(m.metadata_json,''),'{}')::jsonb->>'end_sec'
	FROM media_assets m
	WHERE EXISTS (SELECT 1 FROM vids WHERE m.id LIKE 'yt_' || vids.vid || '_%')
	ORDER BY m.id
	`
	rows, err := db.QueryContext(ctx, q, vids)
	if err != nil {
		panic(err)
	}
	defer rows.Close()
	var all []row2
	for rows.Next() {
		var r row2
		var ch, st, sv, sum, top, tm, desc, vd, mp, sp, em, ih sql.NullString
		var startS, endS sql.NullString
		if err := rows.Scan(&r.ID, &r.FolderID, &r.FolderPath, &r.Name, &r.Title, &r.Tags, &r.IndexState,
			&ch, &st, &sv, &sum, &top, &tm, &desc, &vd, &mp, &sp, &r.SearchText, &r.TranscriptLen,
			&em, &ih, &r.ContentHash, &r.CreatedAt, &r.DurationMS, &startS, &endS); err != nil {
			panic(err)
		}
		r.Channel, r.SourceTitle, r.VideoID = ch.String, st.String, sv.String
		r.Summary, r.Topics, r.TagsMeta = sum.String, top.String, tm.String
		r.Description, r.VectorDesc, r.Mentioned, r.Speakers = desc.String, vd.String, mp.String, sp.String
		r.EmbeddingModel, r.IndexedHash = em.String, ih.String
		r.StartSec, r.EndSec = startS.String, endS.String
		all = append(all, r)
	}
	if err := rows.Err(); err != nil {
		panic(err)
	}
	byChannel := map[string]int{}
	byVideo := map[string]int{}
	byDay := map[string]int{}
	byBatch := map[string]int{}
	batchOf := map[string]string{}
	for _, v := range cfg.Videos {
		batchOf[v.ID] = v.Batch
	}
	var stale, withDesc, withVecDesc, noTranscript, shortSearch, shortTitle, thinTopics, emptySummary, nonIndexed int
	modelCount := map[string]int{}
	var minW, maxW, sumW, nW int
	for _, r := range all {
		if r.ContentHash != "" && r.ContentHash != r.IndexedHash {
			stale++
		}
		if r.IndexState != "INDEXED" {
			nonIndexed++
		}
		if strings.TrimSpace(r.Description) != "" {
			withDesc++
		}
		if strings.TrimSpace(r.VectorDesc) != "" {
			withVecDesc++
		}
		if r.TranscriptLen == 0 {
			noTranscript++
		}
		w := len(strings.Fields(r.SearchText))
		if minW == 0 || w < minW {
			minW = w
		}
		if w > maxW {
			maxW = w
		}
		sumW += w
		nW++
		if w < 30 {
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
		byChannel[r.Channel]++
		byVideo[r.ID]++
		day := r.CreatedAt
		if len(day) >= 10 {
			day = day[:10]
		}
		byDay[day]++
		batch := "unknown"
		for vid, b := range batchOf {
			if strings.HasPrefix(r.ID, "yt_"+vid+"_") {
				batch = b
				break
			}
		}
		byBatch[batch]++
	}
	keys := func(m map[string]int) []string {
		out := make([]string, 0, len(m))
		for k := range m {
			out = append(out, k)
		}
		sort.Strings(out)
		return out
	}
	// video counts from prefix
	byVid := map[string]int{}
	for _, r := range all {
		for vid := range batchOf {
			if strings.HasPrefix(r.ID, "yt_"+vid+"_") {
				byVid[vid]++
				break
			}
		}
	}
	avgW := 0.0
	if nW > 0 {
		avgW = float64(sumW) / float64(nW)
	}
	fmt.Printf("total_clips: %d (videos with clips: %d of %d)\n", len(all), len(byVid), len(vids))
	fmt.Printf("non_indexed: %d\n", nonIndexed)
	fmt.Printf("stale_index: %d\n", stale)
	fmt.Printf("no_transcript: %d\n", noTranscript)
	fmt.Printf("with_metadata_description: %d\n", withDesc)
	fmt.Printf("with_metadata_vector_description: %d\n", withVecDesc)
	fmt.Printf("search_text_words: min=%d avg=%.1f max=%d under_30=%d\n", minW, avgW, maxW, shortSearch)
	fmt.Printf("title_under_3_words: %d\n", shortTitle)
	fmt.Printf("topics_under_5_words: %d\n", thinTopics)
	fmt.Printf("empty_summary: %d\n", emptySummary)
	fmt.Printf("embedding_models: %v\n", modelCount)
	fmt.Println("-- by_batch")
	for _, k := range keys(byBatch) {
		fmt.Printf("  %s: %d\n", k, byBatch[k])
	}
	fmt.Println("-- by_day")
	for _, k := range keys(byDay) {
		fmt.Printf("  %s: %d\n", k, byDay[k])
	}
	fmt.Println("-- by_channel")
	for _, k := range keys(byChannel) {
		fmt.Printf("  %q: %d\n", k, byChannel[k])
	}
	fmt.Println("-- by_video")
	for _, k := range keys(byVid) {
		ch := ""
		for _, r := range all {
			if strings.HasPrefix(r.ID, "yt_"+k+"_") {
				ch = r.Channel
				break
			}
		}
		fmt.Printf("  %s: %d  (%s)\n", k, byVid[k], ch)
	}
	if outPath != "" {
		out, _ := json.MarshalIndent(all, "", " ")
		if err := os.WriteFile(outPath, out, 0o644); err != nil {
			panic(err)
		}
		fmt.Println("snapshot:", outPath)
	}
}
