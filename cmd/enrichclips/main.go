// enrichclips applies reviewed clip metadata enrichments (description,
// vector_description, topics, tags, source attribution) through the canonical
// PostgresMediaCommitter path: metadata patch + recomposed search_text +
// new semantic identity/revision + canonical asset.index.requested outbox
// event in one transaction.
package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"sort"
	"strings"

	_ "github.com/jackc/pgx/v5/stdlib"

	pgmedia "github.com/Marcuss-ops/PipelineGen/internal/platform/postgres/media"
	"github.com/Marcuss-ops/PipelineGen/pkg/atomicwrite"
)

type manifestRow struct {
	AssetID  string         `json:"asset_id"`
	Metadata map[string]any `json:"metadata"`
	Tags     []string       `json:"tags,omitempty"`
}

type manifest struct {
	SchemaVersion int           `json:"schema_version"`
	Rows          []manifestRow `json:"rows"`
}

type report struct {
	SchemaVersion int                                `json:"schema_version"`
	Applied       bool                               `json:"applied"`
	Only          string                             `json:"only,omitempty"`
	Rows          []pgmedia.EnrichClipMetadataResult `json:"rows"`
	Errors        map[string]string                  `json:"errors,omitempty"`
	Counts        map[string]int                     `json:"counts"`
}

func main() {
	manifestPath := flag.String("manifest", "", "enrichment manifest JSON")
	outPath := flag.String("out", "", "resumable report path")
	dsn := flag.String("postgres-dsn", os.Getenv("PIPELINEGEN_MEDIA_POSTGRES_DSN"), "PostgreSQL media DSN")
	apply := flag.Bool("apply", false, "apply changes (default dry-run)")
	only := flag.String("only", "", "comma-separated asset IDs to process")
	flag.Parse()
	if *manifestPath == "" || *outPath == "" || *dsn == "" {
		fmt.Fprintln(os.Stderr, "usage: enrichclips --manifest MANIFEST --out REPORT [--postgres-dsn DSN] [--apply] [--only id,id]")
		os.Exit(2)
	}
	raw, err := os.ReadFile(*manifestPath)
	if err != nil {
		fatal(err)
	}
	var m manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		fatal(err)
	}
	if len(m.Rows) == 0 {
		fatal(fmt.Errorf("empty enrichment manifest"))
	}
	onlySet := map[string]bool{}
	if strings.TrimSpace(*only) != "" {
		for _, s := range strings.Split(*only, ",") {
			onlySet[strings.TrimSpace(s)] = true
		}
	}
	seen := map[string]bool{}
	var rows []manifestRow
	for _, r := range m.Rows {
		if strings.TrimSpace(r.AssetID) == "" {
			fatal(fmt.Errorf("invalid manifest row: empty asset_id"))
		}
		if seen[r.AssetID] {
			fatal(fmt.Errorf("duplicate asset_id %s", r.AssetID))
		}
		seen[r.AssetID] = true
		if err := pgmedia.ValidateEnrichClipMetadataRequest(pgmedia.EnrichClipMetadataRequest{
			ClipID: r.AssetID, Metadata: r.Metadata, Tags: r.Tags,
		}); err != nil {
			fatal(fmt.Errorf("%s: %w", r.AssetID, err))
		}
		if len(onlySet) > 0 && !onlySet[r.AssetID] {
			continue
		}
		rows = append(rows, r)
	}
	if len(rows) == 0 {
		fatal(fmt.Errorf("no rows selected"))
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].AssetID < rows[j].AssetID })

	db, err := sql.Open("pgx", *dsn)
	if err != nil {
		fatal(err)
	}
	defer db.Close()
	if err := db.Ping(); err != nil {
		fatal(err)
	}
	box := pgmedia.NewOutboxRepository(db)
	ledger, err := pgmedia.NewRegistry(db)
	if err != nil {
		fatal(err)
	}
	committer := pgmedia.NewPostgresMediaCommitter(db, box, ledger, nil)

	rep := report{SchemaVersion: 1, Applied: *apply, Only: *only, Errors: map[string]string{}, Counts: map[string]int{}}
	prevByID := map[string]pgmedia.EnrichClipMetadataResult{}
	if existing, err := os.ReadFile(*outPath); err == nil {
		var prev report
		if json.Unmarshal(existing, &prev) == nil {
			for _, rr := range prev.Rows {
				prevByID[rr.ClipID] = rr
			}
		}
	}
	ctx := context.Background()
	for _, r := range rows {
		req := pgmedia.EnrichClipMetadataRequest{
			ClipID:   r.AssetID,
			Metadata: r.Metadata,
			Tags:     r.Tags,
			DryRun:   !*apply,
		}
		res, err := committer.EnrichClipMetadata(ctx, req)
		if err != nil {
			rep.Errors[r.AssetID] = err.Error()
			rep.Counts["error"]++
			if pr, ok := prevByID[r.AssetID]; ok {
				rep.Rows = append(rep.Rows, pr)
			}
			fmt.Fprintf(os.Stderr, "ERROR %s: %v\n", r.AssetID, err)
			continue
		}
		if res.Status == "dry_run" && !*apply {
			rep.Counts["would_apply"]++
		} else {
			rep.Counts[res.Status]++
		}
		rep.Rows = append(rep.Rows, res)
		if (len(rep.Rows))%50 == 0 {
			fmt.Printf("processed %d/%d\n", len(rep.Rows), len(rows))
		}
	}
	out, _ := json.MarshalIndent(rep, "", " ")
	if err := atomicwrite.WriteFile(*outPath, append(out, '\n'), 0o644); err != nil {
		fatal(err)
	}
	fmt.Printf("applied=%v rows=%d counts=%v errors=%d report=%s\n", *apply, len(rep.Rows), rep.Counts, len(rep.Errors), *outPath)
	if len(rep.Errors) > 0 {
		os.Exit(1)
	}
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "enrichclips:", err)
	os.Exit(1)
}
