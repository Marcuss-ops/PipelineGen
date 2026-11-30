package scriptgeneration

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// These remaining sites are small status/debug/stderr files or the GPU lock;
// none stores a media artifact. Media and render outputs are passed the
// configured persistent root. Pinning both path and line makes any new call
// (including in an allowlisted file) fail.
var approvedRawTempDirSites = map[string]map[int]string{
	"internal/capabilities/translation/argos_server_translator.go": {207: "sidecar stderr diagnostic log"},
	"internal/capabilities/scripts/overlaystatus/status.go":        {127: "legacy status location; migration tracked"},
	"internal/capabilities/scripts/finaljob/overlay_gate_debug.go": {60: "diagnostic JSON dump"},
	"internal/platform/audio/worker_process.go":                    {102: "sidecar stderr diagnostic log"},
	"internal/platform/overlays/gpu_gate.go":                       {79: "small cross-process GPU lock file"},
}

func TestStaticGate_RawOSTempDirSitesStayExplicitAndPinned(t *testing.T) {
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("resolve test source path")
	}
	moduleRoot := filepath.Clean(filepath.Join(filepath.Dir(thisFile), "..", "..", ".."))
	seen := make(map[string]map[int]bool)
	fset := token.NewFileSet()
	err := filepath.WalkDir(filepath.Join(moduleRoot, "internal"), func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() || filepath.Ext(path) != ".go" || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(moduleRoot, path)
		if err != nil {
			return err
		}
		ast.Inspect(file, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok || len(call.Args) != 0 {
				return true
			}
			selector, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || selector.Sel.Name != "TempDir" {
				return true
			}
			pkg, ok := selector.X.(*ast.Ident)
			if !ok || pkg.Name != "os" {
				return true
			}
			line := fset.Position(call.Pos()).Line
			if seen[rel] == nil {
				seen[rel] = make(map[int]bool)
			}
			seen[rel][line] = true
			if _, ok := approvedRawTempDirSites[rel][line]; !ok {
				t.Errorf("unapproved os.TempDir call at %s:%d; inject StorageConfig.TempPath", rel, line)
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for path, sites := range approvedRawTempDirSites {
		for line, reason := range sites {
			if !seen[path][line] {
				t.Errorf("approved os.TempDir site disappeared or moved: %s:%d (%s); update the migration ledger", path, line, reason)
			}
		}
	}
}
