package main

// Confronta index_state / lifecycle / search_terms tra asset MISS e OK.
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
		rows, err := pool.Query(ctx, `SELECT id, index_state, lifecycle_state, COALESCE(left(search_terms,60),'-'), COALESCE(language,'-'), COALESCE(original_language,'-') FROM media_assets WHERE id LIKE 'yt_'||$1||'_%' ORDER BY id LIMIT 3`, v)
		if err != nil {
			fmt.Println(v, "ERR", err)
			continue
		}
		for rows.Next() {
			var id, ist, lc, st, lg, olg string
			_ = rows.Scan(&id, &ist, &lc, &st, &lg, &olg)
			fmt.Printf("%s | index_state=%s lifecycle=%s lang=%s/%s | search_terms=%s\n", id, ist, lc, lg, olg, st)
		}
		rows.Close()
		fmt.Println("---")
	}
}
