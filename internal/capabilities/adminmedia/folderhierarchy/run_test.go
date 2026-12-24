package folderhierarchy

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

type fakeResolver struct {
	nodes   map[string]ResolvedNode
	batches int
	err     error
}

func (f *fakeResolver) Resolve(ctx context.Context, ids []string) (ResolveResponse, error) {
	f.batches++
	if f.err != nil {
		return ResolveResponse{}, f.err
	}
	var out ResolveResponse
	out.OK = true
	for _, id := range ids {
		if n, ok := f.nodes[id]; ok {
			out.Resolved = append(out.Resolved, n)
		}
	}
	return out, nil
}

type fakeCatalog struct {
	leaves   []CatalogLeaf
	subtrees map[string][]string
}

func (c fakeCatalog) Leaves(ctx context.Context) ([]CatalogLeaf, error) { return c.leaves, nil }
func (c fakeCatalog) SubtreeIDs(ctx context.Context, root string) ([]string, error) {
	return c.subtrees[root], nil
}

type fakeWriter struct{ edges []EdgePreview }

func (w *fakeWriter) UpsertEdge(ctx context.Context, e EdgePreview, n ResolvedNode) error {
	w.edges = append(w.edges, e)
	return nil
}

func TestResolveClosureAndBuildEdges(t *testing.T) {
	res := &fakeResolver{nodes: map[string]ResolvedNode{
		"leaf": {ID: "leaf", Name: "Leaf", MimeType: "application/vnd.google-apps.folder", Parents: []string{"mid"}},
		"mid":  {ID: "mid", Name: "Mid", MimeType: "application/vnd.google-apps.folder", Parents: []string{"root"}},
		"root": {ID: "root", Name: "Root", MimeType: "application/vnd.google-apps.folder"},
	}}
	known, missing, invalid, err := ResolveClosure(context.Background(), res, []string{"leaf", "absent"})
	if err != nil {
		t.Fatalf("ResolveClosure: %v", err)
	}
	if len(known) != 3 {
		t.Fatalf("known = %d, want 3", len(known))
	}
	if len(missing) != 1 || missing[0] != "absent" {
		t.Fatalf("missing = %v", missing)
	}
	if len(invalid) != 0 {
		t.Fatalf("invalid = %v", invalid)
	}
	edges := BuildEdges(known, map[string]string{"leaf": "/Root/Mid/Leaf"})
	if len(edges) != 3 {
		t.Fatalf("edges = %d, want 3", len(edges))
	}
	var leaf EdgePreview
	for _, e := range edges {
		if e.FolderID == "leaf" {
			leaf = e
		}
	}
	if leaf.ParentID != "mid" || leaf.Path != "/Root/Mid/Leaf" {
		t.Fatalf("leaf edge = %+v", leaf)
	}
}

func TestResolveClosurePermissionErrorMarksMissing(t *testing.T) {
	res := &fakeResolver{err: errors.New("resolve-by-id HTTP 403: permission denied")}
	_, missing, _, err := ResolveClosure(context.Background(), res, []string{"a"})
	if err != nil {
		t.Fatalf("403 must degrade to missing, got err %v", err)
	}
	if len(missing) != 1 || missing[0] != "a" {
		t.Fatalf("missing = %v", missing)
	}
}

func TestRunDryRunDoesNotWrite(t *testing.T) {
	cat := fakeCatalog{
		leaves:   []CatalogLeaf{{FolderID: "leaf", FolderPath: "/Root/Leaf"}},
		subtrees: map[string][]string{"root": {"root", "leaf"}},
	}
	res := &fakeResolver{nodes: map[string]ResolvedNode{
		"leaf": {ID: "leaf", Name: "Leaf", MimeType: "application/vnd.google-apps.folder", Parents: []string{"root"}},
		"root": {ID: "root", Name: "Root", MimeType: "application/vnd.google-apps.folder"},
	}}
	w := &fakeWriter{}
	rep, err := Run(context.Background(), Options{Apply: false, Roots: []string{"root"}}, Deps{
		Catalog: cat, Resolver: res, Writer: w,
		Expectations: func(ctx context.Context) (map[string]string, error) {
			return map[string]string{"leaf": "root"}, nil
		},
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(w.edges) != 0 {
		t.Fatalf("dry-run wrote %d edges", len(w.edges))
	}
	if rep.Applied != 0 || rep.CatalogLeaves != 1 || rep.Subtrees["root"] != 2 {
		t.Fatalf("report = %+v", rep)
	}
	if len(rep.Divergent) != 0 {
		t.Fatalf("divergent = %v", rep.Divergent)
	}
}

func TestRunApplyWritesEdges(t *testing.T) {
	cat := fakeCatalog{leaves: []CatalogLeaf{{FolderID: "leaf"}}}
	res := &fakeResolver{nodes: map[string]ResolvedNode{
		"leaf": {ID: "leaf", Name: "Leaf", MimeType: "application/vnd.google-apps.folder", Parents: []string{"root"}},
		"root": {ID: "root", Name: "Root", MimeType: "application/vnd.google-apps.folder"},
	}}
	w := &fakeWriter{}
	rep, err := Run(context.Background(), Options{Apply: true}, Deps{Catalog: cat, Resolver: res, Writer: w})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if rep.Applied != 2 || len(w.edges) != 2 {
		t.Fatalf("applied=%d edges=%d", rep.Applied, len(w.edges))
	}
}

func TestLoadJobExpectations(t *testing.T) {
	dir := t.TempDir()
	jobDir := filepath.Join(dir, "job1")
	if err := os.MkdirAll(filepath.Join(jobDir, "payloads"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(jobDir, "jobs.json"), []byte(`{"p1":{"job_id":"j1"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(jobDir, "payloads", "p1.json"), []byte(`{"destination":{"folder_id":"parent1"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	// No HTTP server: the expectation loader must tolerate a failed lookup
	// (it skips the entry) instead of erroring the whole run.
	expect, err := LoadJobExpectations(context.Background(), dir, "http://127.0.0.1:1", "tok", nil)
	if err != nil {
		t.Fatalf("LoadJobExpectations: %v", err)
	}
	if len(expect) != 0 {
		t.Fatalf("expect = %v, want empty when the API is unreachable", expect)
	}
}

func TestResolveClosureBatchesAncestorsAndDetectsMissingTrashedInvalid(t *testing.T) {
	nodes := map[string]ResolvedNode{
		"leaf":       {ID: "leaf", Name: "20261217-clips-v", MimeType: "application/vnd.google-apps.folder", Parents: []string{"root"}},
		"root":       {ID: "root", Name: "Garlasco", MimeType: "application/vnd.google-apps.folder", Parents: []string{"drive-root"}},
		"drive-root": {ID: "drive-root", Name: "Drive", MimeType: "application/vnd.google-apps.folder"},
		"trash":      {ID: "trash", Name: "Old", MimeType: "application/vnd.google-apps.folder", Trashed: true},
		"file":       {ID: "file", Name: "x.mp4", MimeType: "video/mp4"},
	}
	res := &fakeResolver{nodes: nodes}
	known, missing, invalid, err := ResolveClosure(context.Background(), res,
		[]string{"leaf", "gone", "trash", "file"})
	if err != nil {
		t.Fatal(err)
	}
	if res.batches == 0 {
		t.Fatalf("expected at least one batch call")
	}
	for _, id := range []string{"leaf", "root", "drive-root", "trash"} {
		if _, ok := known[id]; !ok {
			t.Fatalf("missing %s in closure: %+v", id, known)
		}
	}
	if len(missing) != 1 || missing[0] != "gone" {
		t.Fatalf("missing = %v", missing)
	}
	if len(invalid) != 1 || invalid[0] != "file" {
		t.Fatalf("invalid = %v", invalid)
	}
	edges := BuildEdges(known, map[string]string{"leaf": "20261217-clips-v"})
	found := false
	for _, e := range edges {
		if e.FolderID == "leaf" && e.ParentID == "root" && e.Path == "20261217-clips-v" {
			found = true
		}
	}
	if !found {
		t.Fatalf("edges = %+v", edges)
	}
}
