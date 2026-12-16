package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"

	_ "github.com/mattn/go-sqlite3"

	sqlitescripts "github.com/Marcuss-ops/PipelineGen/internal/platform/sqlite/scripts"
)

// cmdEpisodes exposes the auditable episode_id operations on the script
// ledger:
//
//	velox episodes reconcile --db PATH [--apply] [--json]
//	velox episodes assign --db PATH --script ID --episode ID --job ID --operator NAME [--proof TEXT]
//
// Reconcile only fills legacy rows whose metadata proves project and
// generation_item_id; ambiguous rows are listed and left untouched. Assign
// records the operator's proof in metadata_json.
func cmdEpisodes(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "velox episodes: expected reconcile or assign")
		return exitUsage
	}
	sub, rest := args[0], args[1:]
	fs, err := parseFlags(rest)
	if err != nil {
		fmt.Fprintf(os.Stderr, "velox episodes %s: %v\n", sub, err)
		return exitUsage
	}
	dbPath := strings.TrimSpace(fs.get("db", ""))
	if dbPath == "" {
		fmt.Fprintf(os.Stderr, "velox episodes %s: --db PATH is required\n", sub)
		return exitUsage
	}
	db, err := sql.Open("sqlite3", dbPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "velox episodes: open db: %v\n", err)
		return exitFailure
	}
	defer func() { _ = db.Close() }()
	if err := db.Ping(); err != nil {
		fmt.Fprintf(os.Stderr, "velox episodes: ping db: %v\n", err)
		return exitFailure
	}
	switch sub {
	case "reconcile":
		apply := fs.has("apply")
		report, err := sqlitescripts.ReconcileScriptEpisodeIDs(context.Background(), db, apply)
		if err != nil {
			fmt.Fprintf(os.Stderr, "velox episodes reconcile: %v\n", err)
			return exitFailure
		}
		encoded, _ := json.MarshalIndent(report, "", "  ")
		_, _ = fmt.Fprintln(os.Stdout, string(encoded))
		return exitOK
	case "assign":
		scriptID, err := strconv.ParseInt(strings.TrimSpace(fs.get("script", "")), 10, 64)
		if err != nil || scriptID <= 0 {
			fmt.Fprintln(os.Stderr, "velox episodes assign: --script ID must be a positive integer")
			return exitUsage
		}
		episodeID := strings.TrimSpace(fs.get("episode", ""))
		jobID := strings.TrimSpace(fs.get("job", ""))
		operator := strings.TrimSpace(fs.get("operator", ""))
		proof := strings.TrimSpace(fs.get("proof", ""))
		if episodeID == "" || jobID == "" || operator == "" {
			fmt.Fprintln(os.Stderr, "velox episodes assign: --episode, --job and --operator are required")
			return exitUsage
		}
		if err := sqlitescripts.AssignScriptEpisodeID(context.Background(), db, scriptID, episodeID, jobID, operator, proof); err != nil {
			fmt.Fprintf(os.Stderr, "velox episodes assign: %v\n", err)
			return exitFailure
		}
		payload, _ := json.MarshalIndent(map[string]any{
			"script_id": scriptID, "episode_id": episodeID, "job_id": jobID, "operator": operator, "proof": proof,
		}, "", "  ")
		_, _ = fmt.Fprintln(os.Stdout, string(payload))
		return exitOK
	default:
		fmt.Fprintf(os.Stderr, "velox episodes: unknown subcommand %q\n", sub)
		return exitUsage
	}
}
