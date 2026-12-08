package transport

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/platform/buildinfo"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The deploy script reads top-level release_sha/git_dirty so a canary does not
// need to parse the nested build object. Both shapes must agree.
func TestHealthPublishesFlatReleaseIdentityAliases(t *testing.T) {
	gin.SetMode(gin.TestMode)
	handler := NewHealthHandler(healthyService(), nil)
	handler.SetBuildInfo(func() buildinfo.Identity {
		return fixedBuildIdentity()
	})

	router := gin.New()
	router.GET("/health", handler.Health)
	router.GET("/ready", handler.Ready)

	for _, path := range []string{"/health", "/ready"} {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		body := decodeBody(t, w)
		require.Equal(t, "a1b2c3d4e5f6", body["release_sha"], "%s release_sha", path)
		assert.Equal(t, false, body["git_dirty"], "%s git_dirty", path)
	}
}
