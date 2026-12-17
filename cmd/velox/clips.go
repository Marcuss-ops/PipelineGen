package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/Marcuss-ops/PipelineGen/pkg/veloxclient"
)

// cmdClips is the typed catalog surface: search with the assembly filter and
// fetch one asset without curl/jq. Ticket 10: answering "which clips can I
// copy?" required grepping syslog and running ffprobe by hand.
func cmdClips(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "velox clips: usage: search|get")
		return exitUsage
	}
	switch args[0] {
	case "search":
		return cmdClipsSearch(args[1:])
	case "get":
		return cmdClipsGet(args[1:])
	case "inspect-folder":
		return cmdClipsInspectFolder(args[1:])
	default:
		fmt.Fprintf(os.Stderr, "velox clips: unknown subcommand %q\n", args[0])
		return exitUsage
	}
}

func cmdClipsSearch(args []string) int {
	cfg := loadConfig()
	fs, err := parseFlags(args)
	if err != nil {
		fmt.Fprintf(os.Stderr, "velox clips search: %v\n", err)
		return exitUsage
	}
	cfg.json = fs.has("json")
	query := strings.TrimSpace(fs.get("query", strings.Join(fs.pos, " ")))
	folderID := strings.TrimSpace(fs.get("folder-id", ""))
	if query == "" && folderID == "" && strings.TrimSpace(fs.get("source-id", "")) == "" {
		fmt.Fprintln(os.Stderr, "velox clips search: --query, --folder-id or --source-id is required")
		return exitUsage
	}
	filters := map[string]any{}
	for _, key := range []string{"source", "kind", "semantic_role", "category", "language"} {
		if value := fs.get(key, ""); value != "" {
			filters[key] = value
		}
	}
	if fs.has("assembly-ready") {
		filters["assembly_ready"] = true
	}
	if fs.has("not-assembly-ready") {
		filters["assembly_ready"] = false
	}
	if id := fs.get("source-id", ""); id != "" {
		filters["source_id"] = id
	}
	if folderID != "" {
		filters["folder_id"] = folderID
		filters["recursive"] = fs.has("recursive")
	}
	body := map[string]any{
		"query":   query,
		"limit":   attrInt(fs.get("limit", ""), 20),
		"filters": filters,
	}
	if mode := fs.get("mode", ""); mode != "" {
		body["mode"] = mode
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	raw, err := newClient(cfg).PostJSON(ctx, veloxclient.RouteMediaSearch, body)
	if err != nil {
		fmt.Fprintf(os.Stderr, "velox clips search: %v\n", err)
		return exitFailure
	}
	if cfg.json {
		return writeRawJSON(raw)
	}
	var envelope struct {
		Items []struct {
			AssetID             string  `json:"asset_id"`
			Title               string  `json:"title"`
			Source              string  `json:"source"`
			AssetKind           string  `json:"asset_kind"`
			MediaType           string  `json:"media_type"`
			DurationMs          int64   `json:"duration_ms"`
			Score               float64 `json:"score"`
			AssemblyReady       *bool   `json:"assembly_ready"`
			AssemblyReadyReason string  `json:"assembly_ready_reason"`
		} `json:"items"`
		Total int `json:"total"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		fmt.Fprintf(os.Stderr, "velox clips search: decode response: %v\n", err)
		return exitFailure
	}
	count := envelope.Total
	if count == 0 {
		count = len(envelope.Items)
	}
	fmt.Printf("clips: %d\n", count)
	for _, item := range envelope.Items {
		ready := "UNMEASURED"
		if item.AssemblyReady != nil {
			ready = "NO"
			if *item.AssemblyReady {
				ready = "YES"
			}
		}
		reason := ""
		if strings.TrimSpace(item.AssemblyReadyReason) != "" {
			reason = " reason=" + item.AssemblyReadyReason
		}
		fmt.Printf("%-32s %-10s %-8s ready=%s%s score=%.3f %02d:%02d %s\n",
			item.AssetID, item.AssetKind, item.Source, ready, reason,
			item.Score, item.DurationMs/60000, (item.DurationMs/1000)%60, item.Title)
	}
	return exitOK
}

func cmdClipsGet(args []string) int {
	cfg := loadConfig()
	fs, err := parseFlags(args)
	if err != nil {
		fmt.Fprintf(os.Stderr, "velox clips get: %v\n", err)
		return exitUsage
	}
	cfg.json = fs.has("json")
	if len(fs.pos) != 1 {
		fmt.Fprintln(os.Stderr, "velox clips get: <asset_id> is required")
		return exitUsage
	}
	assetID := strings.TrimSpace(fs.pos[0])
	if assetID == "" {
		fmt.Fprintln(os.Stderr, "velox clips get: <asset_id> is required")
		return exitUsage
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	var buf bytes.Buffer
	headers := map[string]string{}
	if strings.TrimSpace(cfg.token) != "" {
		headers["X-Velox-Admin-Token"] = cfg.token
	}
	_, err = newClient(cfg).GetToWriter(ctx, fmt.Sprintf(veloxclient.RouteOperatorAsset, assetID), headers, &buf)
	if err != nil {
		if cfg.json {
			_ = emitJSON(map[string]any{"ok": false, "asset_id": assetID, "error": err.Error()})
		}
		fmt.Fprintf(os.Stderr, "velox clips get: %v\n", err)
		return exitFailure
	}
	if cfg.json {
		return writeRawJSON(buf.Bytes())
	}
	var asset struct {
		AssetID   string `json:"asset_id"`
		Name      string `json:"name"`
		Title     string `json:"title"`
		Source    string `json:"source"`
		AssetKind string `json:"asset_kind"`
		Duration  int64  `json:"duration_ms"`
		Lifecycle string `json:"lifecycle_state"`
	}
	if err := json.Unmarshal(buf.Bytes(), &asset); err == nil && asset.AssetID != "" {
		fmt.Printf("%s  %s (%s/%s) %02d:%02d lifecycle=%s\n",
			asset.AssetID, asset.Title, asset.AssetKind, asset.Source,
			asset.Duration/60000, (asset.Duration/1000)%60, asset.Lifecycle)
	}
	_, _ = os.Stdout.Write(buf.Bytes())
	if buf.Len() == 0 || buf.Bytes()[buf.Len()-1] != '\n' {
		fmt.Println()
	}
	return exitOK
}

// cmdStock is the stock-catalog surface. It shares the clips implementation:
// a stock folder is a catalog folder, and duplicating the enumeration would
// let the two surfaces disagree about readiness counts.
func cmdStock(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "velox stock: usage: inspect-folder <folder_id> [--recursive] [--json]")
		return exitUsage
	}
	switch args[0] {
	case "inspect-folder":
		return cmdClipsInspectFolder(args[1:])
	default:
		fmt.Fprintf(os.Stderr, "velox stock: unknown subcommand %q\n", args[0])
		return exitUsage
	}
}

// clipSearchItem is the flat catalog contract: the fields an operator needs
// are top-level, so a consumer never reads item.asset.id or item.media.*
// (ticket 10).
type clipSearchItem struct {
	AssetID             string  `json:"asset_id"`
	Title               string  `json:"title"`
	Source              string  `json:"source"`
	AssetKind           string  `json:"asset_kind"`
	MediaType           string  `json:"media_type"`
	DurationMs          int64   `json:"duration_ms"`
	Score               float64 `json:"score"`
	AssemblyReady       *bool   `json:"assembly_ready"`
	AssemblyReadyReason string  `json:"assembly_ready_reason"`
	FolderID            string  `json:"folder_id"`
	FolderPath          string  `json:"folder_path"`
}

type clipSearchEnvelope struct {
	Items      []clipSearchItem `json:"items"`
	Total      int              `json:"total"`
	NextCursor string           `json:"next_cursor"`
}

// fetchClipPages reads one folder enumeration across cursor pages. The
// handler caps a page at 200 rows, so a large subtree needs the loop; the
// page bound keeps a runaway cursor from turning the CLI into an infinite
// download.
func fetchClipPages(ctx context.Context, client *veloxclient.Client, body map[string]any, maxPages int) ([]clipSearchItem, error) {
	if maxPages <= 0 {
		maxPages = 25
	}
	all := make([]clipSearchItem, 0, 200)
	cursor := ""
	for page := 0; page < maxPages; page++ {
		request := make(map[string]any, len(body)+1)
		for key, value := range body {
			request[key] = value
		}
		if cursor != "" {
			request["cursor"] = cursor
		}
		raw, err := client.PostJSON(ctx, veloxclient.RouteMediaSearch, request)
		if err != nil {
			return nil, err
		}
		var envelope clipSearchEnvelope
		if err := json.Unmarshal(raw, &envelope); err != nil {
			return nil, fmt.Errorf("decode response: %w", err)
		}
		all = append(all, envelope.Items...)
		if strings.TrimSpace(envelope.NextCursor) == "" || len(envelope.Items) == 0 {
			break
		}
		cursor = envelope.NextCursor
	}
	return all, nil
}

// folderInspection is the per-folder aggregate the operator reads instead of
// listing the Drive tree by hand.
type folderInspection struct {
	FolderID     string
	Path         string
	Videos       int
	Ready        int
	NotReady     int
	Unmeasured   int
	NonReadyList []clipSearchItem
}

// cmdClipsInspectFolder resolves a folder subtree with per-folder readiness
// counts. It answers "what is inside this folder and what can I copy?" with
// the same catalog rows the render consumes, so the count and the search can
// never disagree.
func cmdClipsInspectFolder(args []string) int {
	cfg := loadConfig()
	fs, err := parseFlags(args)
	if err != nil {
		fmt.Fprintf(os.Stderr, "velox clips inspect-folder: %v\n", err)
		return exitUsage
	}
	cfg.json = fs.has("json")
	folderID := strings.TrimSpace(fs.get("folder-id", ""))
	if folderID == "" && len(fs.pos) == 1 {
		folderID = strings.TrimSpace(fs.pos[0])
	}
	if folderID == "" || len(fs.pos) > 1 {
		fmt.Fprintln(os.Stderr, "velox clips inspect-folder: <folder_id> is required")
		return exitUsage
	}
	filters := map[string]any{"folder_id": folderID, "recursive": fs.has("recursive")}
	if source := fs.get("source", ""); source != "" {
		filters["source"] = source
	}
	body := map[string]any{"query": "", "limit": 200, "filters": filters}

	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	items, err := fetchClipPages(ctx, newClient(cfg), body, 50)
	if err != nil {
		fmt.Fprintf(os.Stderr, "velox clips inspect-folder: %v\n", err)
		return exitFailure
	}

	byPath := make(map[string]*folderInspection)
	root := &folderInspection{Path: folderID}
	var unassigned []clipSearchItem
	for _, item := range items {
		root.Videos++
		switch {
		case item.AssemblyReady == nil:
			root.Unmeasured++
		case *item.AssemblyReady:
			root.Ready++
		default:
			root.NotReady++
			root.NonReadyList = append(root.NonReadyList, item)
		}
		folderID := strings.TrimSpace(item.FolderID)
		path := strings.TrimSpace(item.FolderPath)
		if path == "" {
			path = folderID
		}
		if path == "" {
			unassigned = append(unassigned, item)
			continue
		}
		// Counters belong to the folder ID when the catalog has it; path is a
		// readable label and two folders may share a leaf name.
		groupKey := folderID
		if groupKey == "" {
			groupKey = path
		}
		stats := byPath[groupKey]
		if stats == nil {
			stats = &folderInspection{FolderID: folderID, Path: path}
			byPath[groupKey] = stats
		}
		stats.Videos++
		switch {
		case item.AssemblyReady == nil:
			stats.Unmeasured++
		case *item.AssemblyReady:
			stats.Ready++
		default:
			stats.NotReady++
			stats.NonReadyList = append(stats.NonReadyList, item)
		}
	}

	if cfg.json {
		paths := make([]string, 0, len(byPath))
		for path := range byPath {
			paths = append(paths, path)
		}
		sort.Strings(paths)
		folders := make([]map[string]any, 0, len(paths))
		for _, path := range paths {
			stats := byPath[path]
			if stats.Videos == 0 {
				continue
			}
			folders = append(folders, map[string]any{
				"folder_id": stats.FolderID, "path": stats.Path,
				"videos": stats.Videos, "ready": stats.Ready,
				"not_ready": stats.NotReady, "unmeasured": stats.Unmeasured,
			})
		}
		return emitJSONOrFailure(map[string]any{
			"ok": true, "folder_id": folderID, "recursive": fs.has("recursive"),
			"total": len(items), "ready": root.Ready, "not_ready": root.NotReady,
			"unmeasured": root.Unmeasured, "folders": folders,
		})
	}

	fmt.Printf("folder %s  \"%s\"\n", folderID, folderID)
	fmt.Printf("  video: %d (certificati %d, non certificati %d, non indicizzati %d)\n",
		len(items), root.Ready, root.NotReady, root.Unmeasured)
	paths := make([]string, 0, len(byPath))
	for path := range byPath {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	for _, path := range paths {
		stats := byPath[path]
		if stats.Videos == 0 {
			continue
		}
		depth := strings.Count(strings.Trim(path, "/"), "/")
		fmt.Printf("%s├─ %s  video %d (certificati %d, non certificati %d, non indicizzati %d)\n",
			strings.Repeat("  ", depth+1), stats.Path, stats.Videos, stats.Ready, stats.NotReady, stats.Unmeasured)
	}
	if len(unassigned) > 0 {
		fmt.Printf("  senza folder_path: %d\n", len(unassigned))
	}
	printed := 0
	for _, stats := range append([]*folderInspection{root}, folderStatsInOrder(paths, byPath)...) {
		for _, item := range stats.NonReadyList {
			if printed == 0 {
				fmt.Println("non assembly-ready:")
			}
			reason := strings.TrimSpace(item.AssemblyReadyReason)
			if reason == "" {
				reason = "motivo non registrato"
			}
			fmt.Printf("  - %s  %s\n", item.AssetID, reason)
			printed++
		}
	}
	return exitOK
}

func emitJSONOrFailure(value any) int { return emitJSON(value) }

func folderStatsInOrder(paths []string, byPath map[string]*folderInspection) []*folderInspection {
	out := make([]*folderInspection, 0, len(paths))
	for _, path := range paths {
		if stats := byPath[path]; stats != nil && stats.Videos > 0 {
			out = append(out, stats)
		}
	}
	return out
}

func writeRawJSON(raw []byte) int {
	if _, err := os.Stdout.Write(raw); err != nil {
		fmt.Fprintf(os.Stderr, "velox: write output: %v\n", err)
		return exitFailure
	}
	if len(raw) == 0 || raw[len(raw)-1] != '\n' {
		fmt.Println()
	}
	return exitOK
}
