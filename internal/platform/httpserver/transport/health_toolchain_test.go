package transport

import (
	"net/http"
	"net/http/httptest"
	"testing"

	systemhealth "github.com/Marcuss-ops/PipelineGen/internal/capabilities/system/health"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/media/toolchain"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHealth_PublishesVerifiedToolchain(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := healthyService()
	handler := NewHealthHandler(svc, systemhealth.NewReadyChecker(svc))
	handler.SetToolchainInfo(func() toolchain.Info {
		return toolchain.Info{
			Checked:        true,
			FFmpegPath:     "/usr/local/bin/ffmpeg",
			FFprobePath:    "/usr/local/bin/ffprobe",
			FFmpegVersion:  "7.0.2",
			FFprobeVersion: "7.0.2",
			FieldOrder:     "progressive",
			CheckedAt:      "2026-12-08T00:00:00Z",
		}
	})

	router := gin.New()
	router.GET("/health", handler.Health)

	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/health", nil))

	require.Equal(t, http.StatusOK, w.Code)
	resp := decodeBody(t, w)
	published, ok := resp["toolchain"].(map[string]any)
	require.True(t, ok, "/health must publish a toolchain object: %v", resp)
	assert.Equal(t, true, published["checked"])
	assert.Equal(t, "/usr/local/bin/ffmpeg", published["ffmpeg_path"])
	assert.Equal(t, "progressive", published["field_order"])
	assert.Equal(t, "7.0.2", published["ffprobe_version"])
}
