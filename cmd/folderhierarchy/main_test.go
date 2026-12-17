package main

import (
	"context"
	"testing"
)

type fakeResolver struct {
	nodes map[string]resolvedNode
	calls [][]string
}

func (f *fakeResolver) Resolve(_ context.Context, ids []string) (resolveResponse, error) {
	f.calls = append(f.calls, append([]string(nil), ids...))
	var out resolveResponse
	for _, id := range ids {
		if n, ok := f.nodes[id]; ok {
			out.Resolved = append(out.Resolved, n)
		}
	}
	return out, nil
}

func TestResolveClosureBatchesAncestorsAndDetectsMissingTrashedInvalid(t *testing.T) {
	r := &fakeResolver{nodes: map[string]resolvedNode{
		"leaf":       {ID: "leaf", Name: "20261217-clips-v", MimeType: "application/vnd.google-apps.folder", Parents: []string{"root"}},
		"root":       {ID: "root", Name: "Garlasco", MimeType: "application/vnd.google-apps.folder", Parents: []string{"drive-root"}},
		"drive-root": {ID: "drive-root", Name: "Drive", MimeType: "application/vnd.google-apps.folder"},
		"trash":      {ID: "trash", Name: "Old", MimeType: "application/vnd.google-apps.folder", Trashed: true},
		"file":       {ID: "file", Name: "x.mp4", MimeType: "video/mp4"},
	}}
	known, missing, invalid, err := resolveClosure(context.Background(), r,
		[]string{"leaf", "gone", "trash", "file"})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.calls) == 0 || len(r.calls[0]) != 4 {
		t.Fatalf("expected a batched first call with 4 ids, got %#v", r.calls)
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
	edges := buildEdges(known, map[string]string{"leaf": "20261217-clips-v"})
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
