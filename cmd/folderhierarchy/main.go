// Command folderhierarchy is the repeatable Drive folder-hierarchy backfill
// for recursive catalog folder search (ticket 04, migration 022).
//
// It reads the distinct folder ids from media_assets plus the job payloads
// under --jobs-dir (authorized parent expectation), resolves leaves and all
// ancestors in batches through POST /api/drive/resolve-by-id, prints a preview
// and (with --apply) writes the edges through the canonical writer.
package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/Marcuss-ops/PipelineGen/internal/platform/config"
	pgmedia "github.com/Marcuss-ops/PipelineGen/internal/platform/postgres/media"
)

type resolvedNode struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	MimeType string   `json:"mime_type"`
	Parents  []string `json:"parents"`
	Trashed  bool     `json:"trashed"`
}

type resolveResponse struct {
	OK       bool           `json:"ok"`
	Resolved []resolvedNode `json:"resolved"`
	Errors   []string       `json:"errors"`
}

type report struct {
	CatalogLeaves   int            `json:"catalog_leaves"`
	JobExpectations int            `json:"job_expectations"`
	Edges           []edgePreview  `json:"edges,omitempty"`
	Missing         []string       `json:"missing,omitempty"`
	Forbidden       []string       `json:"forbidden,omitempty"`
	Trashed         []string       `json:"trashed,omitempty"`
	Invalid         []string       `json:"invalid,omitempty"`
	Divergent       []string       `json:"divergent,omitempty"`
	Applied         int            `json:"applied"`
	Subtrees        map[string]int `json:"subtrees,omitempty"`
}

type edgePreview struct {
	FolderID string `json:"folder_id"`
	ParentID string `json:"parent_id"`
	Path     string `json:"path"`
}

type resolver interface {
	Resolve(ctx context.Context, ids []string) (resolveResponse, error)
}

type httpResolver struct {
	base, token string
	client      *http.Client
}

func (r *httpResolver) Resolve(ctx context.Context, ids []string) (resolveResponse, error) {
	body, _ := json.Marshal(map[string]any{"ids": ids})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		strings.TrimRight(r.base, "/")+"/api/drive/resolve-by-id", bytes.NewReader(body))
	if err != nil {
		return resolveResponse{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Velox-Admin-Token", r.token)
	resp, err := r.client.Do(req)
	if err != nil {
		return resolveResponse{}, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return resolveResponse{}, fmt.Errorf("resolve-by-id HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	var out resolveResponse
	if err := json.Unmarshal(raw, &out); err != nil {
		return resolveResponse{}, err
	}
	return out, nil
}

type jobInfo struct {
	Result struct {
		DriveFolderID string `json:"drive_folder_id"`
	} `json:"result"`
}

func loadJobExpectations(ctx context.Context, jobsDir, base, token string, client *http.Client) (map[string]string, error) {
	expect := map[string]string{}
	entries, err := os.ReadDir(jobsDir)
	if err != nil {
		if os.IsNotExist(err) {
			return expect, nil
		}
		return nil, err
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		dir := filepath.Join(jobsDir, e.Name())
		jobsRaw, err := os.ReadFile(filepath.Join(dir, "jobs.json"))
		if err != nil {
			continue
		}
		// jobs.json exists in two shapes: legacy {name: "job_id"} and the
		// current {name: {job_id, idempotency_key, payload_sha256}}. Accept
		// both, otherwise the newest job dirs silently lose expectations.
		var rawJobs map[string]json.RawMessage
		if json.Unmarshal(jobsRaw, &rawJobs) != nil {
			continue
		}
		jobs := map[string]string{}
		for name, raw := range rawJobs {
			var id string
			if json.Unmarshal(raw, &id) == nil {
				jobs[name] = strings.TrimSpace(id)
				continue
			}
			var entry struct {
				JobID string `json:"job_id"`
				ID    string `json:"id"`
			}
			if json.Unmarshal(raw, &entry) == nil {
				id = entry.JobID
				if id == "" {
					id = entry.ID
				}
				jobs[name] = strings.TrimSpace(id)
			}
		}
		for name, jobID := range jobs {
			if jobID == "" {
				continue
			}
			payloadRaw, err := os.ReadFile(filepath.Join(dir, "payloads", name+".json"))
			if err != nil {
				continue
			}
			var payload struct {
				Destination struct {
					FolderID string `json:"folder_id"`
				} `json:"destination"`
			}
			if json.Unmarshal(payloadRaw, &payload) != nil {
				continue
			}
			parent := strings.TrimSpace(payload.Destination.FolderID)
			if parent == "" {
				continue
			}
			req, err := http.NewRequestWithContext(ctx, http.MethodGet,
				strings.TrimRight(base, "/")+"/api/jobs/"+url.PathEscape(jobID)+"/full", nil)
			if err != nil {
				continue
			}
			req.Header.Set("X-Velox-Admin-Token", token)
			resp, err := client.Do(req)
			if err != nil {
				continue
			}
			raw, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				continue
			}
			var ji jobInfo
			if json.Unmarshal(raw, &ji) != nil {
				continue
			}
			leaf := strings.TrimSpace(ji.Result.DriveFolderID)
			if leaf != "" && leaf != parent {
				expect[leaf] = parent
			}
		}
	}
	return expect, nil
}

func resolveClosure(ctx context.Context, res resolver, leaves []string) (map[string]resolvedNode, []string, []string, error) {
	known := map[string]resolvedNode{}
	missingSet := map[string]struct{}{}
	invalidSet := map[string]struct{}{}
	queue := append([]string(nil), leaves...)
	seenReq := map[string]bool{}
	for len(queue) > 0 {
		batch := make([]string, 0, 100)
		for len(queue) > 0 && len(batch) < 100 {
			id := strings.TrimSpace(queue[0])
			queue = queue[1:]
			if id == "" || seenReq[id] {
				continue
			}
			seenReq[id] = true
			batch = append(batch, id)
		}
		if len(batch) == 0 {
			continue
		}
		resp, err := res.Resolve(ctx, batch)
		if err != nil {
			if strings.Contains(strings.ToLower(err.Error()), "403") || strings.Contains(strings.ToLower(err.Error()), "permission") {
				for _, id := range batch {
					missingSet[id] = struct{}{}
				}
				return known, keys(missingSet), keys(invalidSet), nil
			}
			return nil, nil, nil, err
		}
		byID := map[string]resolvedNode{}
		for _, n := range resp.Resolved {
			byID[n.ID] = n
		}
		for _, id := range batch {
			n, ok := byID[id]
			if !ok {
				missingSet[id] = struct{}{}
				continue
			}
			if n.MimeType != "application/vnd.google-apps.folder" {
				invalidSet[id] = struct{}{}
				continue
			}
			known[id] = n
			if n.Trashed {
				continue
			}
			if len(n.Parents) > 1 {
				invalidSet[id] = struct{}{}
				continue
			}
			if len(n.Parents) == 1 {
				p := strings.TrimSpace(n.Parents[0])
				if p != "" && !seenReq[p] {
					queue = append(queue, p)
				}
			}
		}
	}
	return known, keys(missingSet), keys(invalidSet), nil
}

func keys(m map[string]struct{}) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func buildEdges(known map[string]resolvedNode, catalogPaths map[string]string) []edgePreview {
	ids := make([]string, 0, len(known))
	for id := range known {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	var out []edgePreview
	for _, id := range ids {
		n := known[id]
		parent := ""
		if len(n.Parents) == 1 {
			parent = n.Parents[0]
		}
		path := catalogPaths[id]
		if path == "" {
			path = n.Name
		}
		out = append(out, edgePreview{FolderID: id, ParentID: parent, Path: path})
	}
	return out
}

func missingPathForbidden(errs []string) bool {
	return len(errs) > 0
}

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
	rep := report{Subtrees: map[string]int{}}
	catalogPaths := map[string]string{}
	catalogLeaves, err := pgmedia.LoadFolderCatalogLeaves(ctx, db)
	if err != nil {
		fmt.Fprintf(os.Stderr, "folderhierarchy: catalog query: %v\n", err)
		return 1
	}
	var leaves []string
	for _, leaf := range catalogLeaves {
		leaves = append(leaves, leaf.FolderID)
		catalogPaths[leaf.FolderID] = leaf.FolderPath
	}
	rep.CatalogLeaves = len(leaves)
	httpClient := &http.Client{Timeout: 120 * time.Second}
	expect, err := loadJobExpectations(ctx, *jobsDir, *base, *token, httpClient)
	if err != nil {
		fmt.Fprintf(os.Stderr, "folderhierarchy: job expectations: %v\n", err)
		return 1
	}
	rep.JobExpectations = len(expect)
	known, missing, invalid, err := resolveClosure(ctx, &httpResolver{base: *base, token: *token, client: httpClient}, leaves)
	if err != nil {
		fmt.Fprintf(os.Stderr, "folderhierarchy: resolve: %v\n", err)
		return 1
	}
	rep.Missing = append(rep.Missing, missing...)
	rep.Invalid = append(rep.Invalid, invalid...)
	for id, n := range known {
		if n.Trashed {
			rep.Trashed = append(rep.Trashed, id)
		}
	}
	sort.Strings(rep.Trashed)
	for leaf, wantParent := range expect {
		if n, ok := known[leaf]; ok {
			got := ""
			if len(n.Parents) == 1 {
				got = n.Parents[0]
			}
			if got != wantParent {
				rep.Divergent = append(rep.Divergent,
					fmt.Sprintf("%s: resolved_parent=%s expected_parent=%s", leaf, got, wantParent))
			}
		}
	}
	sort.Strings(rep.Divergent)
	rep.Edges = buildEdges(known, catalogPaths)
	if *apply {
		for _, e := range rep.Edges {
			n := known[e.FolderID]
			if err := pgmedia.UpsertFolderEdge(ctx, db, pgmedia.FolderEdge{
				FolderID: e.FolderID, ParentID: e.ParentID, Name: n.Name,
				Path: e.Path, Trashed: n.Trashed,
			}); err != nil {
				fmt.Fprintf(os.Stderr, "folderhierarchy: apply %s: %v\n", e.FolderID, err)
				return 1
			}
			rep.Applied++
		}
	}
	if strings.TrimSpace(*root) != "" {
		for _, r := range strings.Split(*root, ",") {
			r = strings.TrimSpace(r)
			if r == "" {
				continue
			}
			ids, err := pgmedia.FolderSubtreeIDs(ctx, db, r)
			if err != nil {
				fmt.Fprintf(os.Stderr, "folderhierarchy: subtree %s: %v\n", r, err)
				return 1
			}
			rep.Subtrees[r] = len(ids)
		}
	}
	if *jsonOut {
		raw, _ := json.MarshalIndent(rep, "", " ")
		fmt.Println(string(raw))
	} else {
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
		for r, n := range rep.Subtrees {
			fmt.Printf("SUBTREE %s: %d folders\n", r, n)
		}
	}
	return 0
}

func envDefault(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

var _ = errors.New
