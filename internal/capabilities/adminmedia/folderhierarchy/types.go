// Package folderhierarchy owns the Drive folder-hierarchy backfill logic
// (ticket 04, migration 022). The command in cmd/folderhierarchy is the thin
// entry point: flag parsing, config, compose and exit code live there.
package folderhierarchy

import (
	"context"
	"encoding/json"
)

// ResolvedNode is one Drive folder resolved through /api/drive/resolve-by-id.
type ResolvedNode struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	MimeType string   `json:"mime_type"`
	Parents  []string `json:"parents"`
	Trashed  bool     `json:"trashed"`
}

// ResolveResponse is the HTTP envelope of the resolve endpoint.
type ResolveResponse struct {
	OK       bool           `json:"ok"`
	Resolved []ResolvedNode `json:"resolved"`
	Errors   []string       `json:"errors"`
}

// EdgePreview is one folder->parent edge ready to print or persist.
type EdgePreview struct {
	FolderID string `json:"folder_id"`
	ParentID string `json:"parent_id"`
	Path     string `json:"path"`
}

// Report is the run outcome rendered by the command.
type Report struct {
	CatalogLeaves   int            `json:"catalog_leaves"`
	JobExpectations int            `json:"job_expectations"`
	Edges           []EdgePreview  `json:"edges,omitempty"`
	Missing         []string       `json:"missing,omitempty"`
	Forbidden       []string       `json:"forbidden,omitempty"`
	Trashed         []string       `json:"trashed,omitempty"`
	Invalid         []string       `json:"invalid,omitempty"`
	Divergent       []string       `json:"divergent,omitempty"`
	Applied         int            `json:"applied"`
	Subtrees        map[string]int `json:"subtrees,omitempty"`
}

// JSON renders the report with the historical indentation (one space).
func (r Report) JSON() ([]byte, error) {
	return json.MarshalIndent(r, "", " ")
}

// Resolver is the narrow port for the Drive resolve endpoint.
type Resolver interface {
	Resolve(ctx context.Context, ids []string) (ResolveResponse, error)
}

// Catalog is the read side of the media catalog.
type Catalog interface {
	Leaves(ctx context.Context) ([]CatalogLeaf, error)
	SubtreeIDs(ctx context.Context, root string) ([]string, error)
}

// CatalogLeaf is one catalog leaf with its stored path.
type CatalogLeaf struct {
	FolderID   string
	FolderPath string
}

// Writer persists folder edges.
type Writer interface {
	UpsertEdge(ctx context.Context, edge EdgePreview, node ResolvedNode) error
}

// ExpectationsLoader returns leaf->expected parent from the job folders.
type ExpectationsLoader func(ctx context.Context) (map[string]string, error)

// Options is the parsed command input.
type Options struct {
	Apply bool
	Roots []string
}

// Deps are the injected dependencies of Run.
type Deps struct {
	Catalog      Catalog
	Resolver     Resolver
	Writer       Writer
	Expectations ExpectationsLoader
}
