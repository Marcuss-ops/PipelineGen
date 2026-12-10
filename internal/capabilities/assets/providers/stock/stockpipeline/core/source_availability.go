package core

import "strings"

// IsRegionUnavailableError reports whether a provider probe failed because the
// uploader restricted the video to another region. yt-dlp surfaces the
// restriction verbatim ("The uploader has not made this video available in
// your country ... available in Italy, San Marino, Holy See"), so the marker
// strings are the stable part of that message (ticket 03).
//
// Lives in core so the classifier can be unit-tested without the sqlite/wiring
// import cycle that the stockpipeline package tests carry.
func IsRegionUnavailableError(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	for _, marker := range []string{
		"not made this video available in your country",
		"not available in your country",
		"available in your country",
		"geo-restricted",
		"geographic restriction",
	} {
		if strings.Contains(msg, marker) {
			return true
		}
	}
	return false
}

// DropDirectURLs removes the excluded URLs while preserving the caller's order.
// Duplicates are preserved: the planner already deduplicates them, and this
// helper must not silently change the source set beyond the explicit exclusion.
func DropDirectURLs(urls []string, excluded map[string]string) []string {
	if len(excluded) == 0 {
		return urls
	}
	kept := make([]string, 0, len(urls))
	for _, raw := range urls {
		if _, skip := excluded[strings.TrimSpace(raw)]; skip {
			continue
		}
		kept = append(kept, raw)
	}
	return kept
}
