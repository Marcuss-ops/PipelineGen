package governance

import (
	"bufio"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/cmd/archcheck/policy"
	"github.com/Marcuss-ops/PipelineGen/cmd/archcheck/report"
)

const contextBackgroundRule = "no_context_background_in_request_paths"
const contextBackgroundStaleRule = "context_background_allowlist_stale"

const contextBackgroundAllowlistPath = "architecture/context-background-allowlist.txt"

// contextBackgroundTargets are the request-path roots where a detached
// context.Background() erases the caller's cancellation and deadline.
var contextBackgroundTargets = []string{
	"internal/capabilities",
	"internal/app/modules",
}

// ScanContextBackgroundInRequestPaths forbids context.Background() in the
// request-path packages. Legitimate sites (background workers, startup probes,
// bounded compensations) are recorded in architecture/context-background-allowlist.txt.
func ScanContextBackgroundInRequestPaths(root string, _ *policy.Policy, r *report.Report) {
	allowed := loadContextBackgroundAllowlist(root)
	seen := map[string]bool{}

	for _, target := range contextBackgroundTargets {
		base := filepath.Join(root, filepath.FromSlash(target))
		_ = filepath.WalkDir(base, func(path string, entry os.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if entry.IsDir() {
				name := entry.Name()
				if name == ".git" || name == "vendor" || name == "testdata" {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(entry.Name(), ".go") || strings.HasSuffix(entry.Name(), "_test.go") {
				return nil
			}
			rel, _ := filepath.Rel(root, path)
			rel = filepath.ToSlash(rel)
			if allowed[rel] {
				seen[rel] = true
				return nil
			}
			for _, line := range contextBackgroundLines(path) {
				r.Violations = append(r.Violations, report.Violation{
					File:        rel,
					Rule:        contextBackgroundRule,
					MatchedRule: "context_background_call",
					Severity:    string(report.SeverityError),
					Note:        "context.Background() in request path at line " + strconv.Itoa(line) + "; derive the caller ctx or use context.WithoutCancel(ctx) + WithTimeout, or add the file to " + contextBackgroundAllowlistPath,
				})
			}
			return nil
		})
	}

	var stale []string
	for path := range allowed {
		if !seen[path] {
			stale = append(stale, path)
		}
	}
	sort.Strings(stale)
	for _, path := range stale {
		r.Violations = append(r.Violations, report.Violation{
			File:        path,
			Rule:        contextBackgroundStaleRule,
			MatchedRule: "context_background_allowlist_stale_entry",
			Severity:    string(report.SeverityError),
			Note:        "allowlist entry no longer calls context.Background(); delete it from " + contextBackgroundAllowlistPath,
		})
	}
}

func contextBackgroundLines(path string) []int {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, nil, 0)
	if err != nil {
		return nil
	}
	var out []int
	ast.Inspect(file, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "Background" {
			return true
		}
		ident, ok := sel.X.(*ast.Ident)
		if !ok || ident.Name != "context" {
			return true
		}
		out = append(out, fset.Position(call.Pos()).Line)
		return true
	})
	sort.Ints(out)
	return out
}

func loadContextBackgroundAllowlist(root string) map[string]bool {
	out := map[string]bool{}
	f, err := os.Open(filepath.Join(root, contextBackgroundAllowlistPath))
	if err != nil {
		return out
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		path, _, _ := strings.Cut(line, " #")
		out[strings.TrimSpace(path)] = true
	}
	return out
}
