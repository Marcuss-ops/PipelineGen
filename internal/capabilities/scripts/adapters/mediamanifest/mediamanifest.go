// Package mediamanifest owns the offline media_manifest.v1 document
// (schema media_manifest.v1, authored by ops/tools/media_manifest.py).
//
// Discovered assets that are already pinned by content SHA-256 must not
// re-enter the provider search or the VLM scorer at runtime. The manifest is
// the floor: pinned entries carry the durable verdict (accepted) and the
// content hash, so the fast path in imagegate.AllCandidatesHaveReusableVerdict
// has nothing left to score. A pinned run delivers candidates with zero
// provider calls.
//
// Opt-in contract: pins load ONLY when an explicit path is configured
// (VELOX_MEDIA_MANIFEST_PATH at the composition root, or the loader in tests).
// No manifest, no behavior change; a broken manifest file is reported to the
// composition root as a warning that is never a run failure.
//
// Pins deliberately win over force_refresh: a force refresh asks for fresh
// discovery, but a pinned asset is the operator's authoritative pick, so it is
// returned without touching providers.
//
// The VidRush stage/fanout attachment methods stay in the vidrush package;
// this package owns only the document and its candidate projection.
package mediamanifest

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/images/entitycatalog"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// Provider is the provenance label stamped on candidates injected through the
// pinned-manifest fast path.
const Provider = "media_manifest"

// EnvVar is the opt-in environment key read by LoadFromEnv.
const EnvVar = "VELOX_MEDIA_MANIFEST_PATH"

// CacheState is the SegmentCacheState.InternetImages label for a segment
// served entirely from pins. Deliberately distinct from HIT_EXACT so run
// observability can tell apart "manifest pin" from "L1/L2 cache hit".
const CacheState = "MANIFEST_PIN"

// Entry mirrors the per-entry shape written by ops/tools/media_manifest.py.
// Only the fields the runtime needs are decoded; strictness is on the CONTRACT
// (schema tag + 64-hex sha256), not on completeness.
type Entry struct {
	ID      string `json:"id"`
	Role    string `json:"role"`
	SceneID string `json:"scene_id"`
	Entity  string `json:"entity"`
	Query   string `json:"query"`
	SHA256  string `json:"sha256"`
	Bytes   int64  `json:"bytes"`
	Path    string `json:"path"`
	Source  struct {
		Provider    string `json:"provider"`
		SourceURL   string `json:"source_url"`
		DriveFileID string `json:"drive_file_id"`
	} `json:"source"`
	Verified struct {
		Identity  bool `json:"identity"`
		Structure bool `json:"structure"`
	} `json:"verified"`
}

type doc struct {
	Schema  string  `json:"schema"`
	Scope   scope   `json:"scope"`
	Entries []Entry `json:"entries"`
}

// scope binds a manifest to the project that authored it. Scene ids are
// project-local (scene-01..scene-10 recur in every run), so an unscoped
// manifest would replay one project's portraits in another project.
type scope struct {
	TitleContains []string `json:"title_contains"`
	TopicContains []string `json:"topic_contains"`
}

// Pins holds the loaded manifest entries, indexed by scene. Use Load or
// LoadFromEnv to build it.
type Pins struct {
	byScene       map[string][]Entry
	titleContains []string
	topicContains []string
	path          string
}

// Load reads a media_manifest.v1 document from disk. It rejects an unknown
// schema and any entry whose sha256 is not a well-formed SHA-256 digest — the
// manifest is meant to gate runs, and a malformed gate corrupting discovery
// silently would be worse than failing eagerly at load time (the wiring logs
// and continues fail-open).
func Load(path string) (*Pins, error) {
	raw, err := os.ReadFile(path) // nolint: gosec — explicit operator-provided path
	if err != nil {
		return nil, fmt.Errorf("read media manifest %s: %w", path, err)
	}
	var document doc
	if err := json.Unmarshal(raw, &document); err != nil {
		return nil, fmt.Errorf("parse media manifest %s: %w", path, err)
	}
	if document.Schema != "media_manifest.v1" {
		return nil, fmt.Errorf("media manifest %s: schema %q is not media_manifest.v1", path, document.Schema)
	}
	pins := &Pins{
		byScene:       map[string][]Entry{},
		titleContains: append([]string(nil), document.Scope.TitleContains...),
		topicContains: append([]string(nil), document.Scope.TopicContains...),
		path:          path,
	}
	for _, entry := range document.Entries {
		// The manifest accepts the exact digest contract owned by
		// internal/kernel/digest: 64 lowercase hex characters. The
		// length+alphabet check is a corruption guard, not a crypto property,
		// so the canonical validator is used directly.
		if !digest.IsCanonicalSHA256(strings.ToLower(strings.TrimSpace(entry.SHA256))) {
			return nil, fmt.Errorf("media manifest %s: entry %q has malformed sha256 %q",
				path, entry.ID, entry.SHA256)
		}
		key := strings.ToLower(strings.TrimSpace(entry.SceneID))
		pins.byScene[key] = append(pins.byScene[key], entry)
	}
	return pins, nil
}

// LoadFromEnv resolves the opt-in contract: empty/unset env produces nil pins
// (no behavior change). A configured path that fails to load surfaces the
// error so the composition root can warn and continue fail-open.
func LoadFromEnv() (*Pins, error) {
	path := strings.TrimSpace(os.Getenv(EnvVar))
	if path == "" {
		return nil, nil
	}
	return Load(path)
}

// Enabled reports whether pins are actually loaded. Distinct from nil so a
// legitimately empty manifest (no entries) is not confused with "opt-in off".
func (p *Pins) Enabled() bool { return p != nil }

// AppliesTo scopes the pins to the project that authored them. A manifest
// without scope keeps the legacy global behavior; a scoped manifest only
// applies when the plan title/topic carries one of its markers.
func (p *Pins) AppliesTo(plan *scriptpkg.ResolvedGenerationPlan) bool {
	if p == nil || plan == nil {
		return false
	}
	if len(p.titleContains) == 0 && len(p.topicContains) == 0 {
		return true
	}
	return containsAnyMarker(plan.Title, p.titleContains) || containsAnyMarker(plan.Topic, p.topicContains)
}

func containsAnyMarker(haystack string, markers []string) bool {
	haystack = strings.ToLower(strings.TrimSpace(haystack))
	if haystack == "" {
		return false
	}
	for _, marker := range markers {
		marker = strings.ToLower(strings.TrimSpace(marker))
		if marker != "" && strings.Contains(haystack, marker) {
			return true
		}
	}
	return false
}

// EntryCount reports the number of pinned entries across all scenes. It is
// wiring-level observability only: does the opt-in carry a non-empty inventory.
func (p *Pins) EntryCount() int {
	if p == nil {
		return 0
	}
	n := 0
	for _, entries := range p.byScene {
		n += len(entries)
	}
	return n
}

// ForSceneID returns the raw pinned entries for a scene or segment id (the
// stage feeds the segment's SceneID first, then SegmentID; entry scene_id is
// normalized lowercase so authoring tools can mix cases freely).
func (p *Pins) ForSceneID(sceneOrSegmentID string) []Entry {
	if p == nil {
		return nil
	}
	key := strings.ToLower(strings.TrimSpace(sceneOrSegmentID))
	return p.byScene[key]
}

// PinCandidates converts manifest entries into discovery candidates that carry
// the verdicts the runtime already trusts: SemanticStatus accepted +
// SemanticScore 1.0 (REUSABLE verdict — no VLM call), ContentSHA256 (binding),
// and DriveLink/SourceURL for materialization. The candidates are stamped with
// the OWNING segment's identity (SegmentID/Position/TextHash), not the scene
// key they were pinned under: provenance binding is segment-scoped and a
// candidate bound to the scene id is dropped by normalizeVidRushCandidate.
// Positions are dense from 0 so downstream binding sees a deterministic
// ordering.
func (p *Pins) PinCandidates(seg scriptpkg.VidRushSegmentResult) []scriptpkg.SegmentAssetCandidate {
	entries := p.entriesForSegment(seg)
	out := make([]scriptpkg.SegmentAssetCandidate, 0, len(entries))
	for _, entry := range entries {
		out = append(out, segmentAssetCandidateFromPin(entry, seg, len(out)))
	}
	return out
}

// PinEntityOverlayCandidates returns only the entity_image pins for a segment.
func (p *Pins) PinEntityOverlayCandidates(seg scriptpkg.VidRushSegmentResult) []scriptpkg.SegmentAssetCandidate {
	entries := p.entriesForSegment(seg)
	out := make([]scriptpkg.SegmentAssetCandidate, 0, len(entries))
	for _, entry := range entries {
		if !strings.EqualFold(strings.TrimSpace(entry.Role), "entity_image") || strings.TrimSpace(entry.Entity) == "" {
			continue
		}
		out = append(out, segmentAssetCandidateFromPin(entry, seg, len(out)))
	}
	return out
}

func (p *Pins) entriesForSegment(seg scriptpkg.VidRushSegmentResult) []Entry {
	entries := p.ForSceneID(seg.SceneID)
	if len(entries) == 0 {
		entries = p.ForSceneID(seg.SegmentID)
	}
	return entries
}

func segmentAssetCandidateFromPin(entry Entry, seg scriptpkg.VidRushSegmentResult, position int) scriptpkg.SegmentAssetCandidate {
	sourceURL := strings.TrimSpace(entry.Source.SourceURL)
	link := sourceURL
	if link == "" {
		if id := strings.TrimSpace(entry.Source.DriveFileID); id != "" {
			if strings.HasPrefix(id, "http://") || strings.HasPrefix(id, "https://") {
				link = id
			} else {
				// Canonical Drive direct-download form; the materializer can
				// fetch bytes straight away without a redirect hop.
				link = "https://drive.google.com/uc?export=view&id=" + id
			}
		}
	}
	// SemanticStatus accepted + SemanticScore 1.0 is the durable-verdict
	// encoding the entity catalog owns (imagegate.ReusablePersonImageVerdict).
	// A pin IS an offline verdict: ops/tools/media_manifest.py verified the
	// physical bytes against this exact sha256 before the manifest was ever
	// released to the runtime.
	candidate := scriptpkg.SegmentAssetCandidate{
		SegmentID: strings.TrimSpace(seg.SegmentID),
		Position:  seg.Position,
		TextHash:  strings.TrimSpace(seg.TextHash),
		AssetID:   fmt.Sprintf("manifest_%s_%s", entry.ID, entry.SHA256[:12]), Provider: Provider,
		Entity:                 strings.TrimSpace(entry.Entity),
		Query:                  entry.Query,
		SemanticStatus:         entitycatalog.CandidateSemanticAccepted,
		SemanticScore:          1.0,
		VerifierVersion:        entitycatalog.CandidateVerifierVersionPinned,
		QualityReason:          "pinned by media_manifest.v1: offline sha256 verify",
		SourceURL:              sourceURL,
		DriveLink:              link,
		ContentSHA256:          strings.ToLower(entry.SHA256),
		AcquisitionStatus:      scriptpkg.VidRushStatusAcquired,
		VerificationStatus:     scriptpkg.VidRushStatusVerified,
		PersistenceStatus:      scriptpkg.VidRushStatusPersisted,
		SelectionReason:        "media_manifest pin",
		LifecycleFailureStage:  "",
		LifecycleFailureReason: "",
	}
	candidate.ClearLifecycleFailure()
	return candidate
}
