package clips

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func newUploadTestRouter(ih *IngestHandler) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.POST("/upload-video", ih.UploadVideoClip)
	return r
}

func multipartUploadBody(t *testing.T, includeFile bool) (string, []byte) {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	require.NoError(t, mw.WriteField("name", "malformed-input-fixture"))
	if includeFile {
		fw, err := mw.CreateFormFile("file", "fixture.mp4")
		require.NoError(t, err)
		_, err = fw.Write([]byte("not-a-real-video"))
		require.NoError(t, err)
	}
	require.NoError(t, mw.Close())
	return mw.FormDataContentType(), buf.Bytes()
}

func decodeUploadError(t *testing.T, w *httptest.ResponseRecorder) string {
	t.Helper()
	require.Equal(t, false, mustDecodeOK(t, w), "error response must carry ok=false")
	var body struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	return body.Error
}

func mustDecodeOK(t *testing.T, w *httptest.ResponseRecorder) bool {
	t.Helper()
	var body struct {
		OK bool `json:"ok"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	return body.OK
}

func TestUploadVideoClipRejectsMalformedMultipart(t *testing.T) {
	ih := NewIngestHandler(IngestDeps{Log: zap.NewNop()})
	r := newUploadTestRouter(ih)

	req := httptest.NewRequest(http.MethodPost, "/upload-video", strings.NewReader("--broken-boundary"))
	req.Header.Set("Content-Type", "multipart/form-data; boundary=missing")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusBadRequest, w.Code)
	require.Contains(t, decodeUploadError(t, w), "failed to parse multipart form")
}

func TestUploadVideoClipRequiresFileField(t *testing.T) {
	ih := NewIngestHandler(IngestDeps{Log: zap.NewNop()})
	r := newUploadTestRouter(ih)
	contentType, body := multipartUploadBody(t, false)

	req := httptest.NewRequest(http.MethodPost, "/upload-video", bytes.NewReader(body))
	req.Header.Set("Content-Type", contentType)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusBadRequest, w.Code)
	require.Contains(t, decodeUploadError(t, w), "file field is required")
}

func TestUploadVideoClipEnforcesRequestBodyLimit(t *testing.T) {
	ih := NewIngestHandler(IngestDeps{Log: zap.NewNop()})
	ih.maxUploadBytes = 64
	r := newUploadTestRouter(ih)
	contentType, body := multipartUploadBody(t, true)
	require.Greater(t, len(body), 64)

	req := httptest.NewRequest(http.MethodPost, "/upload-video", bytes.NewReader(body))
	req.Header.Set("Content-Type", contentType)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusRequestEntityTooLarge, w.Code)
	require.Contains(t, decodeUploadError(t, w), "upload exceeds")
}

func TestUploadVideoClipRejectsCanceledContext(t *testing.T) {
	ih := NewIngestHandler(IngestDeps{Log: zap.NewNop()})
	r := newUploadTestRouter(ih)
	contentType, body := multipartUploadBody(t, true)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	req := httptest.NewRequest(http.MethodPost, "/upload-video", bytes.NewReader(body)).WithContext(ctx)
	req.Header.Set("Content-Type", contentType)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, 499, w.Code)
	require.Contains(t, decodeUploadError(t, w), "context canceled")
}

func TestUploadVideoClipRejectsExpiredDeadline(t *testing.T) {
	ih := NewIngestHandler(IngestDeps{Log: zap.NewNop()})
	r := newUploadTestRouter(ih)
	contentType, body := multipartUploadBody(t, true)

	ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancel()
	req := httptest.NewRequest(http.MethodPost, "/upload-video", bytes.NewReader(body)).WithContext(ctx)
	req.Header.Set("Content-Type", contentType)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusRequestTimeout, w.Code)
	require.Contains(t, decodeUploadError(t, w), "context deadline exceeded")
}

func TestUploadVideoClipValidFormReachesUseCaseGate(t *testing.T) {
	ih := NewIngestHandler(IngestDeps{Log: zap.NewNop()})
	r := newUploadTestRouter(ih)
	contentType, body := multipartUploadBody(t, true)

	req := httptest.NewRequest(http.MethodPost, "/upload-video", bytes.NewReader(body))
	req.Header.Set("Content-Type", contentType)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusInternalServerError, w.Code)
	require.Contains(t, decodeUploadError(t, w), "upload use case not wired")
}
