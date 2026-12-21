package main

// Confronto righe media_embeddings per un clip di oggi vs uno di ieri.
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
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		fmt.Println("ERR", err)
		os.Exit(1)
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		fmt.Println("ERR", err)
		os.Exit(1)
	}
	defer pool.Close()

	var cols []string
	r1, err := pool.Query(ctx, "SELECT column_name FROM information_schema.columns WHERE table_name='media_embeddings' ORDER BY ordinal_position")
	if err != nil {
		fmt.Println("ERR cols", err)
		os.Exit(1)
	}
	for r1.Next() {
		var c string
		_ = r1.Scan(&c)
		cols = append(cols, c)
	}
	r1.Close()
	fmt.Println("colonne:", strings.Join(cols, ","))

	for _, id := range []string{"yt_X6caFkueZ_o_4948_4961_v1", "yt_9rRgWD04GwY_7_19_v1"} {
		vals := []map[string]any{}
		r2, err := pool.Query(ctx, "SELECT "+strings.Join(cols, ",")+" FROM media_embeddings WHERE asset_id=$1", id)
		if err != nil {
			fmt.Println("ERR row", id, err)
			continue
		}
		for r2.Next() {
			rv, _ := r2.Values()
			out := map[string]string{}
			for i, c := range cols {
				v := fmt.Sprintf("%v", rv[i])
				if len(v) > 40 {
					v = v[:40] + "..."
				}
				out[c] = v
			}
			vals = append(vals, nil)
			fmt.Println(id, "->", out)
		}
		r2.Close()
		if len(vals) == 0 {
			fmt.Println(id, "-> NESSUNA RIGA")
		}
	}
}

func mustcfg(d string) (*pgxpool.Config, error) { return pgxpool.ParseConfig(d) }
