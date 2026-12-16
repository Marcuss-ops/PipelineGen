package clips

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"

	appupload "github.com/Marcuss-ops/PipelineGen/internal/capabilities/clips/upload"

	"github.com/Marcuss-ops/PipelineGen/pkg/apiutil"
	"github.com/gin-gonic/gin"
)

// UploadVideoClipResponse is returned after a successful video upload.
type UploadVideoClipResponse struct {
	OK            bool     `json:"ok"`
	ClipID        string   `json:"clip_id"`
	Name          string   `json:"name"`
	Filename      string   `json:"filename"`
	DriveLink     string   `json:"drive_link,omitempty"`
	DriveFileID   string   `json:"drive_file_id,omitempty"`
	ContentSHA256 string   `json:"content_sha256"`
	Source        string   `json:"source"`
	Category      string   `json:"category,omitempty"`
	Tags          []string `json:"tags,omitempty"`
	LocalPath     string   `json:"local_path"`
	Indexed       bool     `json:"indexed"`
	Duration      int      `json:"duration,omitempty"`
}

// UploadVideoClip handles POST /api/media/upload-video
// Accepts multipart form data with a video file and metadata fields.
//
// P1.5 CUTOVER (June 2026): the 10-step orchestration previously inlined
// here has been extracted into internal/capabilities/clips/upload/UseCase.
// The handler is now thin transport only (AGENTS.md Pattern 8): it parses
// the multipart form, builds an UploadClipCommand, calls uploadUC.Execute,
// and maps the result to the JSON response.
//
// Form fields:
//   - file:       (required) the video file
//   - name:       clip name (defaults to filename without extension)
//   - description: description / search text for pgvector indexing
//   - tags:       JSON array of tags, e.g. ["funny","interview"]
//   - source:     source identifier (default "manual")
//   - category:   category
//   - group:      Drive subfolder group name
//   - folder_id:  Drive folder ID (if omitted, uses configured default root)
const defaultMaxUploadRequestBytes int64 = 500 << 20

// abortUploadIfContextDone refuses to parse or dispatch an upload whose
// client is already gone. A canceled/timed-out request must not allocate temp
// files or start the use case.
func abortUploadIfContextDone(c *gin.Context) bool {
	err := c.Request.Context().Err()
	if err == nil {
		return false
	}
	status := http.StatusRequestTimeout
	if errors.Is(err, context.Canceled) {
		status = 499
	}
	apiutil.Error(c, status, "upload aborted: "+err.Error())
	return true
}

func (ih *IngestHandler) UploadVideoClip(c *gin.Context) {
	if abortUploadIfContextDone(c) {
		return
	}
	// 1. Parse multipart form (hard request body limit, max 500MB by default)
	limit := ih.maxUploadBytes
	if limit <= 0 {
		limit = defaultMaxUploadRequestBytes
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, limit)
	if err := c.Request.ParseMultipartForm(limit); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			apiutil.Error(c, http.StatusRequestEntityTooLarge,
				fmt.Sprintf("upload exceeds the %d byte limit", limit))
			return
		}
		apiutil.BadRequest(c, fmt.Sprintf("failed to parse multipart form: %v", err))
		return
	}

	// 2. Get the video file
	file, header, err := c.Request.FormFile("file")
	if err != nil {
		apiutil.BadRequest(c, "file field is required: "+err.Error())
		return
	}
	defer func() { _ = file.Close() }()

	// 3. Parse metadata from form fields
	name := strings.TrimSpace(c.PostForm("name"))
	description := strings.TrimSpace(c.PostForm("description"))
	source := strings.TrimSpace(c.PostForm("source"))
	category := strings.TrimSpace(c.PostForm("category"))
	group := strings.TrimSpace(c.PostForm("group"))
	folderID := strings.TrimSpace(c.PostForm("folder_id"))

	// Parse tags as JSON array (fallback: comma-separated)
	var tags []string
	if tagsStr := c.PostForm("tags"); tagsStr != "" {
		if err := json.Unmarshal([]byte(tagsStr), &tags); err != nil {
			for _, t := range strings.Split(tagsStr, ",") {
				if trimmed := strings.TrimSpace(t); trimmed != "" {
					tags = append(tags, trimmed)
				}
			}
		}
	}

	if source == "" {
		source = "manual"
	}
	if name == "" {
		name = strings.TrimSuffix(header.Filename, filepath.Ext(header.Filename))
	}

	mimeType := header.Header.Get("Content-Type")
	if mimeType == "" {
		mimeType = "video/mp4"
	}

	// 4. P1.5 CUTOVER: delegate to upload.UseCase.Execute.
	// The use case absorbs the 10-step pipeline (artifact staging,
	// Drive folder resolve, upload, metadata, asset construction,
	// ffprobe, dispatcher, tree, job enqueue). Handler is thin
	// transport only — if the use case is nil (test fixture wiring
	// gap), surface a clear error.
	if abortUploadIfContextDone(c) {
		return
	}
	uc := ih.uploadUC
	if uc == nil {
		apiutil.InternalError(c, fmt.Errorf("upload use case not wired"))
		return
	}

	result, err := uc.Execute(c.Request.Context(), appupload.UploadClipCommand{
		File:        file,
		Filename:    header.Filename,
		MimeType:    mimeType,
		Name:        name,
		Description: description,
		Tags:        tags,
		Source:      source,
		Category:    category,
		Group:       group,
		FolderID:    folderID,
	})
	if err != nil {
		apiutil.InternalError(c, err)
		return
	}

	// 5. Map use-case result to legacy response envelope
	apiutil.OK(c, UploadVideoClipResponse{
		OK:            result.OK,
		ClipID:        result.ClipID,
		Name:          result.Name,
		Filename:      result.Filename,
		DriveLink:     result.DriveLink,
		DriveFileID:   result.DriveFileID,
		ContentSHA256: result.ContentSHA256,
		Source:        result.Source,
		Category:      result.Category,
		Tags:          result.Tags,
		LocalPath:     result.LocalPath,
		Indexed:       result.Indexed,
		Duration:      result.Duration,
	})
}
