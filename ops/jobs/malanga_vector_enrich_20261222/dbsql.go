//go:build ignore

// Read-only SQL helper for the Malanga enrichment job.
// Usage: dbsql "SELECT ..."  (prints JSON rows)
package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"

	_ "github.com/jackc/pgx/v5/stdlib"
)

func main() {
	dsn := os.Getenv("PIPELINEGEN_MEDIA_POSTGRES_DSN")
	if dsn == "" {
		fmt.Fprintln(os.Stderr, "missing PIPELINEGEN_MEDIA_POSTGRES_DSN")
		os.Exit(2)
	}
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: dbsql SQL")
		os.Exit(2)
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		panic(err)
	}
	defer db.Close()
	rows, err := db.QueryContext(context.Background(), os.Args[1])
	if err != nil {
		panic(err)
	}
	defer rows.Close()
	cols, _ := rows.Columns()
	var out []map[string]any
	for rows.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			panic(err)
		}
		m := map[string]any{}
		for i, c := range cols {
			if b, ok := vals[i].([]byte); ok {
				m[c] = string(b)
			} else {
				m[c] = vals[i]
			}
		}
		out = append(out, m)
	}
	b, _ := json.MarshalIndent(out, "", " ")
	fmt.Println(string(b))
}
