package mediareindex

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	pgmedia "github.com/Marcuss-ops/PipelineGen/internal/platform/postgres/media"
)

type stateFile struct {
	Videos map[string]struct {
		Items []struct {
			ID string `json:"id"`
		} `json:"items"`
	} `json:"videos"`
}

// RunEmbeddings is the canonical index-request enqueue command.
func RunEmbeddings(args []string) int {
	fs := flag.NewFlagSet("embeddings", flag.ContinueOnError)
	statePath := fs.String("state", "", "ops job state.json containing videos[].items[].id (required)")
	dsnFlag := fs.String("dsn", "", "media PostgreSQL DSN (default: PIPELINEGEN_MEDIA_POSTGRES_DSN or --env-file)")
	envFile := fs.String("env-file", ".env", "env file to read the DSN from when the environment is unset")
	filter := fs.String("filter", "", "only reindex asset ids containing this substring")
	dryRun := fs.Bool("dry-run", false, "print the selected ids without enqueuing")
	limit := fs.Int("limit", 0, "maximum number of assets to enqueue (0 = all)")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	if strings.TrimSpace(*statePath) == "" {
		Fatal("--state is required")
	}
	raw, err := os.ReadFile(*statePath)
	if err != nil {
		Fatal("read state: %v", err)
	}
	var state stateFile
	if err := json.Unmarshal(raw, &state); err != nil {
		Fatal("decode state: %v", err)
	}
	seen := map[string]struct{}{}
	ids := make([]string, 0, 256)
	for _, video := range state.Videos {
		for _, item := range video.Items {
			id := strings.TrimSpace(item.ID)
			if id == "" {
				continue
			}
			if *filter != "" && !strings.Contains(id, *filter) {
				continue
			}
			if _, ok := seen[id]; ok {
				continue
			}
			seen[id] = struct{}{}
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	if *limit > 0 && len(ids) > *limit {
		ids = ids[:*limit]
	}
	if len(ids) == 0 {
		Fatal("no asset ids selected from %s", *statePath)
	}
	fmt.Printf("selected %d assets\n", len(ids))
	if *dryRun {
		for _, id := range ids {
			fmt.Println(id)
		}
		return 0
	}

	dsn := ResolveDSN(*dsnFlag, *envFile)
	if dsn == "" {
		Fatal("media PostgreSQL DSN not found (use --dsn or PIPELINEGEN_MEDIA_POSTGRES_DSN)")
	}

	ctx, cancel := TimeoutContext(5 * time.Minute)
	defer cancel()
	db, err := OpenDB(ctx, dsn)
	if err != nil {
		Fatal("%v", err)
	}
	defer func() { _ = db.Close() }()

	requester := pgmedia.NewReindexRequester(db)
	if requester == nil {
		Fatal("media reindex requester is not wired")
	}
	queued, failed := 0, 0
	for i, id := range ids {
		if err := requester.RequestIndex(ctx, id); err != nil {
			failed++
			fmt.Fprintf(os.Stderr, "  %s: %v\n", id, err)
		} else {
			queued++
		}
		if (i+1)%20 == 0 {
			fmt.Printf("  enqueued %d/%d\n", i+1, len(ids))
		}
	}
	return 0
}
