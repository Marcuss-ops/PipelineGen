package main

// Verifica stato embedding/indicizzazione dei clip del batch Garlasco 20261221
// leggendo Postgres con lo stesso DSN della pipeline.
import (
	"context"
	"fmt"
	"os"
	"strings"

	pgxpool "github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	_ = context.Background()
	dsn := readDSN()
	ctx := context.Background()
	_ = ctx
	db, err := openPG(ctx, dsn)
	if err != nil {
		fmt.Println("OPEN-ERR:", err)
		os.Exit(1)
	}
	defer db.Close()

	ids := []string{
		"yt_X6caFkueZ_o_4948_4961_v1", // batch di oggi
		"yt_9rRgWD04GwY_7_19_v1",      // keefe di ieri (trovabile)
	}
	for _, id := range ids {
		var nEmb, nText int
		_ = db.QueryRow(ctx, "SELECT COUNT(*) FROM media_embeddings WHERE asset_id=$1", id).Scan(&nEmb)
		_ = db.QueryRow(ctx, "SELECT COUNT(*) FROM media_asset_text_segments WHERE asset_id=$1", id).Scan(&nText)
		var created string
		_ = db.QueryRow(ctx, "SELECT COALESCE(to_char(created_at,'MM-DD HH24:MI'),'-') FROM media_assets WHERE id=$1", id).Scan(&created)
		fmt.Printf("%s | media_assets=%s | embeddings=%d | text=%d\n", id, created, nEmb, nText)
	}
	// quanto e' in coda outbox per embedding
	var pend int
	_ = db.QueryRow(ctx, "SELECT COUNT(*) FROM outbox_events WHERE processed_at IS NULL").Scan(&pend)
	fmt.Println("outbox pendenti:", pend)
	var typ string
	_ = db.QueryRow(ctx, "SELECT event_type FROM outbox_events WHERE processed_at IS NULL LIMIT 1").Scan(&typ)
	fmt.Println("tipo evento pendente:", strings.TrimSpace(typ))
}

func openPG(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, err
	}
	return pgxpool.NewWithConfig(ctx, cfg)
}

func readDSN() string {
	b, err := os.ReadFile(".env")
	if err != nil {
		panic(err)
	}
	for _, line := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(line, "PIPELINEGEN_MEDIA_POSTGRES_DSN=") {
			return strings.TrimPrefix(line, "PIPELINEGEN_MEDIA_POSTGRES_DSN=")
		}
	}
	panic("dsn non trovato")
}
