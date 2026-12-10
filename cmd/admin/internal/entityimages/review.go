// Package entityimages — review.go owns the operator review document: the one
// place where a human decision ("this picture is that person") is recorded
// before the durable catalog may reuse an image.
package entityimages

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/pkg/atomicwrite"
)

// reviewDoc is the edit-in-place document produced by a proposal run.
type reviewDoc struct {
	Schema   string                  `json:"schema"`
	Entities map[string]reviewEntity `json:"entities"`
}

// reviewEntity holds one person's candidates. The map key is the canonical
// display name, so the document is readable without the tool.
type reviewEntity struct {
	CanonicalEntityID string            `json:"canonical_entity_id"`
	Article           string            `json:"article,omitempty"`
	Requested         int               `json:"requested"`
	Candidates        []reviewCandidate `json:"candidates"`
}

// reviewCandidate is one archived image. approved is the ONLY field the
// operator has to change.
type reviewCandidate struct {
	FileTitle   string `json:"file_title,omitempty"`
	SourceURL   string `json:"source_url"`
	PageURL     string `json:"source_page_url,omitempty"`
	Width       int    `json:"width"`
	Height      int    `json:"height"`
	Lead        bool   `json:"lead"`
	NameMatch   bool   `json:"name_match"`
	NameLeading bool   `json:"name_leading"`
	SHA256      string `json:"sha256,omitempty"`
	// Archive is where the reviewed copy lives. It is a nested value on
	// purpose: the candidate's identity is the SHA256 above, and a location
	// must never share a struct with a content address (archcheck
	// media-identity gate).
	Archive *reviewArchive `json:"archive,omitempty"`
	// TrustedSource marks a candidate whose identity is proven by the source
	// itself: the article's lead image, a file in the person's Commons
	// category, a Commons "depicts" statement, or a file name that states the
	// full name. Only a --trusted-source apply may catalogue it.
	TrustedSource bool `json:"trusted_source,omitempty"`
	// Provenance names the trusted-source evidence for the operator.
	Provenance string `json:"provenance,omitempty"`
	// Approved is set by the operator after looking at the image.
	Approved bool `json:"approved"`
}

// reviewArchive owns only a location: where the reviewed bytes live. It
// carries no identity of its own, so it can never become a second source of
// truth for the candidate.
type reviewArchive struct {
	LocalPath string `json:"local_path,omitempty"`
}

// archivePath is the reviewed copy path, or "" when the proposal has none.
func (c reviewCandidate) archivePath() string {
	if c.Archive == nil {
		return ""
	}
	return strings.TrimSpace(c.Archive.LocalPath)
}

// loadReview returns (nil, nil) when the document does not exist yet: an absent
// document means "propose", an unreadable or malformed one is an error.
func loadReview(path string) (*reviewDoc, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("entity-images-import: read review %s: %w", path, err)
	}
	var doc reviewDoc
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("entity-images-import: decode review %s: %w", path, err)
	}
	if doc.Schema != reviewSchema {
		return nil, fmt.Errorf("entity-images-import: review %s has schema %q, want %q", path, doc.Schema, reviewSchema)
	}
	if doc.Entities == nil {
		doc.Entities = map[string]reviewEntity{}
	}
	return &doc, nil
}

func writeReview(path string, doc *reviewDoc) error {
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("entity-images-import: create review dir %s: %w", dir, err)
		}
	}
	encoded, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return fmt.Errorf("entity-images-import: encode review: %w", err)
	}
	encoded = append(encoded, '\n')
	if err := atomicwrite.WriteFile(path, encoded, 0o644); err != nil {
		return fmt.Errorf("entity-images-import: write review %s: %w", path, err)
	}
	return nil
}

// reviewEntityNames returns the document's entity keys in a stable order.
func reviewEntityNames(doc *reviewDoc) []string {
	names := make([]string, 0, len(doc.Entities))
	for name := range doc.Entities {
		names = append(names, strings.TrimSpace(name))
	}
	sort.Strings(names)
	return names
}

func entryName(report entityReport) string {
	if name := strings.TrimSpace(report.Entity); name != "" {
		return name
	}
	return strings.TrimSpace(report.CanonicalEntityID)
}
