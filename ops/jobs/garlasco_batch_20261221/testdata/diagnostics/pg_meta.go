package main

// Confronta metadata_json (embedding_text / transcript) tra asset MISS e OK.
import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	pgxpool "github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	b, _ := os.ReadFile(".env")
	var dsn string
	for _, l := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(l, "PIPELINEGEN_MEDIA_POSTGRES_DSN=") {
			dsn = strings.TrimPrefix(l, "PIPELINEGEN_MEDIA_POSTGRES_DSN=")
		}
	}
	ctx := context.Background()
	cfg, _ := pgxpool.ParseConfig(dsn)
	pool, _ := pgxpool.NewWithConfig(ctx, cfg)
	defer pool.Close()

	for _, v := range os.Args[1:] {
		rows, err := pool.Query(ctx, `SELECT id, COALESCE(metadata_json,'') FROM media_assets WHERE id LIKE 'yt_'||$1||'_%' ORDER BY id LIMIT 2`, v)
		if err != nil {
			fmt.Println(v, "ERR", err)
			continue
		}
		for rows.Next() {
			var id, mj string
			_ = rows.Scan(&id, &mj)
			var m map[string]any
			_ = json.Unmarshal([]byte(mj), &m)
			et, _ := m["embedding_text"].(string)
			tr, _ := m["clean_transcript"].(string)
			if tr == "" {
				tr, _ = m["transcript"].(string)
			}
			fmt.Printf("%s | embedding_text_len=%d transcript_len=%d | et_head=%.70q\n", id, len(et), len(tr), et)
		}
		rows.Close()
		fmt.Println("---")
	}
}
