// Package urlutil provides URL parsing helpers for YouTube and Google Drive
// links used across the codebase.
package urlutil

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

// ErrNotDriveURL reports that the input is not a drive.google.com URL at all.
// Callers that inspect a mixed bag of links use errors.Is to tell "this link is
// not Drive" (skip it) apart from "this IS a Drive link I cannot parse" (fail
// closed).
var ErrNotDriveURL = errors.New("not a Drive URL")

// driveFolderIDRegex matches the folder id in Drive folder URLs:
// https://drive.google.com/drive/folders/<id>.
// Mirrors the regex that had been living in
// the now-deleted internal/api/sources/clips/upload_helpers.go (which was
// an alias to this function) so behaviour is unchanged post-migration.
var driveFolderIDRegex = regexp.MustCompile(`/folders/([a-zA-Z0-9_-]+)`)

// ExtractVideoID extracts the video ID from a YouTube URL.
// Supports youtu.be, youtube.com/watch, /shorts/, /embed/, /live/,
// and mobile (m.youtube.com) variants.
func ExtractVideoID(rawURL string) (string, error) {
	if rawURL == "" {
		return "", fmt.Errorf("empty URL")
	}

	parsed, err := url.Parse(rawURL)
	if err != nil {
		return "", fmt.Errorf("invalid URL: %w", err)
	}

	// Handle youtu.be short links
	if parsed.Hostname() == "youtu.be" {
		path := strings.TrimPrefix(parsed.Path, "/")
		if path != "" {
			if idx := strings.Index(path, "?"); idx != -1 {
				path = path[:idx]
			}
			return path, nil
		}
	}

	// Handle youtube.com URLs (including m.youtube.com, www.youtube.com, etc.)
	if strings.Contains(parsed.Hostname(), "youtube.com") {
		if parsed.Path == "/watch" {
			v := parsed.Query().Get("v")
			if v == "" {
				return "", fmt.Errorf("no video ID in watch URL")
			}
			return v, nil
		}
		if strings.HasPrefix(parsed.Path, "/shorts/") {
			id := strings.TrimPrefix(parsed.Path, "/shorts/")
			if idx := strings.Index(id, "?"); idx != -1 {
				id = id[:idx]
			}
			return id, nil
		}
		if strings.HasPrefix(parsed.Path, "/embed/") {
			id := strings.TrimPrefix(parsed.Path, "/embed/")
			if idx := strings.Index(id, "?"); idx != -1 {
				id = id[:idx]
			}
			return id, nil
		}
		if strings.HasPrefix(parsed.Path, "/live/") {
			id := strings.TrimPrefix(parsed.Path, "/live/")
			if idx := strings.Index(id, "?"); idx != -1 {
				id = id[:idx]
			}
			return id, nil
		}
		return "", fmt.Errorf("unrecognized youtube.com URL path: %s", parsed.Path)
	}

	return "", fmt.Errorf("not a YouTube URL")
}

// FileIDFromDriveLink extracts the file ID from a Google Drive file URL.
// Supports the most common URL shapes used by the project:
//
//   - https://drive.google.com/file/d/<id>/view
//   - https://drive.google.com/file/d/<id>/edit
//   - https://drive.google.com/uc?id=<id>
//   - https://drive.google.com/open?id=<id>
//   - bare <id>
//
// Returns ("", nil) when the input is empty. Returns an error when the URL
// looks like a Drive URL but no ID can be extracted.
func FileIDFromDriveLink(rawLink string) (string, error) {
	link := strings.TrimSpace(rawLink)
	if link == "" {
		return "", nil
	}

	// Bare ID? Allow alphanumeric, dash, underscore.
	if !strings.Contains(link, "://") && !strings.Contains(link, "/") {
		if len(link) >= 10 {
			return strings.TrimRight(link, "/"), nil
		}
		return "", fmt.Errorf("not a Drive file ID: %q", rawLink)
	}

	parsed, err := url.Parse(link)
	if err != nil {
		return "", fmt.Errorf("invalid Drive URL: %w", err)
	}

	host := strings.ToLower(parsed.Hostname())
	if host != "drive.google.com" {
		return "", fmt.Errorf("%w: host=%q", ErrNotDriveURL, host)
	}

	// /file/d/<id>
	if strings.HasPrefix(parsed.Path, "/file/d/") {
		rest := strings.TrimPrefix(parsed.Path, "/file/d/")
		if idx := strings.Index(rest, "/"); idx >= 0 {
			rest = rest[:idx]
		}
		id := strings.TrimSpace(rest)
		if id == "" {
			return "", fmt.Errorf("empty file ID in Drive URL: %q", rawLink)
		}
		return id, nil
	}

	// /uc or /open — ID in query string
	if parsed.Path == "/uc" || parsed.Path == "/open" {
		id := parsed.Query().Get("id")
		if id == "" {
			return "", fmt.Errorf("no id query param in Drive URL: %q", rawLink)
		}
		return id, nil
	}

	if strings.HasPrefix(parsed.Path, "/drive/folders/") {
		return "", fmt.Errorf("drive URL points to a folder, not a file: %q", rawLink)
	}

	return "", fmt.Errorf("unrecognised drive URL path: %q", parsed.Path)
}

// DriveFileURL builds the canonical human-facing Drive file link for a file
// ID. It is the ONE constructor of that shape: every producer that publishes
// or stores a web link builds it here, so the spelling cannot drift and
// FileIDFromDriveLink round-trips it. An empty ID yields "" (no link) instead
// of a malformed URL.
func DriveFileURL(id string) string {
	id = strings.TrimSpace(id)
	if id == "" {
		return ""
	}
	return "https://drive.google.com/file/d/" + id + "/view"
}

// FolderIDFromDriveLink extracts the folder ID from a Google Drive folder
// URL. Behaviour is permissive: if the input is empty, the function
// returns "". If the input is not a URL (or is a URL whose path doesn't
// match the folder regex), the function returns the input unchanged,
// preserving the legacy contract of
// the legacy ExtractDriveFolderID alias in the deleted api/sources/clips
// package — callers in admin
// handlers (CreateFolders, ResolveByIDs) treat the return value as an
// opaque folder-id-or-input.
//
// Supported URL shapes:
//
//   - https://drive.google.com/drive/folders/<id>
//   - bare <id>  (returned as-is)
//
// Returns "" only when input is empty after TrimSpace.
//
// This function is the canonical replacement for
// the legacy ExtractDriveFolderID, which was an alias (package since deleted)
// alias (clips/upload_helpers.go::ExtractDriveFolderID → this fn).
func FolderIDFromDriveLink(input string) string {
	trimmed := strings.TrimSpace(input)
	if trimmed == "" {
		return ""
	}
	if !strings.HasPrefix(trimmed, "http://") && !strings.HasPrefix(trimmed, "https://") {
		return trimmed
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return trimmed
	}
	matches := driveFolderIDRegex.FindStringSubmatch(parsed.Path)
	if len(matches) < 2 {
		return trimmed
	}
	return matches[1]
}
