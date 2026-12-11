// Package scan — percheck_media_identity_sqlite_ban.go
//
// Forward-prevention gate for the retired SQLite media-identity fallback.
//
// canonical_identity_adapter.go used to resolve provider identity against the
// operational SQLite registry whenever the PostgreSQL media SSOT was absent or
// failed to wire. That made two databases into identity authorities for the
// same media fact: an asset committed by the canonical PostgreSQL committer
// could be invisible to a resolver reading the SQLite mirror, and a PG wiring
// error silently downgraded identity to a different catalog.
//
// The fallback is now deleted; a missing media plane is fail-closed
// (NoopCanonicalIdentityResolver). This gate keeps it deleted: a production
// file under internal/app/wiring/media must not import
// internal/platform/sqlite/mediaregistry. The admin audit/backfill commands
// are deliberately outside this scope — they are explicit operator tools, not
// the composition root's identity decision.
//
// matched rule_id: `percheck_media_identity_sqlite_ban`.
package boundaries

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/cmd/archcheck/policy"
	"github.com/Marcuss-ops/PipelineGen/cmd/archcheck/report"
)

const mediaIdentitySQLiteBanRule = "percheck_media_identity_sqlite_ban"

// mediaIdentitySQLiteImportPath is the retired identity implementation.
const mediaIdentitySQLiteImportPath = "github.com/Marcuss-ops/PipelineGen/internal/platform/sqlite/mediaregistry"

// mediaIdentitySQLiteScanDir is the only composition-root package that wires
// media identity. It is an exact directory, not a prefix, so a new package
// cannot inherit the exemption by accident.
const mediaIdentitySQLiteScanDir = "internal/app/wiring/media"

// ScanMediaIdentitySQLiteBan walks the wiring media package and reports every
// import of the retired SQLite identity registry.
func ScanMediaIdentitySQLiteBan(root string, _ *policy.Policy, r *report.Report) {
	dir := filepath.Join(root, mediaIdentitySQLiteScanDir)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		path := filepath.Join(dir, name)
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if err != nil {
			continue
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			continue
		}
		relSlash := filepath.ToSlash(rel)
		for _, imp := range file.Imports {
			importPath, err := strconv.Unquote(imp.Path.Value)
			if err != nil || importPath != mediaIdentitySQLiteImportPath {
				continue
			}
			r.Violations = append(r.Violations, report.Violation{
				Package:     pkgFromMediaIdentitySQLiteRel(relSlash),
				File:        relSlash,
				Line:        fset.Position(imp.Pos()).Line,
				Rule:        mediaIdentitySQLiteBanRule,
				Severity:    string(report.SeverityError),
				MatchedRule: "media_identity_sqlite_import",
				Note: "the SQLite media identity registry is not an identity authority: wire PostgreSQL media SSOT or return NoopCanonicalIdentityResolver (fail-closed). " +
					"The retired fallback is percheck_media_identity_sqlite_ban.",
			})
		}
	}
}

func pkgFromMediaIdentitySQLiteRel(rel string) string {
	dir := filepath.Dir(rel)
	if dir == "." || dir == "" {
		return "."
	}
	return filepath.ToSlash(dir)
}
