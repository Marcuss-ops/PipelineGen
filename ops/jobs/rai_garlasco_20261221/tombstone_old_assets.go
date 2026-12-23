//go:build ignore

// One-off operational helper: tombstone superseded v1 assets in the PG media
// SSOT after their Drive files were trashed. Load the service environment
// through scripts/with-velox-auth (never read a credential file directly),
// then: go run ./ops/jobs/rai_garlasco_20261221/tombstone_old_assets.go <asset-id>...
package main

import (
	"database/sql"
	"fmt"
	"os"

	_ "github.com/jackc/pgx/v5/stdlib"
)

func main() {
	dsn := os.Getenv("PIPELINEGEN_MEDIA_POSTGRES_DSN")
	if dsn == "" {
		fmt.Fprintln(os.Stderr, "PIPELINEGEN_MEDIA_POSTGRES_DSN mancante")
		os.Exit(1)
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		fmt.Fprintln(os.Stderr, "open:", err)
		os.Exit(1)
	}
	defer db.Close()
	failed := 0
	for _, id := range os.Args[1:] {
		res, err := db.Exec(`
			UPDATE media_assets
			   SET lifecycle_state = 'DELETED',
			       index_state = 'DELETED',
			       deleted_at = NOW(),
			       updated_at = NOW()
			 WHERE id = $1 AND lifecycle_state <> 'DELETED'`, id)
		if err != nil {
			fmt.Printf("ERR %s %v\n", id, err)
			failed++
			continue
		}
		n, _ := res.RowsAffected()
		fmt.Printf("TOMBSTONE %s rows=%d\n", id, n)
		if n == 0 {
			failed++
		}
	}
	fmt.Printf("tombstoned %d/%d\n", len(os.Args[1:])-failed, len(os.Args[1:]))
	if failed > 0 {
		os.Exit(1)
	}
}
