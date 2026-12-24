package boundaries

import (
	"bufio"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/cmd/archcheck/policy"
	"github.com/Marcuss-ops/PipelineGen/cmd/archcheck/report"
)

const platformCapabilitiesBoundaryRule = "platform_must_not_import_capabilities"
const platformCapabilitiesInventoryStaleRule = "platform_capabilities_inventory_stale"

const platformCapabilitiesAllowlistPath = "architecture/platform-capabilities-allowlist.txt"

// ScanPlatformCapabilitiesBoundary forbids NEW imports from internal/platform
// to internal/capabilities. The existing debt is recorded as an exact
// (file -> import) allowlist that ratchets DOWN only: a migrated file must
// delete its entries in the same change (stale entries fail the gate).
func ScanPlatformCapabilitiesBoundary(root string, _ *policy.Policy, r *report.Report) {
	allowed := loadPlatformCapabilitiesAllowlist(root)
	seen := map[string]bool{}

	platformRoot := filepath.Join(root, "internal", "platform")
	_ = filepath.WalkDir(platformRoot, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if entry.IsDir() {
			if entry.Name() == ".git" || entry.Name() == "vendor" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(entry.Name(), ".go") || strings.HasSuffix(entry.Name(), "_test.go") {
			return nil
		}
		scanPlatformCapabilitiesFile(root, path, allowed, seen, r)
		return nil
	})

	for key := range allowed {
		if !seen[key] {
			file, _, _ := strings.Cut(key, " -> ")
			r.Violations = append(r.Violations, report.Violation{
				File:        file,
				Rule:        platformCapabilitiesInventoryStaleRule,
				MatchedRule: "platform_capabilities_allowlist_stale_entry",
				Severity:    string(report.SeverityError),
				Note:        "allowlist entry no longer imports the capability package; delete it from " + platformCapabilitiesAllowlistPath,
			})
		}
	}
}

func scanPlatformCapabilitiesFile(root, path string, allowed, seen map[string]bool, r *report.Report) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
	rel, _ := filepath.Rel(root, path)
	rel = filepath.ToSlash(rel)
	if err != nil {
		r.Violations = append(r.Violations, report.Violation{
			File: rel, Rule: platformCapabilitiesBoundaryRule, MatchedRule: "platform_capabilities_parse_error",
			Severity: string(report.SeverityError), Note: "platform file cannot be parsed: " + err.Error(),
		})
		return
	}
	const modulePrefix = "github.com/Marcuss-ops/PipelineGen/"
	for _, imp := range file.Imports {
		full := strings.Trim(strings.TrimSpace(imp.Path.Value), `"`)
		short := strings.TrimPrefix(full, modulePrefix)
		if !strings.HasPrefix(short, "internal/capabilities/") {
			continue
		}
		key := rel + " -> " + short
		if allowed[key] {
			seen[key] = true
			continue
		}
		r.Violations = append(r.Violations, report.Violation{
			File:        rel,
			Rule:        platformCapabilitiesBoundaryRule,
			MatchedRule: "platform_imports_capability",
			Severity:    string(report.SeverityError),
			Note:        "platform adapter must not import " + short + "; move the pure vocabulary to internal/kernel or depend on a port",
		})
	}
}

func loadPlatformCapabilitiesAllowlist(root string) map[string]bool {
	out := map[string]bool{}
	f, err := os.Open(filepath.Join(root, platformCapabilitiesAllowlistPath))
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
		parts := strings.SplitN(line, "->", 2)
		if len(parts) != 2 {
			continue
		}
		file := strings.TrimSpace(parts[0])
		imp := strings.TrimSpace(parts[1])
		sort.Strings([]string{})
		out[file+" -> "+imp] = true
	}
	return out
}
