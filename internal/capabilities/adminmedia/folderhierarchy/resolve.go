package folderhierarchy

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// HTTPResolver talks to POST /api/drive/resolve-by-id.
type HTTPResolver struct {
	Base, Token string
	Client      *http.Client
}

// Resolve implements Resolver.
func (r *HTTPResolver) Resolve(ctx context.Context, ids []string) (ResolveResponse, error) {
	body, _ := json.Marshal(map[string]any{"ids": ids})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		strings.TrimRight(r.Base, "/")+"/api/drive/resolve-by-id", bytes.NewReader(body))
	if err != nil {
		return ResolveResponse{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Velox-Admin-Token", r.Token)
	client := r.Client
	if client == nil {
		client = &http.Client{Timeout: 120 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		return ResolveResponse{}, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return ResolveResponse{}, fmt.Errorf("resolve-by-id HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	var out ResolveResponse
	if err := json.Unmarshal(raw, &out); err != nil {
		return ResolveResponse{}, err
	}
	return out, nil
}

// ResolveClosure walks the parent chain of leaves in batches of 100.
func ResolveClosure(ctx context.Context, res Resolver, leaves []string) (map[string]ResolvedNode, []string, []string, error) {
	known := map[string]ResolvedNode{}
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
			low := strings.ToLower(err.Error())
			if strings.Contains(low, "403") || strings.Contains(low, "permission") {
				for _, id := range batch {
					missingSet[id] = struct{}{}
				}
				return known, Keys(missingSet), Keys(invalidSet), nil
			}
			return nil, nil, nil, err
		}
		byID := map[string]ResolvedNode{}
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
	return known, Keys(missingSet), Keys(invalidSet), nil
}

// Keys returns the sorted keys of a set.
func Keys(m map[string]struct{}) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sortStrings(out)
	return out
}

// BuildEdges renders one edge per known node, using the catalog path when
// present and the node name otherwise.
func BuildEdges(known map[string]ResolvedNode, catalogPaths map[string]string) []EdgePreview {
	ids := make([]string, 0, len(known))
	for id := range known {
		ids = append(ids, id)
	}
	sortStrings(ids)
	var out []EdgePreview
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
		out = append(out, EdgePreview{FolderID: id, ParentID: parent, Path: path})
	}
	return out
}

// MissingPathForbidden reports whether any resolve error was recorded.
func MissingPathForbidden(errs []string) bool { return len(errs) > 0 }

// LoadJobExpectations reads the job folders (jobs.json + payloads/<name>.json)
// and derives leaf -> expected parent pairs from the remote job rows.
func LoadJobExpectations(ctx context.Context, jobsDir, base, token string, client *http.Client) (map[string]string, error) {
	expect := map[string]string{}
	entries, err := os.ReadDir(jobsDir)
	if err != nil {
		if os.IsNotExist(err) {
			return expect, nil
		}
		return nil, err
	}
	if client == nil {
		client = &http.Client{Timeout: 120 * time.Second}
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
				strings.TrimRight(base, "/")+"/api/jobs/"+urlPathEscape(jobID)+"/full", nil)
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
			var ji struct {
				Result struct {
					DriveFolderID string `json:"drive_folder_id"`
				} `json:"result"`
			}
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
