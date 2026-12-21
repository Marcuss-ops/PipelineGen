package main

// Conta embedding text e fa una similarity check per i clip MISS del batch Garlasco.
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

	var vids []string
	_ = json.Unmarshal([]byte(os.Args[1]), &vids)
	for _, v := range vids {
		var nEmb int
		if err := pool.QueryRow(ctx, "SELECT COUNT(*) FROM media_embeddings e JOIN media_assets a ON a.id=e.asset_id WHERE a.id LIKE 'yt_'||$1||'_%' AND e.embedding_type='text'", v).Scan(&nEmb); err != nil {
			fmt.Println(v, "ERR", err)
			continue
		}
		var nAssets int
		_ = pool.QueryRow(ctx, "SELECT COUNT(*) FROM media_assets WHERE id LIKE 'yt_'||$1||'_%'", v).Scan(&nAssets)
		fmt.Printf("%s assets=%d embeddings=%d\n", v, nAssets, nEmb)
	}
}
