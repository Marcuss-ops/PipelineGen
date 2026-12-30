// Package prewarmmanifest computes the selective asset set required for remote
// prewarm/incremental CAS push after plan freeze (ticket #134).
//
// It walks the FINALIZE.RuntimeAssets, strips rejected stock/skipped overlays,
// deduplicates by SHA, and returns a deterministic list ordered for upload
// batching. No assets beyond what the plan references are ever sent.
package prewarmmanifest

import (
	"cmp"
	"slices"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/script/finaljob"
)

// Asset describes one immutable source required for remote prewarm.
type Asset struct {
	SHA256       string `json:"sha_256"`
	DriveFileID  string `json:"drive_file_id,omitempty"`
	SourceURI    string `json:"source_uri,omitempty"`
	SizeBytes    int64  `json:"size_bytes"`
	Kind         string `json:"kind"` // video/audio/image
	MIMEType     string `json:"mime_type,omitempty"`
	CertifyVideo bool   `json:"certify_video,omitempty"`
	Priority     int    `json:"priority"` // 0=scene, 1=BGM/BED, 2=intro/outro, 3=silence, 4=stock
}

// Manifest is the sorted, deduplicated set of assets extracted from the
// FINALIZE/RuntimeAssets phase of a plan rev.
type Manifest []Asset

// Build derives the asset manifest from the finalized runtime assets and
// the worker pin. Only assets with a non-empty SHA-256 and known roles are
// included; duplicates are collapsed to the first occurrence.
func Build(runtimeAssets []finaljob.RuntimeAssetV1, _ string) Manifest {
	type seenKey struct {
		sha    string
		drive  string
		source string
	}
	seen := make(map[seenKey]bool, len(runtimeAssets))
	result := make([]Asset, 0, len(runtimeAssets))
	for _, ra := range runtimeAssets {
		role := strings.TrimSpace(ra.Role)
		if role == "" {
			continue
		}
		switch role {
		case "bgm", "bed", "silence":
		case "clip", "foreground", "overlay", "intro", "outro":
		default:
			continue
		}
		sha := strings.ToLower(strings.TrimSpace(ra.SHA256))
		if sha == "" {
			continue
		}
		key := seenKey{sha: sha, drive: ra.DriveFileID, source: ra.SourceURI}
		if seen[key] {
			continue
		}
		seen[key] = true
		a := Asset{
			SHA256:      sha,
			SizeBytes:   ra.SizeBytes,
			Kind:        strings.TrimSpace(ra.Kind),
			DriveFileID: strings.TrimSpace(ra.DriveFileID),
			SourceURI:   strings.TrimSpace(ra.SourceURI),
			Priority:    assetPriority(role),
		}
		if strings.EqualFold(ra.Kind, "video") {
			a.CertifyVideo = true
		}
		if a.Kind == "" {
			a.Kind = inferKind(role)
		}
		if a.Kind != "video" && a.Kind != "audio" && a.Kind != "image" {
			a.Kind = "video"
		}
		result = append(result, a)
	}
	slices.SortStableFunc(result, compareAsset)
	return result
}

// ToPrewarmItems converts the manifest into Master-compatible prewarm items
// sharing the same request ID and worker pin. MaxItems controls batches
// (Master limit 500); callers chunk if larger.
func (m Manifest) ToPrewarmItems(_ string, _ string, maxItems int) [][]Asset {
	if len(m) == 0 || maxItems <= 0 {
		return nil
	}
	items := make([][]Asset, 0, 1)
	batch := make([]Asset, 0, maxItems)
	for _, a := range m {
		item := a
		batch = append(batch, item)
		if len(batch) >= maxItems {
			items = append(items, batch)
			batch = make([]Asset, 0, maxItems)
		}
	}
	if len(batch) > 0 {
		items = append(items, batch)
	}
	return items
}

func compareAsset(a, b Asset) int {
	if c := cmp.Compare(a.Priority, b.Priority); c != 0 {
		return c
	}
	return cmp.Compare(a.SHA256, b.SHA256)
}

func assetPriority(role string) int {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case "clip", "foreground":
		return 0
	case "overlay":
		return 0
	case "bgm", "bed":
		return 1
	case "silence":
		return 3
	case "stock", "candidate":
		return 4
	default:
		return 2
	}
}

func inferKind(role string) string {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case "bgm", "bed", "silence":
		return "audio"
	default:
		return "video"
	}
}
