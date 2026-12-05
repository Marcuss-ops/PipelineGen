// Package scan — ssot_facts.go: the per-fact VOCABULARY consumed by the
// generic SSOT engine (ssot.go) and its registry (ssot_registry.go).
//
// This file owns everything that is specific to a fact — its rule id, its
// notes, its detection regexes, its canonical owner paths, and (for the facts
// that need cross-line state or a residue bucket) its per-file scanner. It
// owns NO walk, NO skip logic, NO snippet truncation and NO package
// extraction: the engine owns those once for every fact.
//
// Before the consolidation each fact below carried its own copy of that
// skeleton; the stateful scanners at the bottom of these files were ~150
// to ~380 lines each, most of it the same walk/emit/truncate boilerplate.
//
// The hardcoded-lexicon (stop-word map) fact lives in its sibling
// ssot_fact_lexicon.go: it carries the LEXICON_MIRROR_DEBT deferral machinery,
// and splitting keeps both files under the max_lines_per_file_strict cap.
package governance

import (
	"bufio"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Marcuss-ops/PipelineGen/cmd/archcheck/report"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset/detail"
)

// ── Rule ids ───────────────────────────────────────────────────────────────
//
// These strings are the report.Rule values and are part of the observable
// contract (dashboards, the CI gate list and the per-gate tests pin them).
const (
	embeddingConstantsRule         = "percheck_embedding_constants_ssot"
	durationProbeSSOTRule          = "percheck_duration_probe_ssot"
	observabilityOperationSSOTRule = "percheck_observability_operation_ssot"
	speechTimingSSOTRule           = "percheck_speech_timing_ssot"
	projectDerivationSSOTRule      = "percheck_project_derivation_ssot"
	evidencePrecedenceSSOTRule     = "percheck_evidence_precedence_ssot"
	stopwordMapRule                = "percheck_stopword_maps_in_app"
	// metadataKeyScannerRule is the rule id of THIS gate. It deliberately
	// does NOT reuse the historical `percheck_metadata_registry` id (which
	// belonged to the retirement-tracked `map[string]any` ban): a shared id
	// made two semantically independent gates indistinguishable in the
	// report, in policy hard_gates and in the golden fixtures.
	metadataKeyScannerRule      = "percheck_metadata_key_registry"
	indexedStateWriterSSOTRule  = "percheck_indexed_state_writer_ssot"
	assetCommitterEventSSOTRule = "percheck_asset_committer_event_ssot"
)

// ── 1. Embedding model-id constants ───────────────────────────────────────
//
// godlike/06: the text-embedding identity facts (model id, revision,
// dimension) have ONE owner — internal/kernel/models. internal/kernel/embedding
// re-exports them via aliases. Historical drift (nomic-embed-text vs
// multilingual-e5-base) broke query/document vector coherence, so this gate
// fails closed on a re-introduced model-id declaration.
//
// Scope covers DECLARATION lines (`<ident> = "<model>"`, optionally
// preceded by const/var) AND the config `default:"<model>"` struct-tag form.
// The tag was the historical escape hatch: it is not an `=` assignment, so
// the declaration regex never saw it and the config layer became a second
// owner of the identity. Data flowing through the pgvector schema is still
// validated by the boot-time embedding-contract handshake.
// The set covers BOTH embedding families (text/E5 AND visual/SigLIP): the
// visual model id has the same one-owner contract as the text one, and a
// second declaration of it (e.g. a package-local DefaultVisualModelID) drifts
// the HNSW dimension, the sidecar handshake and the Python mirror together.
var embeddingModelIDLiteralRE = regexp.MustCompile(
	`^\s*(?:const|var)?\s*[A-Za-z_][A-Za-z0-9_]*\s*=\s*"(nomic-embed-text|intfloat/multilingual-e5-base|multilingual-e5-base|multilingual-e5-small|multilingual-e5-large|google/siglip-so400m-patch14-384|siglip-so400m-patch14-384)"`,
)

// embeddingModelDefaultTagRE catches the struct-tag default form, e.g.
// `default:"intfloat/multilingual-e5-base"`, which is a second declaration of
// the identity even though it is not a Go assignment.
var embeddingModelDefaultTagRE = regexp.MustCompile(
	`default:"(nomic-embed-text|intfloat/multilingual-e5-base|multilingual-e5-base|multilingual-e5-small|multilingual-e5-large|google/siglip-so400m-patch14-384|siglip-so400m-patch14-384)"`,
)

const embeddingConstantsNote = "forbidden embedding model-id declaration outside the canonical model-registry SSOT (PR-HASH-SEMANTICS item 16, August 2026); godlike/06 SSOT requires every embedding identity fact (model id, revision, dimension) to be owned ONLY by internal/kernel/models, for BOTH families (text: intfloat/multilingual-e5-base; visual: google/siglip-so400m-patch14-384). Do NOT declare a new embedding-model constant/variable in another package — reference internal/kernel/models.CanonicalTextModelID / CanonicalVisualModelID (or the internal/kernel/embedding aliases) instead. Historical drift (nomic-embed-text vs multilingual-e5-base text, and 768 vs 1152 visual) broke query/document vector coherence; this gate fails closed on any re-introduction."

// ── 2. Duration probe (no raw ffprobe/ffmpeg spawn) ───────────────────────
//
// The canonical media capability (internal/platform/media/rustexec + the
// render probe adapter) is the single owner of media-binary execution. Every
// other package measures duration through rustexec.VideoProcessor.Probe and
// internal/kernel/asset.ResolveAssetDuration.
const durationProbeSSOTNote = "forbidden direct ffprobe/ffmpeg process spawn outside the canonical media probe capability (internal/platform/media/). Duration measurement MUST go through the canonical probe port (rustexec.VideoProcessor.Probe) and the kernel duration contract (internal/kernel/asset.ResolveAssetDuration); never a raw ffprobe/ffmpeg subprocess."

// durationProbeSSOTMatch reports whether a line spawns a raw ffprobe/ffmpeg
// process: an exec.Command(Context) call carrying the literal binary name.
func durationProbeSSOTMatch(line string) bool {
	lower := strings.ToLower(line)
	if !strings.Contains(lower, "exec.command") {
		return false
	}
	return strings.Contains(lower, `"ffprobe"`) || strings.Contains(lower, `"ffmpeg"`)
}

// ── 3. Observability operation (single writer + retired recorder) ─────────
//
// Prevents the two most dangerous regressions: reintroducing the retired
// measurement-recorder contract, or writing the performance read model from a
// second package. It deliberately does NOT ban infrastructure/health timers;
// those are outside run metrics.
const observabilityOperationCanonicalStore = "internal/platform/sqlite/performance/"

const (
	observabilityOperationRetiredRecorderNote = "retired MeasuredOperationRecorder; promote to OperationReport and use OperationReportProjectionRecorder"
	observabilityOperationSecondWriterNote    = "performance_operations is a read model; write it only through the canonical projection store"
)

// ── 4. Speech timing (canonical validated builder only) ───────────────────
//
// SpeechTimingArtifact literals must be built by
// internal/capabilities/audio/speech_artifact.go::BuildSpeechTimingArtifact,
// which assembles AND validates the provider-neutral word-boundary contract.
const speechTimingSSOTNote = "forbidden direct SpeechTimingArtifact struct-literal construction outside the canonical builder (internal/capabilities/audio/speech_artifact.go::BuildSpeechTimingArtifact). Consumers must treat the artifact as a read-only projection and build it only through the canonical validated constructor."

const speechTimingSSOTLiteral = "SpeechTimingArtifact{"

// ── 5. Project derivation (no hardcoded "scene" fallback) ─────────────────
//
// Project originates from internal/kernel/script.ArtifactRoutingContext and
// propagates verbatim; an empty project with a requested publish fails closed
// (ErrProjectRequired) instead of fabricating a namespace.
const projectDerivationSSOTNote = "forbidden hardcoded scene project-namespace derivation. Project must originate from the canonical routing context (internal/kernel/script.ArtifactRoutingContext) and propagate verbatim; an empty project with a requested publish fails closed (ErrProjectRequired) instead of silently falling back to a fabricated namespace."

// projectDerivationSSOTRe matches the retired `project = "scene"` fallback
// shapes (assignment, struct-literal field, comparison), case-insensitive.
var projectDerivationSSOTRe = regexp.MustCompile(`(?i)project\s*(?:=|:=|==)\s*"scene"`)

// ── 6. Evidence precedence (no transcript-first local helper) ─────────────
//
// The single owner is internal/kernel/asset/evidence.go::ResolveEvidence
// (transcript → semantic_summary → visual_summary → summary → description →
// fail closed). Producers build asset.EvidenceInput and call ResolveEvidence.
const evidencePrecedenceSSOTNote = "forbidden evidence-precedence re-implementation. The single owner is internal/kernel/asset/evidence.go::ResolveEvidence (transcript → semantic_summary → visual_summary → summary → description → fail closed). Build asset.EvidenceInput and call ResolveEvidence instead of re-ordering the tiers in a local first-non-empty helper."

// evidencePrecedenceSSOTHelperRe matches the selection-helper call shapes that
// historically drifted into per-consumer evidence-precedence copies.
var evidencePrecedenceSSOTHelperRe = regexp.MustCompile(`(?i)\b(firstString|firstNonEmpty|firstNonEmptyString|firstNonEmptyProvider|coalesce|pickFirst|firstEvidence)\s*\(`)

// evidencePrecedenceSSOTTranscriptRe pins the defining first tier: transcript
// is the tier whose presence marks an evidence precedence rather than an
// unrelated fallback (URLs, titles, provider ids).
var evidencePrecedenceSSOTTranscriptRe = regexp.MustCompile(`"transcript"`)

// evidencePrecedenceSSOTOtherTierRe matches any non-transcript canonical tier
// a transcript-first selection may be ordered against.
var evidencePrecedenceSSOTOtherTierRe = regexp.MustCompile(`"semantic_summary"|"visual_summary"|"summary"|"description"`)

// ── 7. Metadata-key registry (name-spaced Asset.Metadata alphabet) ────────
//
// Every name-spaced (`a.b.c`-containing) key in `Asset.Metadata[...]` literals
// or the typed accessor surface MUST be declared in the canonical registry.
// Bare keys (no dot) are residue-allowed for the migration window and surfaced
// via warnings; comment-only references are residue-accounted too. A missing
// or empty canonical registry is a fail-closed configuration violation.
const metadataKeyCanonicalPath = "internal/kernel/asset/detail/metadata_registry.go"

// metadataKeyEntries comes from the COMPILED registry, never from a text parse
// of metadata_registry.go: a gate must not keep a second copy of the knowledge
// it protects, and a regex over the owner's own source let a doc example
// become the whitelist.
func metadataKeyEntries() []detail.MetadataKeySpec {
	return detail.AllowedMetadataKeys()
}

// metadataKeyScannerAccessRe matches BOTH direct `Metadata["X.Y.Z"]` index
// access AND the typed accessor surface (`GetMetadataString`, `GetMetadataInt`,
// `SetMetadataString`, `SetMetadataInt`, `MetadataBool`, `MetadataFloat`,
// `MetadataStringSlice`, `MetadataString`).
var metadataKeyScannerAccessRe = regexp.MustCompile(
	`(?:Metadata\[\s*|GetMetadata(?:String|Int|Bool|Float|StringSlice)\(\s*|SetMetadata(?:String|Int|Bool|Float|StringSlice)\(\s*|Metadata(?:Bool|Float|StringSlice|String)\(\s*)"([a-z][a-z0-9_.\-]*)"`,
)

// metadataKeyScannerNote is the violation Note string for unregistered
// name-spaced keys.
const metadataKeyScannerNote = "forbidden name-spaced Asset.Metadata key outside canonical registry (`internal/kernel/asset/detail/metadata_registry.go`); godlike/06 SSOT requires every `provider.*` style key to be declared in `allowedMetadataKeys` with `Owner` + `Type` before being written or read. Bare keys (no dot) are governed separately: `metadataKeyBareKeyNote`."

// ── 7a. Bare-key transitional allowlist (owner + deadline) ────────────────
//
// The residue for bare (non-namespaced) keys is NOT a silent ratchet any
// more. godlike/08 zero-baseline: a migration window is either being
// closed or it is permanent debt. Every remaining bare key therefore needs
// a dated row in this allowlist, and an unlisted one is a violation, so
// the residue can only shrink. A row whose file no longer carries a bare
// key is dead governance and fails closed too — the allowlist must mirror
// the codebase exactly.
const metadataKeyBareAllowlistFile = "docs/migrations/bare-metadata-keys-allowlist.txt"

// metadataKeyBareKeyNote is the violation Note string for a bare key that
// the transitional allowlist does not exempt.
const metadataKeyBareKeyNote = "forbidden bare (non-namespaced) Asset.Metadata key outside the transitional allowlist (`" + metadataKeyBareAllowlistFile + "`); godlike/08 zero-baseline: the migration window is CLOSED for new bare keys, so a new one must enter through the name-spaced surface (`provider.*`) declared by the canonical registry instead. Fix: reference the name-spaced key via the typed accessors, or add a dated row (`path # owner=<owner> deadline=<YYYY-MM-DD> removal=<trigger>`) as an explicit, expiring exception."

// metadataKeyBareAllowlistNote is the shared remediation text for the
// allowlist's own integrity failures (incomplete/malformed/expired/stale).
const metadataKeyBareAllowlistNote = "bare-key allowlist integrity (godlike/08 zero-baseline applied to the migration window): the file is the complete and dated inventory of the bare metadata-key residue, so it may not contain a row without owner+deadline+removal, a malformed deadline, an expired deadline, or a row whose file no longer has a bare key. Remove the migration, delete the stale row in the same change, or re-baseline it with a new owner+deadline — never extend the window silently."

// metadataKeyBareEntry is one parsed allowlist row.
type metadataKeyBareEntry struct {
	Owner    string
	Deadline time.Time
	Removal  string
}

// metadataKeyScanState is the per-run state shared by the metadata-key
// scanner (ScanFile) and its ratchet pass (Finalize): the canonical
// name-spaced alphabet, the dated bare-key exemptions, and the set of
// exempted files that actually still carry a bare key.
type metadataKeyScanState struct {
	bare        map[string]metadataKeyBareEntry
	bareTouched map[string]bool
}

// loadMetadataKeyBareAllowlist parses and validates the transitional
// bare-key allowlist. Every integrity failure is emitted here (config
// time) so the walk never buries it under per-file violations. A MISSING
// file exempts nothing — bare keys then become violations, which is the
// fail-closed direction.
func loadMetadataKeyBareAllowlist(root string, r *report.Report, rule *ssotRule) map[string]metadataKeyBareEntry {
	entries := make(map[string]metadataKeyBareEntry)
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(metadataKeyBareAllowlistFile)))
	if err != nil {
		return entries
	}
	today := time.Now().UTC().Truncate(24 * time.Hour)
	for i, raw := range strings.Split(string(data), "\n") {
		lineNo := i + 1
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		entry, annotation := trimmed, ""
		if cut := strings.Index(trimmed, "#"); cut >= 0 {
			entry = strings.TrimSpace(trimmed[:cut])
			annotation = trimmed[cut+1:]
		}
		if entry == "" {
			continue
		}
		owner, deadlineText, removal := parseMetadataKeyBareAnnotation(annotation)
		if owner == "" || deadlineText == "" || removal == "" {
			ssotEmit(r, rule, metadataKeyBareAllowlistFile, lineNo, "bare_key_allowlist_entry_incomplete",
				metadataKeyBareAllowlistNote+" | entry "+entry+" must declare owner, deadline, and removal")
			continue
		}
		deadline, parseErr := time.Parse("2006-01-02", deadlineText)
		if parseErr != nil {
			ssotEmit(r, rule, metadataKeyBareAllowlistFile, lineNo, "bare_key_allowlist_deadline_malformed",
				metadataKeyBareAllowlistNote+" | entry "+entry+" declares deadline "+deadlineText+", which is not YYYY-MM-DD")
			continue
		}
		if deadline.Before(today) {
			ssotEmit(r, rule, metadataKeyBareAllowlistFile, lineNo, "bare_key_allowlist_deadline_expired",
				metadataKeyBareAllowlistNote+" | entry "+entry+" (owner="+owner+", removal="+removal+") passed its "+deadlineText+" deadline")
			continue
		}
		entries[filepath.ToSlash(entry)] = metadataKeyBareEntry{Owner: owner, Deadline: deadline, Removal: removal}
	}
	return entries
}

// parseMetadataKeyBareAnnotation extracts the `key=value` annotation fields
// from an allowlist row. Unknown fields are ignored so the file can carry
// extra operator context without tripping the gate.
func parseMetadataKeyBareAnnotation(annotation string) (owner, deadline, removal string) {
	for _, field := range strings.Fields(annotation) {
		key, value := "", ""
		if cut := strings.Index(field, "="); cut >= 0 {
			key = strings.TrimSpace(field[:cut])
			value = strings.Trim(strings.TrimSpace(field[cut+1:]), `"'`)
		}
		switch key {
		case "owner":
			owner = value
		case "deadline":
			deadline = value
		case "removal", "removal_trigger":
			removal = value
		}
	}
	return owner, deadline, removal
}

// validateMetadataKeyRegistry reads the COMPILED canonical registry (via
// detail.AllowedMetadataKeys) and emits typed CONFIGURATION_ERROR violations
// for an empty or malformed alphabet. There is no file to open: the registry is
// Go code, so a missing-file state cannot exist and a comment can never become
// the whitelist.
//
// godlike/07 fail-closed: the configuration errors are `error`-severity. A
// silent pass on an empty registry would convert the forward-prevention gate
// into an unconditional no-op.
func validateMetadataKeyRegistry(r *report.Report) {
	entries := metadataKeyEntries()
	if len(entries) == 0 {
		r.Violations = append(r.Violations, report.Violation{
			Package:     "internal/kernel/asset",
			File:        metadataKeyCanonicalPath,
			Line:        0,
			Rule:        metadataKeyScannerRule,
			Severity:    string(report.SeverityError),
			MatchedRule: "registry_canonical_empty",
			Note: metadataKeyScannerNote +
				" | AllowedMetadataKeys() returned no entries — the compiled registry must declare at least one namespaced key (an empty alphabet turns this gate into a silent pass)",
		})
	}
	for _, entry := range entries {
		if err := detail.ValidateMetadataKeyShape(entry.Key); err != nil {
			r.Violations = append(r.Violations, report.Violation{
				Package:     "internal/kernel/asset",
				File:        metadataKeyCanonicalPath,
				Line:        0,
				Rule:        metadataKeyScannerRule,
				Severity:    string(report.SeverityError),
				MatchedRule: "registry_canonical_malformed",
				Note:        metadataKeyScannerNote + " | registered key " + strconv.Quote(entry.Key) + " is malformed: " + err.Error(),
			})
		}
	}
}

// metadataKeyHasConfigViolation reports whether validateMetadataKeyRegistry
// emitted a typed registry config violation, so the walk is skipped and the
// report does NOT flood with config-drift violations on top of the real cause.
func metadataKeyHasConfigViolation(r *report.Report) bool {
	for _, v := range r.Violations {
		if v.Rule == metadataKeyScannerRule &&
			(v.MatchedRule == "registry_canonical_empty" ||
				v.MatchedRule == "registry_canonical_malformed") {
			return true
		}
	}
	return false
}

// scanMetadataKeysRuleFile walks one file's lines and emits an
// `unregistered_namespaced_key` violation per unknown name-spaced key and an
// `unallowlisted_bare_key` violation per bare key the dated allowlist does
// not exempt. Comment-only references stay residue-accounted as warnings.
// An exempted bare key is tracked (not warned) so the Finalize pass can
// ratchet the row away once the migration lands.
func scanMetadataKeysRuleFile(state any, path, relPath string, r *report.Report, rule *ssotRule) {
	scanState, _ := state.(*metadataKeyScanState)
	if scanState == nil {
		return
	}

	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer func() { _ = f.Close() }()

	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	lineNo := 0
	commentOnly := 0
	for sc.Scan() {
		lineNo++
		line := sc.Text()
		matches := metadataKeyScannerAccessRe.FindAllStringSubmatch(line, -1)
		if len(matches) == 0 {
			continue
		}
		isComment := ssotIsComment(line, ssotCommentPrefixes)
		for _, m := range matches {
			key := m[1]
			if isComment {
				// Comment-only reference: residue-accounted, NOT violated.
				commentOnly++
				continue
			}
			if !strings.Contains(key, ".") {
				// Bare key: only a dated allowlist row exempts it. An
				// unlisted one is a hard violation, so the residue can
				// never grow back.
				if _, exempt := scanState.bare[relPath]; exempt {
					scanState.bareTouched[relPath] = true
					continue
				}
				ssotEmit(r, rule, relPath, lineNo, "unallowlisted_bare_key",
					metadataKeyBareKeyNote+" | key: "+key)
				continue
			}
			if detail.HasMetadataKey(key) {
				continue
			}
			ssotEmit(r, rule, relPath, lineNo, "unregistered_namespaced_key",
				metadataKeyScannerNote+" | key: "+key)
		}
	}
	if commentOnly > 0 {
		ssotWarn(r, rule, "commentonly-residue:",
			strconv.Itoa(commentOnly)+" comment-only metadata-key reference(s) in "+relPath+
				" (descriptive prose; non-fatal per godlike/07 no-fake-availability)")
	}
}

// finalizeMetadataKeys is the ratchet pass: an allowlist row whose file no
// longer carries a bare key is dead governance (godlike/08 zero-baseline),
// so it fails closed instead of silently grandfathering the next one.
func finalizeMetadataKeys(state any, r *report.Report, rule *ssotRule) {
	scanState, _ := state.(*metadataKeyScanState)
	if scanState == nil {
		return
	}
	stale := make([]string, 0, len(scanState.bare))
	for relPath := range scanState.bare {
		if scanState.bareTouched[relPath] {
			continue
		}
		stale = append(stale, relPath)
	}
	sort.Strings(stale)
	for _, relPath := range stale {
		ssotEmit(r, rule, metadataKeyBareAllowlistFile, 0, "bare_key_allowlist_stale",
			metadataKeyBareAllowlistNote+" | stale row: "+relPath+" no longer carries a bare metadata key")
	}
}

// ── 8. Indexed-state writer (single canonical media index plane) ────────
//
// The ONLY legitimate writer of the terminal INDEXED state on media_assets is
// the PostgreSQL media index plane (PostgresIndexWorker). The gate bans the SQL
// write from any file outside the canonical writer package, with a per-file
// `// INDEXED_WRITER_SCOPE: media-ssot` comment-marker allowlist.
//
// MEDIA LEGACY READ-PLANE DEMOLITION (2026-09-20): the historical SQLite
// writer (clipindexer.setIndexedAt, wired through the
// IndexingHandler → clipindexer.IndexClip → setIndexedAt chain) was DELETED
// together with the legacy media compatibility seam, so the canonical-path
// list ratcheted from 2 entries to 1. Listing a second engine here would have
// kept blessing a writer that no longer exists.
const indexedStateWriterSSOTScopeMarker = "INDEXED_WRITER_SCOPE: media-ssot"

// indexedStateWriterSSOTCanonicalPaths lists the canonical INDEXED writer
// package(s). The single owner is the PostgreSQL media index plane; files
// under this prefix are exempt.
var indexedStateWriterSSOTCanonicalPaths = []string{
	"internal/platform/postgres/media/",
}

const indexedStateWriterSSOTNote = "forbidden SQL write to media_assets.index_state='INDEXED' from a non-canonical file; the canonical INDEXED state transition is owned SOLELY by the PostgreSQL media index plane: PostgresIndexWorker (internal/platform/postgres/media/) -> embedding -> pgvector upsert -> fenced INDEXED (single atomic UPDATE on the media SSOT) -> outbox completed. Workflows MUST NOT bypass the canonical index worker; the only way to transition to INDEXED is through it. _test.go files are exempt (regression-guard surface). The comment-marker `// INDEXED_WRITER_SCOPE: media-ssot` in a file header is the documented allowlist for edge cases (none today). Per godlike/06 SSOT (one canonical owner per fact), the ONLY legitimate writer of index_state='INDEXED' is PostgresIndexWorker; the historical SQLite writer clipindexer.setIndexedAt was DELETED in the MEDIA LEGACY READ-PLANE DEMOLITION (2026-09-20). Per the user directive (Italian, July 2026): 'Fare in modo che lo stato asset.index.state=INDEXED passi solo dal consumer outbox dedicato.'"

// indexedStateWriterSSOTRe matches a literal INDEXED assignment in an SQL SET
// clause. Qualified read predicates such as `alias.index_state = 'INDEXED'`
// are projections/filters, not state transitions and must not be treated as
// writers.
var indexedStateWriterSSOTRe = regexp.MustCompile(`(?i)\bSET\s+(?:[a-z_][a-z0-9_]*\.)?index_state\s*=\s*['"]?INDEXED['"]?`)

var indexedStateWriterSSOTSetRe = regexp.MustCompile(`(?i)\bSET\b`)

var indexedStateWriterSSOTAssignmentRe = regexp.MustCompile(`(?i)(?:[a-z_][a-z0-9_]*\.)?index_state\s*=\s*['"]?INDEXED['"]?`)

// indexedStateWriterSSOTReferenceRe is used only for residue accounting in
// comments. It intentionally remains broader than the write matcher so
// descriptive references are still visible without becoming violations.
var indexedStateWriterSSOTReferenceRe = regexp.MustCompile(`(?i)index_state\s*=\s*['"]?INDEXED['"]?`)

// scanIndexedStateWriterRuleFile tracks a multi-line SQL SET clause so an
// INDEXED assignment spanning lines is caught, honours the comment-marker
// allowlist, and residue-accounts comment-only references.
func scanIndexedStateWriterRuleFile(_ any, path, relPath string, r *report.Report, rule *ssotRule) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer func() { _ = f.Close() }()

	content, err := os.ReadFile(path)
	if err != nil {
		return
	}
	hasScopeMarker := strings.Contains(string(content), indexedStateWriterSSOTScopeMarker)

	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	lineNo := 0
	commentOnly := 0
	insideSetClause := false
	for sc.Scan() {
		lineNo++
		line := sc.Text()
		// Residue accounting (godlike/07): comment-only references to the
		// SQL pattern are descriptive prose, not real writes.
		if ssotIsComment(line, ssotCommentPrefixes) && indexedStateWriterSSOTReferenceRe.MatchString(line) {
			commentOnly++
			continue
		}
		isIndexedAssignment := indexedStateWriterSSOTRe.MatchString(line) ||
			(insideSetClause && indexedStateWriterSSOTAssignmentRe.MatchString(line))
		if isIndexedAssignment && !hasScopeMarker {
			ssotEmit(r, rule, relPath, lineNo, rule.MatchedRule,
				indexedStateWriterSSOTNote+" | snippet: "+truncateSSOTSnippet(line))
		}
		if indexedStateWriterSSOTSetRe.MatchString(line) {
			insideSetClause = true
		}
		if insideSetClause && strings.Contains(line, ";") {
			insideSetClause = false
		}
	}
	if commentOnly > 0 {
		ssotWarn(r, rule, "indexed-state-writer-comments:",
			strconv.Itoa(commentOnly)+" comment-only reference(s) in "+relPath+
				" (descriptive prose; non-fatal per godlike/07 no-fake-availability)")
	}
}

// ── 9. Asset-committer event (single canonical emission site) ────────────
//
// The canonical `asset.index.requested` outbox event is created in EXACTLY
// ONE place: the canonical AssetCommitter chain (media_assets UPSERT + outbox
// INSERT in the SAME transaction). Any other production-code emission bypasses
// the commit pipeline and risks silent atomicity/duplicate-emission
// regressions. This gate protects EMISSION; percheck_identity_ssot protects
// DECLARATION.
const assetCommitterEventSSOTNote = "forbidden raw declaration of the canonical 'asset.index.requested' outbox-event literal (PR-DIAGNOSI-FINALE rule 3, July 2026; symbol-scoped 2026-09-12). godlike/06 SSOT: the literal is DECLARED only by internal/kernel/event (AssetIndexRequested / AssetIndexRequestedV1Schema); internal/platform/sqlite/outboxevents re-exports it. Every other package MUST reference the typed symbol, never re-declare the raw string: a second declaration drifts silently from the SQLite/PG outbox event_type, the jobs.type discriminator and the C3 routing key. The EMISSION itself must stay inside the canonical AssetCommitter chain (persistence.AssetCommitter via mutations.AssetMutationDispatcher, atomic UPSERT + outbox INSERT in one TX). Log/error MESSAGES that merely mention the event are not declarations and are residue-accounted separately."

// assetCommitterEventSSOTLiteralRe matches production-code emission of the
// literal `asset.index.requested` AND the canonical envelope
// `asset.index.requested.v1`.
var assetCommitterEventSSOTLiteralRe = regexp.MustCompile(`['"]asset\.index\.requested(\.v1)?['"]`)

// assetCommitterEventSSOTOwnerPaths is the symbol-scoped owner set: ONLY the
// package that DECLARES the canonical wire literal may contain it.
//
// Replaces the former 18-entry path-prefix allowlist (September 2026). That
// allowlist exempted whole domains — the entire provider tree, images,
// observability, app/wiring, cmd/admin — so a NEW raw-literal declaration could
// hide inside any of them and the gate would report green while claiming
// "EXACTLY ONE place". Scoping the exemption to the declaration site makes the
// single-owner claim true: every other package must reference the typed symbol
// (internal/kernel/event.AssetIndexRequested / AssetIndexRequestedV1Schema,
// re-exported by internal/platform/sqlite/outboxevents), and the emission path
// stays inside the AssetCommitter chain.
var assetCommitterEventSSOTOwnerPaths = []string{
	// The identity owner — internal/kernel/event DECLARES the wire literal.
	"internal/kernel/event/",
}

// scanAssetCommitterEventRuleFile emits a violation per canonical-envelope
// emission and residue-accounts comment-only references (silenced in the
// operator-facing productionOnly mode).
func scanAssetCommitterEventRuleFile(_ any, path, relPath string, r *report.Report, rule *ssotRule) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer func() { _ = f.Close() }()

	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	lineNo := 0
	commentOnly := 0
	for sc.Scan() {
		lineNo++
		line := sc.Text()
		if ssotIsComment(line, ssotCommentPrefixes) && assetCommitterEventSSOTLiteralRe.MatchString(line) {
			commentOnly++
			continue
		}
		if !assetCommitterEventSSOTLiteralRe.MatchString(line) {
			continue
		}
		ssotEmit(r, rule, relPath, lineNo, "non_canonical_index_event_emission",
			assetCommitterEventSSOTNote+" | snippet: "+truncateSSOTSnippet(line))
	}
	if commentOnly > 0 {
		ssotWarn(r, rule, "index-event-comments:",
			strconv.Itoa(commentOnly)+" comment-only reference(s) in "+relPath+
				" (descriptive prose; non-fatal per godlike/07 no-fake-availability)")
	}
}
