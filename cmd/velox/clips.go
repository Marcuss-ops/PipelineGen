package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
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
	if query == "" {
		fmt.Fprintln(os.Stderr, "velox clips search: --query is required")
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
		Count int `json:"count"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		fmt.Fprintf(os.Stderr, "velox clips search: decode response: %v\n", err)
		return exitFailure
	}
	fmt.Printf("clips: %d\n", envelope.Count)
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
