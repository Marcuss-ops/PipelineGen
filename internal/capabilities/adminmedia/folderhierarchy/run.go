package folderhierarchy

import (
	"context"
	"fmt"
	"sort"
	"strings"
)

// Run executes the folder-hierarchy backfill. It has no flag parsing, no
// os.Exit and no stdout: dependencies arrive as arguments, so the whole flow
// is unit-testable.
func Run(ctx context.Context, opts Options, deps Deps) (Report, error) {
	rep := Report{Subtrees: map[string]int{}}
	if deps.Catalog == nil || deps.Resolver == nil {
		return rep, fmt.Errorf("folderhierarchy: catalog and resolver are required")
	}

	leaves, err := deps.Catalog.Leaves(ctx)
	if err != nil {
		return rep, fmt.Errorf("catalog query: %w", err)
	}
	catalogPaths := map[string]string{}
	ids := make([]string, 0, len(leaves))
	for _, leaf := range leaves {
		ids = append(ids, leaf.FolderID)
		catalogPaths[leaf.FolderID] = leaf.FolderPath
	}
	rep.CatalogLeaves = len(ids)

	var expect map[string]string
	if deps.Expectations != nil {
		expect, err = deps.Expectations(ctx)
		if err != nil {
			return rep, fmt.Errorf("job expectations: %w", err)
		}
	}
	rep.JobExpectations = len(expect)

	known, missing, invalid, err := ResolveClosure(ctx, deps.Resolver, ids)
	if err != nil {
		return rep, fmt.Errorf("resolve: %w", err)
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

	rep.Edges = BuildEdges(known, catalogPaths)
	if opts.Apply {
		if deps.Writer == nil {
			return rep, fmt.Errorf("apply requested but no writer is configured")
		}
		for _, e := range rep.Edges {
			if err := deps.Writer.UpsertEdge(ctx, e, known[e.FolderID]); err != nil {
				return rep, fmt.Errorf("apply %s: %w", e.FolderID, err)
			}
			rep.Applied++
		}
	}
	for _, r := range opts.Roots {
		r = strings.TrimSpace(r)
		if r == "" {
			continue
		}
		sub, err := deps.Catalog.SubtreeIDs(ctx, r)
		if err != nil {
			return rep, fmt.Errorf("subtree %s: %w", r, err)
		}
		rep.Subtrees[r] = len(sub)
	}
	return rep, nil
}
