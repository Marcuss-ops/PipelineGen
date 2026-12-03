package ingest

import (
	"path/filepath"
	"strings"
)

// LocalPathFor returns the canonical local and relative paths for image ingest.
func LocalPathFor(imagesDir, slug, source, ext string) (string, string) {
	return localPathFor(imagesDir, slug, source, ext)
}

// LocalPathForContent gives each distinct byte payload its own stable path.
// A subject/provider/extension-only path lets later search results overwrite
// earlier candidates while their database rows still point at the same file.
func LocalPathForContent(imagesDir, slug, source, ext, contentHash string) (string, string) {
	if len(contentHash) >= 12 {
		slug += "-" + strings.ToLower(contentHash[:12])
	}
	return localPathFor(imagesDir, slug, source, ext)
}

func localPathFor(imagesDir, slug, source, ext string) (string, string) {
	sourceSegment := source
	if sourceSegment == "" {
		sourceSegment = "media"
	}
	rel := filepath.Join(sourceSegment, slug+ext)
	if imagesDir == "" {
		return "", rel
	}
	return filepath.Join(imagesDir, rel), rel
}
