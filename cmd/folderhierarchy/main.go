// Command folderhierarchy is the repeatable Drive folder-hierarchy backfill
// for recursive catalog folder search (ticket 04, migration 022).
//
// Thin entry point (AC-10): flag parsing, dependency compose and exit code
// only. All logic lives in internal/capabilities/adminmedia/folderhierarchy.
package main

import (
	"context"
	"database/sql"
	"flag"
	"fmt"
	"net/http"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/adminmedia/folderhierarchy"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/config"
)

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	fs := flag.NewFlagSet("folderhierarchy", flag.ContinueOnError)
	dsn := fs.String("media-dsn", strings.TrimSpace(os.Getenv("PIPELINEGEN_MEDIA_POSTGRES_DSN")), "PostgreSQL media DSN")
	base := fs.String("base-url", envDefault("VELOX_BASE_URL", config.LoopbackBaseURL(8000)), "Velox API base URL")
	token := fs.String("token", strings.TrimSpace(os.Getenv("VELOX_ADMIN_TOKEN")), "admin token")
	jobsDir := fs.String("jobs-dir", "ops/jobs", "job directory with jobs.json+payloads")
	apply := fs.Bool("apply", false, "write the previewed edges")
	jsonOut := fs.Bool("json", false, "emit JSON report")
	root := fs.String("root", "", "root folder id to verify after apply (repeatable via comma)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *dsn == "" || *token == "" {
		fmt.Fprintln(os.Stderr, "folderhierarchy: media-dsn and token are required")
		return 2
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()

	db, err := sql.Open("pgx", *dsn)
	if err != nil {
		fmt.Fprintf(os.Stderr, "folderhierarchy: open db: %v\n", err)
		return 1
	}
	defer db.Close()
	if err := db.PingContext(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "folderhierarchy: ping db: %v\n", err)
		return 1
	}

	client := &http.Client{Timeout: 120 * time.Second}
	deps := folderhierarchy.Deps{
		Catalog:  folderhierarchy.PGCatalog{DB: db},
		Resolver: &folderhierarchy.HTTPResolver{Base: *base, Token: *token, Client: client},
		Writer:   folderhierarchy.PGWriter{DB: db},
		Expectations: func(ctx context.Context) (map[string]string, error) {
			return folderhierarchy.LoadJobExpectations(ctx, *jobsDir, *base, *token, client)
		},
	}
	opts := folderhierarchy.Options{Apply: *apply, Roots: strings.Split(*root, ",")}
	rep, err := folderhierarchy.Run(ctx, opts, deps)
	if err != nil {
		fmt.Fprintf(os.Stderr, "folderhierarchy: %v\n", err)
		return 1
	}

	if *jsonOut {
		raw, _ := rep.JSON()
		fmt.Println(string(raw))
		return 0
	}
	printTextReport(rep)
	return 0
}

func printTextReport(rep folderhierarchy.Report) {
	fmt.Printf("catalog_leaves=%d job_expectations=%d edges=%d applied=%d missing=%d invalid=%d trashed=%d divergent=%d\n",
		rep.CatalogLeaves, rep.JobExpectations, len(rep.Edges), rep.Applied,
		len(rep.Missing), len(rep.Invalid), len(rep.Trashed), len(rep.Divergent))
	for _, id := range rep.Missing {
		fmt.Printf("MISSING %s\n", id)
	}
	for _, id := range rep.Invalid {
		fmt.Printf("INVALID %s\n", id)
	}
	for _, id := range rep.Trashed {
		fmt.Printf("TRASHED %s\n", id)
	}
	for _, d := range rep.Divergent {
		fmt.Printf("DIVERGENT %s\n", d)
	}
	roots := make([]string, 0, len(rep.Subtrees))
	for r := range rep.Subtrees {
		roots = append(roots, r)
	}
	sort.Strings(roots)
	for _, r := range roots {
		fmt.Printf("SUBTREE %s: %d folders\n", r, rep.Subtrees[r])
	}
}

func envDefault(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}
