//go:build ignore

// Post-enrichment verification for the Garlasco clip corpus.
package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"

	_ "github.com/jackc/pgx/v5/stdlib"
)

type videoList struct {
	Videos []struct {
		ID string `json:"id"`
	} `json:"videos"`
}

type outRow struct {
	ID         string `json:"id"`
	IndexState string `json:"index_state"`
	Channel    string `json:"source_channel"`
	DescWords  int    `json:"description_words"`
	SearchText string `json:"-"`
	Desc       string `json:"description"`
	Topics     string `json:"topics"`
	Tags       string `json:"tags"`
	Fresh      bool   `json:"fresh"`
	EmbModel   string `json:"embedding_model"`
}

func words(s string) int {
	return len(regexp.MustCompile(`[\p{L}\p{N}']+`).FindAllString(s, -1))
}

func main() {
	cfgPath := "ops/jobs/garlasco_vector_enrich_20261222/garlasco_videos.json"
	outPath := "ops/jobs/garlasco_vector_enrich_20261222/verify-enrichment.json"
	if len(os.Args) > 1 {
		cfgPath = os.Args[1]
	}
	if len(os.Args) > 2 {
		outPath = os.Args[2]
	}
	raw, _ := os.ReadFile(cfgPath)
	var cfg videoList
	_ = json.Unmarshal(raw, &cfg)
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
	rows, err := db.QueryContext(context.Background(), `
		WITH vids AS (SELECT unnest($1::text[]) AS vid)
		SELECT m.id,
		       COALESCE(m.index_state,''),
		       COALESCE(COALESCE(NULLIF(m.metadata_json,''),'{}')::jsonb->>'source_channel',''),
		       COALESCE(COALESCE(NULLIF(m.metadata_json,''),'{}')::jsonb->>'description',''),
		       COALESCE(m.search_text,''),
		       COALESCE(COALESCE(NULLIF(m.metadata_json,''),'{}')::jsonb->>'topics','[]'),
		       COALESCE(m.tags,'[]'),
		       COALESCE(COALESCE(NULLIF(m.metadata_json,''),'{}')::jsonb->>'embedding_model',''),
		       COALESCE(COALESCE(NULLIF(m.metadata_json,''),'{}')::jsonb->>'indexed_content_hash',''),
		       COALESCE(NULLIF(m.content_sha256,''), NULLIF(m.binary_sha256,''), '')
		FROM media_assets m
		WHERE COALESCE(m.index_state,'') <> 'DELETED' AND EXISTS (SELECT 1 FROM vids WHERE m.id LIKE 'yt_' || vids.vid || '_%')
		ORDER BY m.id
	`, vids)
	if err != nil {
		panic(err)
	}
	defer rows.Close()
	var all []outRow
	for rows.Next() {
		var r outRow
		var indexedHash, contentHash string
		if err := rows.Scan(&r.ID, &r.IndexState, &r.Channel, &r.Desc, &r.SearchText, &r.Topics, &r.Tags, &r.EmbModel, &indexedHash, &contentHash); err != nil {
			panic(err)
		}
		r.DescWords = words(r.Desc)
		r.Fresh = contentHash != "" && indexedHash == contentHash
		all = append(all, r)
	}
	if err := rows.Err(); err != nil {
		panic(err)
	}
	searchWords := map[string]int{}
	for _, r := range all {
		searchWords[r.ID] = words(r.SearchText)
	}

	counts := map[string]int{"total": len(all)}
	minDesc, maxDesc, sumDesc := 0, 0, 0
	minSearch, sumSearch := 0, 0
	channels := map[string]int{}
	embModels := map[string]int{}
	for _, r := range all {
		counts["index_state:"+r.IndexState]++
		if r.Desc != "" {
			counts["has_description"]++
		}
		if strings.Contains(r.Desc, "canale YouTube") {
			counts["has_source_attribution"]++
		}
		if strings.Contains(r.Desc, "Nel segmento si dice") {
			counts["has_in_clip_quote"]++
		}
		if r.Channel != "" {
			counts["has_channel"]++
		}
		if r.Topics != "" && r.Topics != "[]" && r.Topics != "null" {
			counts["has_topics"]++
		}
		if r.Tags != "" && r.Tags != "[]" && r.Tags != "null" {
			counts["has_tags"]++
		}
		if strings.Contains(r.Tags, "?") {
			counts["tags_with_question_mark"]++
		}
		if r.DescWords >= 30 {
			counts["description_min_30_words"]++
		}
		if r.Fresh {
			counts["index_fresh"]++
		} else {
			counts["index_stale"]++
		}
		if r.EmbModel != "" {
			counts["embedding_model_stamped"]++
			embModels[r.EmbModel]++
		}
		if minDesc == 0 || r.DescWords < minDesc {
			minDesc = r.DescWords
		}
		if r.DescWords > maxDesc {
			maxDesc = r.DescWords
		}
		sumDesc += r.DescWords
		sw := searchWords[r.ID]
		if minSearch == 0 || sw < minSearch {
			minSearch = sw
		}
		sumSearch += sw
		channels[r.Channel]++
	}
	report := map[string]any{
		"counts":            counts,
		"description_words": map[string]any{"min": minDesc, "max": maxDesc, "avg": float64(sumDesc) / float64(max(1, len(all)))},
		"search_text_words": map[string]any{"min": minSearch, "avg": float64(sumSearch) / float64(max(1, len(all)))},
		"channels":          channels,
		"embedding_models":  embModels,
		"rows":              all,
	}
	out, _ := json.MarshalIndent(report, "", " ")
	if err := os.WriteFile(outPath, out, 0o644); err != nil {
		panic(err)
	}
	keys := make([]string, 0, len(counts))
	for k := range counts {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Printf("%s: %d\n", k, counts[k])
	}
	fmt.Printf("description_words min=%d max=%d avg=%.1f\n", minDesc, maxDesc, float64(sumDesc)/float64(max(1, len(all))))
	fmt.Printf("search_text_words min=%d avg=%.1f\n", minSearch, float64(sumSearch)/float64(max(1, len(all))))
	fmt.Printf("channels=%d embedding_models=%v\n", len(channels), embModels)
	fmt.Println("report:", outPath)
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
