// repairspeakers applies the reviewed speakers correction to delivered clips
// through the canonical PostgresMediaCommitter repair path.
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
)

type mapRow struct {
	AssetID        string   `json:"asset_id"`
	VideoID        string   `json:"video_id"`
	Start          string   `json:"start"`
	End            string   `json:"end"`
	ContentHash    string   `json:"content_hash"`
	DriveFileID    string   `json:"drive_file_id"`
	FolderID       string   `json:"folder_id"`
	OldSpeakers    []string `json:"old_speakers"`
	NewSpeakers    []string `json:"new_speakers"`
	Reason         string   `json:"reason"`
	ReviewRequired bool     `json:"review_required"`
}

type repairMap struct {
	SchemaVersion int      `json:"schema_version"`
	Rows          []mapRow `json:"rows"`
}

type report struct {
	SchemaVersion int                            `json:"schema_version"`
	Applied       bool                           `json:"applied"`
	Rows          []pgmedia.RepairSpeakersResult `json:"rows"`
	Errors        map[string]string              `json:"errors,omitempty"`
	Counts        map[string]int                 `json:"counts"`
}

func main() {
	mapPath := flag.String("map", "", "reviewed speaker-repair-map.json")
	outPath := flag.String("out", "", "resumable report path")
	dsn := flag.String("postgres-dsn", os.Getenv("POSTGRES_DSN"), "PostgreSQL media DSN")
	apply := flag.Bool("apply", false, "apply changes (default dry-run)")
	only := flag.String("only", "", "comma-separated asset IDs or video IDs to process")
	flag.Parse()
	if *mapPath == "" || *outPath == "" || *dsn == "" {
		fmt.Fprintln(os.Stderr, "usage: repairspeakers --map MAP --out REPORT --postgres-dsn DSN [--apply] [--only id]")
		os.Exit(2)
	}
	raw, err := os.ReadFile(*mapPath)
	if err != nil {
		fatal(err)
	}
	var m repairMap
	if err := json.Unmarshal(raw, &m); err != nil {
		fatal(err)
	}
	if len(m.Rows) == 0 {
		fatal(fmt.Errorf("empty repair map"))
	}
	seen := map[string]bool{}
	var rows []mapRow
	onlySet := map[string]bool{}
	if strings.TrimSpace(*only) != "" {
		for _, s := range strings.Split(*only, ",") {
			onlySet[strings.TrimSpace(s)] = true
		}
	}
	for _, r := range m.Rows {
		if r.AssetID == "" || strings.TrimSpace(r.VideoID) == "" || r.Start == "" || r.End == "" {
			fatal(fmt.Errorf("invalid map row: %+v", r))
		}
		if seen[r.AssetID] {
			fatal(fmt.Errorf("duplicate asset_id %s", r.AssetID))
		}
		seen[r.AssetID] = true
		if len(onlySet) > 0 && !onlySet[r.AssetID] && !onlySet[r.VideoID] {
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

	rep := report{SchemaVersion: 1, Applied: *apply, Errors: map[string]string{}, Counts: map[string]int{}}
	if existing, err := os.ReadFile(*outPath); err == nil {
		var prev report
		if json.Unmarshal(existing, &prev) == nil {
			// preserve prior results and skip idempotent rows already applied
			prevByID := map[string]pgmedia.RepairSpeakersResult{}
			for _, rr := range prev.Rows {
				prevByID[rr.ClipID] = rr
			}
			for _, r := range rows {
				if pr, ok := prevByID[r.AssetID]; ok && pr.Status == "applied" && equal(pr.NewSpeakers, r.NewSpeakers) {
					rep.Rows = append(rep.Rows, pr)
					rep.Counts["already_applied"]++
					seen[r.AssetID] = false // mark handled
				}
			}
		}
	}
	ctx := context.Background()
	for _, r := range rows {
		if !seen[r.AssetID] {
			continue
		}
		res, err := committer.RepairClipSpeakers(ctx, pgmedia.RepairSpeakersRequest{
			ClipID: r.AssetID, ExpectedSpeakers: r.OldSpeakers,
			NewSpeakers: r.NewSpeakers, DryRun: !*apply,
		})
		if err != nil {
			rep.Errors[r.AssetID] = err.Error()
			rep.Counts["errors"]++
		} else {
			rep.Rows = append(rep.Rows, res)
			rep.Counts[res.Status]++
		}
	}
	if err := writeAtomic(*outPath, rep); err != nil {
		fatal(err)
	}
	fmt.Printf("repair speakers: rows=%d applied=%v counts=%v errors=%d\n", len(rows), *apply, rep.Counts, len(rep.Errors))
	if len(rep.Errors) > 0 {
		os.Exit(1)
	}
}

func equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func writeAtomic(path string, v any) error {
	data, err := json.MarshalIndent(v, "", " ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func fatal(err error) { fmt.Fprintln(os.Stderr, "repairspeakers:", err); os.Exit(1) }
