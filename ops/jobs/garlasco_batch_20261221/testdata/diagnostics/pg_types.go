package main

// Per ogni video del batch: conta righe media_embeddings per embedding_type.
import (
	"context"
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
		rows, err := pool.Query(ctx, `SELECT e.embedding_type, COUNT(*) FROM media_embeddings e WHERE e.asset_id LIKE 'yt_'||$1||'_%' GROUP BY e.embedding_type ORDER BY 1`, v)
		if err != nil {
			fmt.Println(v, "ERR", err)
			continue
		}
		types := []string{}
		for rows.Next() {
			var t string
			var n int
			_ = rows.Scan(&t, &n)
			types = append(types, fmt.Sprintf("%s=%d", t, n))
		}
		rows.Close()
		fmt.Printf("%s -> %s\n", v, strings.Join(types, " "))
	}
}
