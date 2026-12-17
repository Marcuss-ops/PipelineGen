package media

import (
	"strings"
	"testing"
)

func TestAppendMediaFolderScope_UsesFolderEdgesRecursiveClosure(t *testing.T) {
	where, args := appendMediaFolderScope("WHERE 1=1", nil, "root-folder", true, "")
	for _, want := range []string{
		"WITH RECURSIVE folder_tree(folder_id)",
		"FROM media_folder_edges",
		"JOIN folder_tree t ON e.parent_id = t.folder_id",
		"e.trashed = FALSE",
	} {
		if !strings.Contains(where, want) {
			t.Fatalf("recursive folder predicate missing %q:\n%s", want, where)
		}
	}
	if len(args) != 1 || args[0] != "root-folder" {
		t.Fatalf("args = %#v", args)
	}
}

func TestAppendMediaFolderScope_NonRecursiveExactOnly(t *testing.T) {
	where, _ := appendMediaFolderScope("WHERE 1=1", nil, "folder-1", false, "")
	if strings.Contains(where, "media_folder_edges") || strings.Contains(where, "clip_folders") {
		t.Fatalf("non-recursive filter must be exact only:\n%s", where)
	}
	if !strings.Contains(where, "folder_id = $1") {
		t.Fatalf("missing exact folder predicate:\n%s", where)
	}
}

func TestAppendMediaFolderScope_PathFallbackPreserved(t *testing.T) {
	where, _ := appendMediaFolderScope("WHERE 1=1", nil, "root", true, "a.")
	if !strings.Contains(where, "a.folder_path IN") || !strings.Contains(where, "FROM clip_folders") {
		t.Fatalf("legacy path contract dropped:\n%s", where)
	}
}
