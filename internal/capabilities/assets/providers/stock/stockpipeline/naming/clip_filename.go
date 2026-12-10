// Package naming owns the stock artifact filename policy. It is a leaf
// package (strings/fmt only) so the policy can be unit-tested without the
// sqlite/wiring import graph that the stockpipeline package tests carry.
package naming

import (
	"fmt"
	"strings"
)

// ClipSegmentFilename names a published clip. The run-local ordinal alone is
// not unique across runs: two stock jobs publishing into the same resolved
// folder both start at clip_001 (observed live: 120 duplicate names in one
// folder, ticket 06). Appending the source video ID keeps the readable ordinal
// while making the name self-describing and collision-free for distinct
// sources. Falls back to the historical name when the source carries no ID
// (non-YouTube sources, older plans), so existing fixtures stay byte-stable.
func ClipSegmentFilename(segmentCount int, sourceVideoID, sourceURL string) string {
	if token := SourceToken(sourceVideoID, sourceURL); token != "" {
		return fmt.Sprintf("clip_%03d__%s.mp4", segmentCount, token)
	}
	return fmt.Sprintf("clip_%03d.mp4", segmentCount)
}

// SourceToken returns a filesystem-safe provider video ID, preferring the
// canonical SourceVideoID and falling back to a YouTube watch URL.
func SourceToken(sourceVideoID, sourceURL string) string {
	token := strings.TrimSpace(sourceVideoID)
	if token == "" {
		token = videoIDFromURL(sourceURL)
	}
	if token == "" {
		return ""
	}
	var b strings.Builder
	for _, r := range token {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		}
		if b.Len() >= 32 {
			break
		}
	}
	return b.String()
}

// videoIDFromURL extracts the YouTube video ID from watch/youtu.be URLs. It
// mirrors core.ExtractVideoID for the two canonical shapes without importing
// the core package.
func videoIDFromURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if i := strings.Index(raw, "youtu.be/"); i >= 0 {
		id := raw[i+len("youtu.be/"):]
		if j := strings.IndexAny(id, "?&#/"); j >= 0 {
			id = id[:j]
		}
		return id
	}
	if i := strings.Index(raw, "v="); i >= 0 {
		id := raw[i+2:]
		if j := strings.IndexAny(id, "?&#/"); j >= 0 {
			id = id[:j]
		}
		return id
	}
	return ""
}
