// Package scan — percheck_metadata_key_registry_test.go
// (PR-METADATA-REGISTRY-FOUNDATION, July 2026)
//
// Pins the in-tree forward-prevention gate for the
// Asset.Metadata name-spaced key alphabet. Builds a
// synthetic `internal/kernel/asset/metadata_registry.go`
// inside a `t.TempDir()` and verifies that the scanner:
//
//   - PASSES when a registered name-spaced key is
//     referenced via the typed accessor surface.
//
//   - FAILS  when an unregistered name-spaced key is
//     referenced UNCONDITIONALLY (forward-prevention
//     gate, error-severity, --strict promotes to
//     ExitViolations).
//
//   - RESIDUES (WARNs, does NOT fail) bare keys
//     (migration-window discipline; godlike/07
//     NO-FAKE-AVAILABILITY).
//
//   - CONFIG-FAILS when the canonical file is missing
//     or present-but-empty (godlike/07 fail-closed
//     surface; mirrors
//     percheck_asset_state_canonical_14).
//
//   - RESIDUES (WARNs) comment-only references to
//     name-spaced keys (descriptive prose is not a
//     real consumer).
//
// Tests are HERMETIC (each owns its own t.TempDir())
// so the project-wide test suite stays residue-honest
// — no shared filesystem fixtures, no chmod chases.
package governance

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Marcuss-ops/PipelineGen/cmd/archcheck/policy"
	"github.com/Marcuss-ops/PipelineGen/cmd/archcheck/report"
)

// writeFakeMetadataKeyRegistry creates a tempDir/<canon_path>
// style `metadata_registry.go` file with exactly `entries`
// {Key, Owner, Type} tuple. The file uses the SINGLE-LINE
// struct-literal parser shape so the scanner regex can
// extract the alphabet.
func writeFakeMetadataKeyRegistry(t *testing.T, tempDir string, entries [][3]string) string {
	t.Helper()
	dir := filepath.Join(tempDir, "internal", "kernel", "asset", "detail")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir fake asset registry dir: %v", err)
	}
	var b []byte
	b = append(b, []byte("package asset\n\n")...)
	b = append(b, []byte("// canonical registry test fixture.\n")...)
	for _, e := range entries {
		b = append(b, []byte("{Key: \""+e[0]+"\", Owner: \""+e[1]+"\", Type: \""+e[2]+"\"},\n")...)
	}
	path := filepath.Join(dir, "metadata_registry.go")
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatalf("write fake registry: %v", err)
	}
	return path
}

// writeFakeCallerFile writes a production-style caller
// file at tempDir/<relPath> with the given body. The
// scanner walks the tempDir tree; this helper anchors
// the test fixtures inside the conventional
// `internal/...` packages.
func writeFakeCallerFile(t *testing.T, tempDir, relPath, body string) {
	t.Helper()
	fullPath := filepath.Join(tempDir, relPath)
	if err := os.MkdirAll(filepath.Dir(fullPath), 0o755); err != nil {
		t.Fatalf("mkdir caller dir: %v", err)
	}
	if err := os.WriteFile(fullPath, []byte(body), 0o644); err != nil {
		t.Fatalf("write caller file: %v", err)
	}
}

// freshReport returns an empty report wired for the
// scan-package convention (maps allocated so append
// does not panic on a nil-map deref).
func freshReport() *report.Report {
	return &report.Report{
		Summary: report.Summary{
			ByReason:   map[string]int{},
			BySeverity: map[string]int{},
		},
	}
}

// TestScanMetadataKeys_RegisteredKeyPasses —
// the happy path: a call to `GetMetadataString`
// with a key that IS in the canonical registry
// emits zero violations.
func TestScanMetadataKeys_RegisteredKeyPasses(t *testing.T) {
	tempDir := t.TempDir()
	writeFakeMetadataKeyRegistry(t, tempDir, [][3]string{
		{"youtube.video_id", "internal/application/youtube/", "string"},
		{"youtube.channel_id", "internal/application/youtube/", "string"},
	})
	writeFakeCallerFile(t, tempDir, "internal/application/youtube/foo.go",
		"package youtube\n\n"+
			"import \"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset\"\n\n"+
			"func getVideoID(a *asset.Asset) string { return a.GetMetadataString(\"youtube.video_id\") }\n"+
			"func getChannelID(a *asset.Asset) string { return a.GetMetadataString(\"youtube.channel_id\") }\n")
	r := freshReport()
	ScanMetadataKeys(tempDir, &policy.Policy{}, r)
	for _, v := range r.Violations {
		if v.Rule == metadataKeyScannerRule {
			t.Errorf("expected zero violations for registered key; got %+v", v)
		}
	}
}

// TestScanMetadataKeys_UnregisteredKeyFails —
// forward-prevention: a name-spaced key NOT in the
// registry emits an `unregistered_namespaced_key`
// violation.
func TestScanMetadataKeys_UnregisteredKeyFails(t *testing.T) {
	tempDir := t.TempDir()
	writeFakeMetadataKeyRegistry(t, tempDir, [][3]string{
		{"youtube.video_id", "internal/application/youtube/", "string"},
	})
	writeFakeCallerFile(t, tempDir, "internal/application/foo/foo.go",
		"package foo\n\n"+
			"import \"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset\"\n\n"+
			"func bad(a *asset.Asset) string { return a.GetMetadataString(\"unregistered.key\") }\n")
	r := freshReport()
	ScanMetadataKeys(tempDir, &policy.Policy{}, r)
	found := 0
	for _, v := range r.Violations {
		if v.Rule == metadataKeyScannerRule &&
			v.MatchedRule == "unregistered_namespaced_key" {
			found++
			if !containsSubHelper(v.Note, "key: unregistered.key") {
				t.Errorf("violation Note should surface the offending key; got %q", v.Note)
			}
		}
	}
	if found != 1 {
		t.Errorf("expected exactly 1 unregistered_namespaced_key violation; got %d", found)
	}
}

// writeFakeBareMetadataAllowlist writes the transitional bare-key
// allowlist (owner + deadline + removal per row) under the canonical
// docs/migrations path inside tempDir.
func writeFakeBareMetadataAllowlist(t *testing.T, tempDir string, rows []string) {
	t.Helper()
	dir := filepath.Join(tempDir, "docs", "migrations")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir bare-key allowlist dir: %v", err)
	}
	var b []byte
	b = append(b, []byte("# fixture bare-key allowlist\n")...)
	for _, row := range rows {
		b = append(b, []byte(row+"\n")...)
	}
	if err := os.WriteFile(
		filepath.Join(dir, "bare-metadata-keys-allowlist.txt"), b, 0o644,
	); err != nil {
		t.Fatalf("write bare-key allowlist: %v", err)
	}
}

// bareAllowlistFutureDeadline / bareAllowlistPastDeadline keep the fixtures
// from rotting: an allowlist deadline is enforced, so a hardcoded date would
// turn this suite red the day it passes.
func bareAllowlistFutureDeadline() string {
	return time.Now().UTC().AddDate(1, 0, 0).Format("2006-01-02")
}

func bareAllowlistPastDeadline() string {
	return time.Now().UTC().AddDate(-1, 0, 0).Format("2006-01-02")
}

// bareKeyFixtureCaller is the production-style caller used by the bare-key
// cases: two index reads and one typed-accessor read, all bare.
const bareKeyFixtureCaller = "package infrastructure\n\n" +
	"import \"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset\"\n\n" +
	"func get(a *asset.Asset) string { return a.Metadata[\"drive_file_id\"] }\n" +
	"func set(a *asset.Asset) { a.Metadata[\"local_path\"] = \"x\" }\n" +
	"func getPath(a *asset.Asset) string { return a.GetMetadataString(\"quality_score\") }\n"

const bareKeyFixturePath = "internal/infrastructure/asset_repo.go"

// TestScanMetadataKeys_UnallowlistedBareKeyFails — godlike/08
// zero-baseline: a bare key is a HARD violation unless the dated
// allowlist exempts its file. The residue cannot grow, and no bare-key
// warning bucket survives to hide it.
func TestScanMetadataKeys_UnallowlistedBareKeyFails(t *testing.T) {
	tempDir := t.TempDir()
	writeFakeMetadataKeyRegistry(t, tempDir, [][3]string{
		{"youtube.video_id", "internal/application/youtube/", "string"},
	})
	writeFakeCallerFile(t, tempDir, bareKeyFixturePath, bareKeyFixtureCaller)
	r := freshReport()
	ScanMetadataKeys(tempDir, &policy.Policy{}, r)
	found := 0
	for _, v := range r.Violations {
		if v.Rule == metadataKeyScannerRule &&
			v.MatchedRule == "unallowlisted_bare_key" {
			found++
			if v.Severity != string(report.SeverityError) {
				t.Errorf("bare-key violation must be error-severity; got %q", v.Severity)
			}
		}
	}
	if found != 3 {
		t.Errorf("expected 3 unallowlisted_bare_key violations (one per bare key); got %d", found)
	}
	for _, w := range r.Warnings {
		if containsSubHelper(w, "bare-key-residue") {
			t.Errorf("bare-key residue must be a violation, not a warning; got %q", w)
		}
	}
}

// TestScanMetadataKeys_AllowlistedBareKeyExempt — a dated allowlist row
// exempts the file: zero violations AND zero bare-key warnings, so the
// residue is tracked debt (owner + deadline) instead of an anonymous
// ratchet.
func TestScanMetadataKeys_AllowlistedBareKeyExempt(t *testing.T) {
	tempDir := t.TempDir()
	writeFakeMetadataKeyRegistry(t, tempDir, [][3]string{
		{"youtube.video_id", "internal/application/youtube/", "string"},
	})
	writeFakeBareMetadataAllowlist(t, tempDir, []string{
		bareKeyFixturePath + " # owner=internal/capabilities/clips deadline=" +
			bareAllowlistFutureDeadline() + " removal=migrate-to-namespaced-keys",
	})
	writeFakeCallerFile(t, tempDir, bareKeyFixturePath, bareKeyFixtureCaller)
	r := freshReport()
	ScanMetadataKeys(tempDir, &policy.Policy{}, r)
	if len(r.Violations) != 0 {
		t.Errorf("allowlisted bare keys must not violate; got %+v", r.Violations)
	}
	for _, w := range r.Warnings {
		if containsSubHelper(w, "bare-key-residue") {
			t.Errorf("allowlisted bare keys must not warn; got %q", w)
		}
	}
}

// TestScanMetadataKeys_StaleBareAllowlistRowFails — the ratchet: a row
// whose file no longer carries a bare key is dead governance and fails
// closed, so the allowlist cannot outlive its migration.
func TestScanMetadataKeys_StaleBareAllowlistRowFails(t *testing.T) {
	tempDir := t.TempDir()
	writeFakeMetadataKeyRegistry(t, tempDir, [][3]string{
		{"youtube.video_id", "internal/application/youtube/", "string"},
	})
	writeFakeCallerFile(t, tempDir, "internal/infrastructure/clean_repo.go",
		"package infrastructure\n\n"+
			"import \"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset\"\n\n"+
			"func get(a *asset.Asset) string { return a.GetMetadataString(\"youtube.video_id\") }\n")
	writeFakeBareMetadataAllowlist(t, tempDir, []string{
		"internal/infrastructure/clean_repo.go # owner=internal/capabilities/clips deadline=" +
			bareAllowlistFutureDeadline() + " removal=migrate-to-namespaced-keys",
	})
	r := freshReport()
	ScanMetadataKeys(tempDir, &policy.Policy{}, r)
	found := 0
	for _, v := range r.Violations {
		if v.Rule == metadataKeyScannerRule &&
			v.MatchedRule == "bare_key_allowlist_stale" {
			found++
		}
	}
	if found != 1 {
		t.Errorf("expected exactly 1 bare_key_allowlist_stale violation; got %d", found)
	}
}

// TestScanMetadataKeys_ExpiredBareAllowlistDeadlineFails — the deadline
// is enforced, not decorative: a passed date fails closed and
// short-circuits the walk.
func TestScanMetadataKeys_ExpiredBareAllowlistDeadlineFails(t *testing.T) {
	tempDir := t.TempDir()
	writeFakeMetadataKeyRegistry(t, tempDir, [][3]string{
		{"youtube.video_id", "internal/application/youtube/", "string"},
	})
	writeFakeBareMetadataAllowlist(t, tempDir, []string{
		bareKeyFixturePath + " # owner=internal/capabilities/clips deadline=" +
			bareAllowlistPastDeadline() + " removal=migrate-to-namespaced-keys",
	})
	writeFakeCallerFile(t, tempDir, bareKeyFixturePath, bareKeyFixtureCaller)
	r := freshReport()
	ScanMetadataKeys(tempDir, &policy.Policy{}, r)
	found := 0
	for _, v := range r.Violations {
		if v.Rule == metadataKeyScannerRule &&
			v.MatchedRule == "bare_key_allowlist_deadline_expired" {
			found++
		}
	}
	if found != 1 {
		t.Errorf("expected exactly 1 bare_key_allowlist_deadline_expired violation; got %d", found)
	}
	if len(r.Violations) != 1 {
		t.Errorf("an expired deadline must short-circuit the walk; got %d violations", len(r.Violations))
	}
}

// TestScanMetadataKeys_IncompleteBareAllowlistRowFails — every row must
// carry owner, deadline and removal; a partial row is not an exemption.
func TestScanMetadataKeys_IncompleteBareAllowlistRowFails(t *testing.T) {
	tempDir := t.TempDir()
	writeFakeMetadataKeyRegistry(t, tempDir, [][3]string{
		{"youtube.video_id", "internal/application/youtube/", "string"},
	})
	writeFakeBareMetadataAllowlist(t, tempDir, []string{
		bareKeyFixturePath + " # owner=internal/capabilities/clips deadline=" + bareAllowlistFutureDeadline(),
	})
	writeFakeCallerFile(t, tempDir, bareKeyFixturePath, bareKeyFixtureCaller)
	r := freshReport()
	ScanMetadataKeys(tempDir, &policy.Policy{}, r)
	found := 0
	for _, v := range r.Violations {
		if v.Rule == metadataKeyScannerRule &&
			v.MatchedRule == "bare_key_allowlist_entry_incomplete" {
			found++
		}
	}
	if found != 1 {
		t.Errorf("expected exactly 1 bare_key_allowlist_entry_incomplete violation; got %d", found)
	}
}

// TestScanMetadataKeys_CanonicalMissing — godlike/07
// fail-closed: a missing canonical registry file emits a
// typed `registry_canonical_missing` violation.
func TestScanMetadataKeys_CanonicalMissing(t *testing.T) {
	tempDir := t.TempDir()
	// Intentionally NOT write the canonical registry file.
	r := freshReport()
	ScanMetadataKeys(tempDir, &policy.Policy{}, r)
	found := 0
	for _, v := range r.Violations {
		if v.Rule == metadataKeyScannerRule &&
			v.MatchedRule == "registry_canonical_missing" {
			found++
		}
	}
	if found != 1 {
		t.Errorf("expected exactly 1 registry_canonical_missing violation; got %d", found)
	}
	// missing canonical must short-circuit the walk so
	// downstream files are NOT scanned.
	if len(r.Violations) > 1 {
		t.Errorf("missing-canonical must short-circuit the walk; got %d total violations", len(r.Violations))
	}
}

// TestScanMetadataKeys_CanonicalEmpty —
// present-but-empty canonical registry surfaces a
// typed `registry_canonical_empty` violation
// (mirrors percheck_asset_state_canonical_14
// discipline).
func TestScanMetadataKeys_CanonicalEmpty(t *testing.T) {
	tempDir := t.TempDir()
	// Write the canonical file with ZERO entries
	// (just a package decl + header — the scanner
	// regex finds no {Key, Owner, Type} tuple).
	dir := filepath.Join(tempDir, "internal", "kernel", "asset", "detail")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(
		filepath.Join(dir, "metadata_registry.go"),
		[]byte("package asset\n\n// canonical registry test fixture\n"),
		0o644,
	); err != nil {
		t.Fatalf("write empty registry: %v", err)
	}
	r := freshReport()
	ScanMetadataKeys(tempDir, &policy.Policy{}, r)
	found := 0
	for _, v := range r.Violations {
		if v.Rule == metadataKeyScannerRule &&
			v.MatchedRule == "registry_canonical_empty" {
			found++
		}
	}
	if found != 1 {
		t.Errorf("expected exactly 1 registry_canonical_empty violation; got %d", found)
	}
}

// TestScanMetadataKeys_CommentOnlyResidue — a
// comment line containing the namespaced regex shape
// is residue-accounted (warnings), NOT violated.
func TestScanMetadataKeys_CommentOnlyResidue(t *testing.T) {
	tempDir := t.TempDir()
	writeFakeMetadataKeyRegistry(t, tempDir, [][3]string{
		{"youtube.video_id", "internal/application/youtube/", "string"},
	})
	writeFakeCallerFile(t, tempDir, "internal/application/youtube/comment.go",
		"package youtube\n\n"+
			"// see youtube.unregistered.key for a future-proof placeholder.\n"+
			"// the actual code: a.GetMetadataString(\"youtube.video_id\")\n"+
			"func real() string { return \"x\" }\n")
	r := freshReport()
	ScanMetadataKeys(tempDir, &policy.Policy{}, r)
	for _, v := range r.Violations {
		if v.Rule == metadataKeyScannerRule &&
			v.MatchedRule == "unregistered_namespaced_key" {
			t.Errorf("comment-only references must NOT trip violations; got %+v", v)
		}
	}
}

// containsSubHelper is a stdlib-free substring check
// (mirrors `containsSubstring` in
// percheck_asset_state_canonical_14_test.go) — the
// scan-package tests intentionally do not import
// strings.Contains to keep the dependency graph
// minimal.
func containsSubHelper(haystack, needle string) bool {
	if len(needle) == 0 {
		return true
	}
	for i := 0; i+len(needle) <= len(haystack); i++ {
		if haystack[i:i+len(needle)] == needle {
			return true
		}
	}
	return false
}
